package workquery

import (
	"slices"
	"testing"

	"github.com/mmcdole/kivo/internal/catalog"
)

func where(rules ...Rule) *RuleGroup { return &RuleGroup{Match: "all", Rules: rules} }

func TestQueryValidation(t *testing.T) {
	cases := []struct {
		name string
		q    Query
		at   string
	}{
		{"no kinds", Query{}, "/kinds"},
		{"extra refused", Query{Kinds: []catalog.WorkKind{catalog.KindExtra}}, "/kinds/0"},
		{"newer version", Query{Version: 99, Kinds: []catalog.WorkKind{catalog.KindMovie}}, "/version"},
		{"empty group", Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Where: &RuleGroup{Match: "all"}}, "/where"},
		{"bad match", Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Where: &RuleGroup{Match: "x", Rules: []Rule{{Field: "year", Op: "isSet"}}}}, "/where/match"},
		{"unknown field", Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Where: where(Rule{Field: "nope", Op: "isSet"})}, "/where/rules/0/field"},
		{"unknown op", Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Where: where(Rule{Field: "year", Op: "contains", Values: []string{"1"}})}, "/where/rules/0/op"},
		{"wrong arity", Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Where: where(Rule{Field: "year", Op: "between", Values: []string{"1"}})}, "/where/rules/0/values"},
		{"bad value", Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Where: where(Rule{Field: "year", Op: "eq", Values: []string{"x"}})}, "/where/rules/0/values/0"},
		{"nested too deep", Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Where: &RuleGroup{Match: "all", Groups: []RuleGroup{{Match: "all", Groups: []RuleGroup{{Match: "all", Rules: []Rule{{Field: "year", Op: "isSet"}}}}}}}}, "/where/groups/0/groups"},
		{"unsortable", Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Sort: []SortKey{{Field: "genre"}}}, "/sort/0/field"},
		{"random with another", Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Sort: []SortKey{{Field: "random"}, {Field: "year"}}}, "/sort/0/field"},
		{"bad within", Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Where: where(Rule{Field: "addedAt", Op: "within", Values: []string{"30"}})}, "/where/rules/0/values/0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.q.Validate()
			if !slices.ContainsFunc(got, func(p Problem) bool { return p.Pointer == c.at }) {
				t.Errorf("want a problem at %s; got %v", c.at, got)
			}
		})
	}
	zero, kinds := 0, []catalog.WorkKind{catalog.KindMovie}
	groups := make([]RuleGroup, 5)
	for i := range groups {
		groups[i] = RuleGroup{Match: "all", Rules: []Rule{{Field: "year", Op: "isSet"}}}
	}
	values := make([]string, 101)
	for i := range values {
		values[i] = "x"
	}
	for _, c := range []struct {
		name, at, code string
		q              Query
	}{
		{"maxWorks 0", "/maxWorks", "invalid", Query{Kinds: kinds, MaxWorks: &zero}},
		{"negative version", "/version", "invalid", Query{Version: -1, Kinds: kinds}},
		{"NaN", "/where/rules/0/values/0", "invalid", Query{Kinds: kinds, Where: where(Rule{Field: "year", Op: "eq", Values: []string{"NaN"}})}},
		{"Inf", "/where/rules/0/values/0", "invalid", Query{Kinds: kinds, Where: where(Rule{Field: "year", Op: "eq", Values: []string{"Inf"}})}},
		{"only punctuation", "/where/rules/0/values/0", "invalid", Query{Kinds: kinds, Where: where(Rule{Field: "title", Op: "contains", Values: []string{"!!!"}})}},
		{"101 values", "/where/rules/0/values", "tooLarge", Query{Kinds: kinds, Where: where(Rule{Field: "genre", Op: "anyOf", Values: values})}},
		{"six groups", "/where", "tooLarge", Query{Kinds: kinds, Where: &RuleGroup{Match: "all", Groups: groups}}},
		{"four sort keys", "/sort", "tooLarge", Query{Kinds: kinds, Sort: []SortKey{{Field: "year"}, {Field: "title"}, {Field: "rating"}, {Field: "addedAt"}}}},
	} {
		if got := c.q.Validate(); !slices.Contains(got, Problem{Pointer: c.at, Code: c.code}) {
			t.Errorf("%s: want %s %s; got %v", c.name, c.at, c.code, got)
		}
	}

	// Past the rule limit.
	many := make([]Rule, 21)
	for i := range many {
		many[i] = Rule{Field: "year", Op: "isSet"}
	}
	if got := (Query{Kinds: []catalog.WorkKind{catalog.KindMovie}, Where: where(many...)}).Validate(); !slices.ContainsFunc(got, func(p Problem) bool { return p.Code == "tooLarge" }) {
		t.Errorf("21 rules: %v", got)
	}
}
