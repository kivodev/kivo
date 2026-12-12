package workquery

import "github.com/mmcdole/kivo/internal/id"

// RewritePerson redirects person rules after a merge. Invalid queries and
// queries with no matching rule keep their original representation.
func RewritePerson(raw string, from, into id.ID) (string, error) {
	q, problems := Parse(raw)
	if len(problems) != 0 || q.Where == nil || !q.Where.movePerson(from, into) {
		return raw, nil
	}
	return q.Saved()
}

func (g *RuleGroup) movePerson(from, into id.ID) bool {
	changed := false
	for _, rule := range g.Rules {
		if fieldsByKey[rule.Field].Type != FieldPerson {
			continue
		}
		for i, value := range rule.Values {
			if person, err := id.Parse(value); err == nil && person == from {
				rule.Values[i] = into.String()
				changed = true
			}
		}
	}
	for i := range g.Groups {
		if g.Groups[i].movePerson(from, into) {
			changed = true
		}
	}
	return changed
}
