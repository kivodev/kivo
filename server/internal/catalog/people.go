package catalog

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/mmcdole/kivo/internal/catalog/dbq"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
)

// RenamePerson renames an author or narrator and returns the resulting
// person.
//
// Renaming to someone else's name merges the two. Every credit and
// external ID moves to the other person, the oldest with that name, who is
// returned, and the OnPersonMerge hook runs. The renamed person is
// deleted.
//
// Either way, each of the person's books counts as edited, so its authors
// or narrators are locked and a rescan keeps the change. The name, credits,
// locks and indexes commit together.
func (c *Catalog) RenamePerson(ctx context.Context, person id.ID, name string) (id.ID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return id.ID{}, invalidField("/name", "required", "a name is required")
	}
	result := person
	err := c.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		q := dbq.New(tx)
		p, err := q.GetPerson(ctx, person)
		if err != nil {
			return notFound(err)
		}
		if p.Name == name {
			return nil
		}
		works, err := q.PersonWorks(ctx, person)
		if err != nil {
			return err
		}
		into, err := q.PersonByName(ctx, dbq.PersonByNameParams{Name: name, Other: person})
		switch {
		case errors.Is(err, sql.ErrNoRows):
			err = reindexPerson(ctx, tx, person, func() error {
				return q.RenamePerson(ctx, dbq.RenamePersonParams{ID: person, Name: name, SortName: SortTitle(name)})
			})
		case err == nil:
			result = into
			err = c.mergePerson(ctx, tx, person, into)
		}
		if err != nil {
			return err
		}
		return c.refreshCredits(ctx, tx, works)
	})
	if err != nil {
		return id.ID{}, err
	}
	return result, nil
}

func (c *Catalog) mergePerson(ctx context.Context, tx *store.Tx, from, into id.ID) error {
	q := dbq.New(tx)
	if err := q.DropDuplicateCredits(ctx, dbq.DropDuplicateCreditsParams{From: from, Into: into}); err != nil {
		return err
	}
	if err := q.MoveCredits(ctx, dbq.MoveCreditsParams{Source: from, Into: into}); err != nil {
		return err
	}
	if err := q.MovePersonExternalIDs(ctx, dbq.MovePersonExternalIDsParams{Into: into, Source: from}); err != nil {
		return err
	}
	if c.personMerged != nil {
		if err := c.personMerged(ctx, tx, from, into); err != nil {
			return err
		}
	}
	return reindexPerson(ctx, tx, from, func() error { return q.DeletePerson(ctx, from) })
}

// PersonWorks groups credits by work. Lock each edited book role and
// update search once per work. Only authors can change the browse order.
func (c *Catalog) refreshCredits(ctx context.Context, tx *store.Tx, works []dbq.PersonWorksRow) error {
	q := dbq.New(tx)
	var authored []id.ID
	for i, w := range works {
		if w.Role == RoleAuthor {
			authored = append(authored, w.WorkID)
		}
		if field := roleField(w.Role); WorkKind(w.Kind) == KindBook && field != "" {
			if err := lockField(ctx, q, w.WorkID, field); err != nil {
				return err
			}
		}
		if i > 0 && works[i-1].WorkID == w.WorkID {
			continue
		}
		if err := reindexSearch(ctx, tx, w.WorkID); err != nil {
			return err
		}
	}
	libs, err := q.RefreshCreatorSort(ctx, id.Set(authored...))
	if err != nil {
		return err
	}
	c.tell(tx, libs)
	return nil
}

// PersonOf returns the person an external ID names. It returns ErrNotFound
// when no one has the ID.
func (c *Catalog) PersonOf(ctx context.Context, tx *store.Tx, x ExternalID) (id.ID, error) {
	person, err := dbq.New(tx).PersonByExternalID(ctx, dbq.PersonByExternalIDParams{Provider: x.Provider, Kind: x.Kind, ExtID: x.ID})
	if err != nil {
		return id.ID{}, notFound(err)
	}
	return person, nil
}

// DescribePerson writes a provider's biography of the person an external
// ID names, and returns that person. It returns ErrNotFound when no one has
// the ID.
func (c *Catalog) DescribePerson(ctx context.Context, tx *store.Tx, x ExternalID, overview string) (id.ID, error) {
	q := dbq.New(tx)
	person, err := q.PersonByExternalID(ctx, dbq.PersonByExternalIDParams{Provider: x.Provider, Kind: x.Kind, ExtID: x.ID})
	if err != nil {
		return id.ID{}, notFound(err)
	}
	if err := q.SetPersonOverview(ctx, dbq.SetPersonOverviewParams{ID: person, Overview: nullString(overview)}); err != nil {
		return id.ID{}, err
	}
	return person, nil
}

// roleField returns the book field that holds credits of a role, or "".
func roleField(role string) string {
	switch role {
	case RoleAuthor:
		return FieldAuthors
	case RoleNarrator:
		return FieldNarrators
	}
	return ""
}

// resolvePerson returns the person a credit names, and records ids as that
// person's. It picks the first of these:
//   - the person already named by any of ids;
//   - the oldest person with that name who has no other ID of the same
//     provider and kind;
//   - a new person.
//
// So two people who share a name are told apart once a provider says so,
// while credits from names alone, such as a book's tags, still merge.
func resolvePerson(ctx context.Context, q *dbq.Queries, name string, ids []ExternalID) (id.ID, error) {
	var person id.ID
	for _, x := range ids {
		p, err := q.PersonByExternalID(ctx, dbq.PersonByExternalIDParams{Provider: x.Provider, Kind: x.Kind, ExtID: x.ID})
		if err == nil {
			person = p
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return id.ID{}, err
		}
	}
	if person.IsZero() {
		named, err := q.PeopleNamed(ctx, name)
		if err != nil {
			return id.ID{}, err
		}
		for _, p := range named {
			theirs, err := q.PersonExternalIDs(ctx, p)
			if err != nil {
				return id.ID{}, err
			}
			conflict := slices.ContainsFunc(theirs, func(t dbq.PersonExternalIDsRow) bool {
				return slices.ContainsFunc(ids, func(x ExternalID) bool {
					return x.Provider == t.Provider && x.Kind == t.Kind && x.ID != t.ExtID
				})
			})
			if !conflict {
				person = p
				break
			}
		}
	}
	if person.IsZero() {
		person = id.New()
		if err := q.InsertPerson(ctx, dbq.InsertPersonParams{ID: person, Name: name, SortName: SortTitle(name)}); err != nil {
			return id.ID{}, err
		}
	}
	for _, x := range ids {
		err := q.InsertPersonExternalID(ctx, dbq.InsertPersonExternalIDParams{Provider: x.Provider, Kind: x.Kind, ExtID: x.ID, PersonID: person})
		if err != nil {
			return id.ID{}, err
		}
	}
	return person, nil
}
