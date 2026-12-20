// Package workquery defines the rules shared by library grids and smart lists.
// It validates and serializes queries without reading the database.
package workquery

import (
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
)

// The limits of a Query, and its current format's version.
const (
	queryVersion = 2
	maxRules     = 20
	maxGroups    = 5 // including the root
	maxSortKeys  = 3
	maxValues    = 100
)

// SortRandom is the SortKey field that shuffles the works.
const SortRandom = "random"

// Query is what a query selects: kinds of works, a tree of rules, how
// they sort, and how they're capped.
type Query struct {
	Version    int                `json:"version"`
	Kinds      []catalog.WorkKind `json:"kinds"`
	LibraryIDs []id.ID            `json:"libraryIds,omitempty"`
	Where      *RuleGroup         `json:"where,omitempty"`
	Sort       []SortKey          `json:"sort,omitempty"`
	MaxWorks   *int               `json:"maxWorks,omitempty"`
}

// RuleGroup is a group of rules and sub-groups, joined by Match: "all" or
// "any". The root may hold groups, and those groups rules only.
type RuleGroup struct {
	Match  string      `json:"match"`
	Rules  []Rule      `json:"rules,omitempty"`
	Groups []RuleGroup `json:"groups,omitempty"`
}

// Rule is one condition: an operator on a field, with its values. Values
// are in the field type's canonical form.
type Rule struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values,omitempty"`
}

// SortKey is one key of the order: a sortable field, or SortRandom, with
// its direction, "asc" or "desc", or the field's default when empty.
type SortKey struct {
	Field     string `json:"field"`
	Direction string `json:"direction,omitempty"`
}
