package workquery

import "encoding/json"

// Parse keeps decodable rules so the editor can show validation problems
// alongside them. Only a query with no problems can run.
func Parse(raw string) (Query, []Problem) {
	var q Query
	if err := json.Unmarshal([]byte(raw), &q); err != nil {
		return Query{}, []Problem{{Code: "invalid"}}
	}
	return q, q.Validate()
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
