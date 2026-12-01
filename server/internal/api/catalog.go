package api

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/query"
)

func (h *handlers) SearchWorks(ctx context.Context, req gen.SearchWorksRequestObject) (gen.SearchWorksResponseObject, error) {
	pg, err := pagingOf(nil, req.Params.Limit)
	if err != nil {
		return nil, err
	}
	r, err := h.deps.Query.Search(ctx, callerOf(ctx).viewer, req.Params.Q, pg.limit)
	if err != nil {
		return nil, err
	}
	out := gen.SearchResults{
		Works: summaries(r.Works), People: make([]gen.PersonSummary, len(r.People)), Collections: each(r.Collections, collectionSummary),
	}
	for i, p := range r.People {
		out.People[i] = gen.PersonSummary{ID: p.ID, Name: p.Name, Photo: imageRef(p.Photo), Role: p.Role, WorkCount: p.Roots}
	}
	return gen.SearchWorks200JSONResponse(out), nil
}

func (h *handlers) GetPerson(ctx context.Context, req gen.GetPersonRequestObject) (gen.GetPersonResponseObject, error) {
	p, err := h.deps.Query.Person(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetPerson200JSONResponse(person(p)), nil
}

func (h *handlers) UpdatePerson(ctx context.Context, req gen.UpdatePersonRequestObject) (gen.UpdatePersonResponseObject, error) {
	v := callerOf(ctx).viewer
	if _, err := h.deps.Query.Person(ctx, v, req.ID); err != nil {
		return nil, err
	}
	into, err := h.deps.Catalog.RenamePerson(ctx, req.ID, req.Body.Name)
	if err != nil {
		return nil, err
	}
	p, err := h.deps.Query.Person(ctx, v, into)
	if err != nil {
		return nil, err
	}
	return gen.UpdatePerson200JSONResponse(person(p)), nil
}

// person is a person's page on the wire.
func person(p query.Person) gen.Person {
	out := gen.Person{
		ID: p.ID, Name: p.Name, Overview: opt(p.Overview), Photo: imageRef(p.Photo), Works: summaries(p.Roots),
		BookSeries: []gen.BookSeries{}, Standalone: summaries(p.Standalone), Narrated: summaries(p.Narrated),
	}
	for _, s := range p.Series {
		out.BookSeries = append(out.BookSeries, bookSeries(s))
	}
	return out
}

func (h *handlers) GetBookSeries(ctx context.Context, req gen.GetBookSeriesRequestObject) (gen.GetBookSeriesResponseObject, error) {
	s, err := h.deps.Query.Series(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetBookSeries200JSONResponse(bookSeries(s)), nil
}

func (h *handlers) UpdateBookSeries(ctx context.Context, req gen.UpdateBookSeriesRequestObject) (gen.UpdateBookSeriesResponseObject, error) {
	v := callerOf(ctx).viewer
	if _, err := h.deps.Query.Series(ctx, v, req.ID); err != nil {
		return nil, err
	}
	into, err := h.deps.Catalog.RenameSeries(ctx, req.ID, req.Body.Name)
	if err != nil {
		return nil, err
	}
	s, err := h.deps.Query.Series(ctx, v, into)
	if err != nil {
		return nil, err
	}
	return gen.UpdateBookSeries200JSONResponse(bookSeries(s)), nil
}

func (h *handlers) QueryWorks(ctx context.Context, req gen.QueryWorksRequestObject) (gen.QueryWorksResponseObject, error) {
	o, err := gridOptionsOf(req.Body.Offset, req.Body.Limit)
	if err != nil {
		return nil, err
	}
	v := callerOf(ctx).viewer
	// Only admins read the unmatched works alone.
	in := query.Scope{Library: deref(req.Body.Library), Unmatched: deref(req.Body.Unmatched) && v.Admin()}
	page, err := h.deps.Query.QueryWorks(ctx, v, workQuery(req.Body.Query), in, o)
	var bad *query.InvalidQueryError
	if errors.As(err, &bad) {
		return nil, invalid("invalid query", problemFields("/query", bad.Problems)...)
	}
	if err != nil {
		return nil, err
	}
	return gen.QueryWorks200JSONResponse(workPage(page, o.Offset == 0)), nil
}

// problemFields is a query's problems as field errors under prefix.
func problemFields(prefix string, problems []query.QueryProblem) []gen.FieldError {
	out := make([]gen.FieldError, len(problems))
	for i, p := range problems {
		out[i] = field(prefix+p.Pointer, p.Code)
	}
	return out
}

// wireQuery converts a query for the wire.
func wireQuery(q query.WorkQuery) gen.WorkQuery {
	out := gen.WorkQuery{Version: &q.Version, Kinds: each(q.Kinds, func(k catalog.WorkKind) gen.WorkKind { return gen.WorkKind(k) }), MaxWorks: q.MaxWorks}
	if q.Where != nil {
		g := wireGroup(*q.Where)
		out.Where = &g
	}
	if len(q.Sort) > 0 {
		sort := each(q.Sort, func(k query.SortKey) gen.SortKey {
			key := gen.SortKey{Field: k.Field}
			if k.Direction != "" {
				key.Direction = ptr(gen.SortDirection(k.Direction))
			}
			return key
		})
		out.Sort = &sort
	}
	return out
}

func wireGroup(g query.RuleGroup) gen.RuleGroup {
	out := gen.RuleGroup{Match: gen.RuleGroupMatch(g.Match)}
	if len(g.Rules) > 0 {
		rules := each(g.Rules, func(r query.Rule) gen.Rule {
			rule := gen.Rule{Field: r.Field, Op: r.Op}
			if len(r.Values) > 0 {
				rule.Values = &r.Values
			}
			return rule
		})
		out.Rules = &rules
	}
	if len(g.Groups) > 0 {
		groups := each(g.Groups, wireGroup)
		out.Groups = &groups
	}
	return out
}

// workQuery converts a query from the wire.
func workQuery(q gen.WorkQuery) query.WorkQuery {
	out := query.WorkQuery{Version: deref(q.Version), MaxWorks: q.MaxWorks}
	for _, k := range q.Kinds {
		out.Kinds = append(out.Kinds, catalog.WorkKind(k))
	}
	if q.Where != nil {
		g := ruleGroup(*q.Where)
		out.Where = &g
	}
	for _, k := range deref(q.Sort) {
		out.Sort = append(out.Sort, query.SortKey{Field: k.Field, Direction: string(deref(k.Direction))})
	}
	return out
}

func ruleGroup(g gen.RuleGroup) query.RuleGroup {
	out := query.RuleGroup{Match: string(g.Match)}
	for _, r := range deref(g.Rules) {
		out.Rules = append(out.Rules, query.Rule{Field: r.Field, Op: r.Op, Values: deref(r.Values)})
	}
	for _, sub := range deref(g.Groups) {
		out.Groups = append(out.Groups, ruleGroup(sub))
	}
	return out
}

func (h *handlers) ListWorkFields(_ context.Context, _ gen.ListWorkFieldsRequestObject) (gen.ListWorkFieldsResponseObject, error) {
	return gen.ListWorkFields200JSONResponse{Items: each(query.WorkFields(), workField)}, nil
}

func workField(f query.WorkField) gen.WorkField {
	out := gen.WorkField{
		Field: f.Field, Name: f.Name, Type: gen.WorkFieldType(f.Type), Sortable: f.Sortable,
		Kinds: each(f.Kinds, func(k catalog.WorkKind) gen.WorkKind { return gen.WorkKind(k) }),
		Ops:   each(f.Ops, func(o query.FieldOp) gen.WorkFieldOp { return gen.WorkFieldOp{Op: o.Op, Arity: o.Arity} }),
		Unit:  opt(f.Unit),
	}
	if f.DefaultDirection != "" {
		out.DefaultDirection = ptr(gen.SortDirection(f.DefaultDirection))
	}
	if f.ValueSource != "" {
		out.ValueSource = ptr(gen.WorkFieldValueSource(f.ValueSource))
	}
	return out
}

func (h *handlers) ListWorkFieldValues(ctx context.Context, req gen.ListWorkFieldValuesRequestObject) (gen.ListWorkFieldValuesResponseObject, error) {
	lib := deref(req.Params.Library)
	values, err := h.deps.Query.FieldValues(ctx, callerOf(ctx).viewer, req.Field, lib, deref(req.Params.Q), deref(req.Params.Ids))
	if err != nil {
		return nil, err
	}
	if req.Field == "contentRating" && !lib.IsZero() {
		// The content ratings of the library's country come first, in that
		// country's order (G, PG, PG-13, R, NC-17, then the TV ratings).
		// Other ratings keep query's order.
		l, err := h.deps.Catalog.Library(ctx, lib)
		if err != nil {
			return nil, err
		}
		order := map[string]int{}
		for i, r := range h.deps.Metadata.ContentRatings(l.ContentRatingCountry) {
			order[r.Name] = i + 1
		}
		slices.SortStableFunc(values, func(a, b query.FieldValue) int {
			return cmp.Compare(cmp.Or(order[a.Value], len(order)+1), cmp.Or(order[b.Value], len(order)+1))
		})
	}
	return gen.ListWorkFieldValues200JSONResponse{Items: each(values, func(v query.FieldValue) gen.WorkFieldValue {
		return gen.WorkFieldValue{Value: v.Value, Name: v.Name}
	})}, nil
}
