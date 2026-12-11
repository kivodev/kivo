package workquery

import "encoding/json"

// Parse decodes and validates a saved smart list before it can be compiled.
func Parse(raw string) (Query, []Problem) {
	var q Query
	if err := json.Unmarshal([]byte(raw), &q); err != nil {
		return Query{}, []Problem{{Code: "invalid"}}
	}
	if problems := q.Validate(); len(problems) > 0 {
		return Query{}, problems
	}
	return q, nil
}

// Saved validates the query and stamps the stored JSON with the current version.
func (q Query) Saved() (string, error) {
	if problems := q.Validate(); len(problems) > 0 {
		return "", &InvalidError{Problems: problems}
	}
	q.Version = queryVersion
	b, err := json.Marshal(q)
	return string(b), err
}
