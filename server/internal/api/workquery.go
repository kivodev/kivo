package api

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/workquery"
)

func (h *catalogHandlers) QueryWorks(ctx context.Context, req gen.QueryWorksRequestObject) (gen.QueryWorksResponseObject, error) {
	o, err := gridOptionsOf(req.Body.Offset, req.Body.Limit)
	if err != nil {
		return nil, err
	}
	v := callerOf(ctx).viewer
	// Only admins read the unmatched works alone.
	in := query.Scope{Library: deref(req.Body.LibraryID), Unmatched: deref(req.Body.Unmatched) && v.Admin()}
	page, err := h.query.QueryWorks(ctx, v, workQuery(req.Body.Query), in, o)
	var bad *workquery.InvalidError
	if errors.As(err, &bad) {
		return nil, invalid("invalid query", problemFields("/query", bad.Problems)...)
	}
	if err != nil {
		return nil, err
	}
	return gen.QueryWorks200JSONResponse(workPage(page, o.Offset == 0)), nil
}

// problemFields is a query's problems as field errors under prefix.
func problemFields(prefix string, problems []workquery.Problem) []gen.FieldError {
	out := make([]gen.FieldError, len(problems))
	for i, p := range problems {
		out[i] = field(prefix+p.Pointer, p.Code)
	}
	return out
}

// wireQuery converts a query for the wire.
func wireQuery(q workquery.Query) gen.WorkQuery {
	out := gen.WorkQuery{Version: &q.Version, Kinds: each(q.Kinds, func(k catalog.WorkKind) gen.WorkKind { return gen.WorkKind(k) }), MaxWorks: q.MaxWorks}
	if len(q.LibraryIDs) > 0 {
		out.LibraryIds = &q.LibraryIDs
	}
	if q.Where != nil {
		g := wireGroup(*q.Where)
		out.Where = &g
	}
	if len(q.Sort) > 0 {
		sort := each(q.Sort, func(k workquery.SortKey) gen.SortKey {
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

func wireGroup(g workquery.RuleGroup) gen.RuleGroup {
	out := gen.RuleGroup{Match: gen.RuleGroupMatch(g.Match)}
	if len(g.Rules) > 0 {
		rules := each(g.Rules, func(r workquery.Rule) gen.Rule {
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
func workQuery(q gen.WorkQuery) workquery.Query {
	out := workquery.Query{Version: deref(q.Version), LibraryIDs: deref(q.LibraryIds), MaxWorks: q.MaxWorks}
	for _, k := range q.Kinds {
		out.Kinds = append(out.Kinds, catalog.WorkKind(k))
	}
	if q.Where != nil {
		g := ruleGroup(*q.Where)
		out.Where = &g
	}
	for _, k := range deref(q.Sort) {
		out.Sort = append(out.Sort, workquery.SortKey{Field: k.Field, Direction: string(deref(k.Direction))})
	}
	return out
}

func ruleGroup(g gen.RuleGroup) workquery.RuleGroup {
	out := workquery.RuleGroup{Match: string(g.Match)}
	for _, r := range deref(g.Rules) {
		out.Rules = append(out.Rules, workquery.Rule{Field: r.Field, Op: r.Op, Values: deref(r.Values)})
	}
	for _, sub := range deref(g.Groups) {
		out.Groups = append(out.Groups, ruleGroup(sub))
	}
	return out
}

func (h *catalogHandlers) ListWorkFields(_ context.Context, _ gen.ListWorkFieldsRequestObject) (gen.ListWorkFieldsResponseObject, error) {
	return gen.ListWorkFields200JSONResponse{Items: each(workquery.Fields(), workField)}, nil
}

func workField(f workquery.Field) gen.WorkField {
	out := gen.WorkField{
		Field: f.Key, Name: f.Name, Type: gen.WorkFieldType(f.Type), Sortable: f.Sortable,
		Kinds: each(f.Kinds, func(k catalog.WorkKind) gen.WorkKind { return gen.WorkKind(k) }),
		Ops:   each(f.Ops, func(o workquery.FieldOp) gen.WorkFieldOp { return gen.WorkFieldOp{Op: o.Op, Arity: o.Arity} }),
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

func (h *catalogHandlers) ListWorkFieldValues(ctx context.Context, req gen.ListWorkFieldValuesRequestObject) (gen.ListWorkFieldValuesResponseObject, error) {
	// A misspelled scope must not silently return values from every library.
	params, err := url.ParseQuery(requestOf(ctx).rawQuery)
	if err != nil {
		return nil, invalid("invalid field-values query")
	}
	for key := range params {
		switch key {
		case "libraryId", "ids", "q", "kinds":
		default:
			return nil, invalid("unknown field-values parameter", field(key, "invalid"))
		}
	}
	lib := deref(req.Params.LibraryID)
	kinds := each(deref(req.Params.Kinds), func(k gen.WorkKind) catalog.WorkKind { return catalog.WorkKind(k) })
	values, err := h.query.FieldValues(ctx, callerOf(ctx).viewer, req.Field, lib, deref(req.Params.Q), deref(req.Params.Ids), kinds...)
	if err != nil {
		return nil, err
	}
	if req.Field == "contentRating" && !lib.IsZero() && len(values) > 0 {
		// The content ratings of the library's country come first, in that
		// country's order (G, PG, PG-13, R, NC-17, then the TV ratings).
		// Other ratings keep query's order.
		l, err := h.catalog.Library(ctx, lib)
		if err != nil {
			return nil, err
		}
		order := map[string]int{}
		for i, r := range h.metadata.ContentRatings(l.ContentRatingCountry) {
			order[r.Name] = i + 1
		}
		slices.SortStableFunc(values, func(a, b workquery.FieldValue) int {
			return cmp.Compare(cmp.Or(order[a.Value], len(order)+1), cmp.Or(order[b.Value], len(order)+1))
		})
	}
	return gen.ListWorkFieldValues200JSONResponse{Items: each(values, func(v workquery.FieldValue) gen.WorkFieldValue {
		return gen.WorkFieldValue{Value: v.Value, Name: v.Name}
	})}, nil
}
