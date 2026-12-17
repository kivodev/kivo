package api

import (
	"context"
	"testing"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
)

func TestPersonBiography(t *testing.T) {
	e := newEnv(t, serving{TMDbKey: "test-key"})
	actor := catalog.ExternalID{Provider: "tmdb", Kind: "person", ID: "42"}
	var person id.ID
	e.b.Write(func(ctx context.Context, tx *store.Tx) error {
		m := catalog.WorkMetadata{
			Title:   "Heatwave Seeded",
			Credits: []catalog.Credit{{Name: "A. Player", Role: "actor", ExternalIDs: []catalog.ExternalID{actor}}},
		}
		if err := e.b.Catalog.UpdateMetadata(ctx, tx, e.heat.Work, m); err != nil {
			return err
		}
		var err error
		person, err = e.b.Catalog.PersonOf(ctx, tx, actor)
		if err != nil {
			return err
		}
		now := time.Now()
		_, err = tx.ExecContext(ctx, `INSERT INTO provider_cache (provider, key, body, fetched_at, expires_at)
   VALUES ('tmdb', '/person/42?language=en', ?, ?, ?)`,
			[]byte(`{"biography":"From TMDb"}`), now.UnixMilli(), now.Add(time.Hour).UnixMilli())
		return err
	})
	read := func() any {
		return decode[map[string]any](t, e.do("GET", "/api/v1/people/"+person.String(), e.adminToken, nil))["overview"]
	}
	if got := read(); got != "From TMDb" {
		t.Fatalf("provider biography: %v", got)
	}
	e.b.Write(func(ctx context.Context, tx *store.Tx) error {
		_, err := e.b.Catalog.DescribePerson(ctx, tx, actor, "Already saved")
		return err
	})
	if got := read(); got != "Already saved" {
		t.Fatalf("saved biography: %v", got)
	}
}
