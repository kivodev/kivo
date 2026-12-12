package workquery

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mmcdole/kivo/internal/id"
)

func TestRewritePerson(t *testing.T) {
	from, into, other := id.New(), id.New(), id.New()
	raw := fmt.Sprintf(`{"version":1,"kinds":["movie"],"where":{"match":"all",
		"rules":[
			{"field":"actor","op":"anyOf","values":["%[1]s","%[2]s"]},
			{"field":"title","op":"contains","values":["about %[1]s"]},
			{"field":"library","op":"anyOf","values":["%[1]s"]}
		],
		"groups":[{"match":"any","rules":[
			{"field":"director","op":"noneOf","values":["%[3]s"]}
		]}]}}`, from, other, strings.ToUpper(from.String()))
	got, err := RewritePerson(raw, from, into)
	if err != nil {
		t.Fatal(err)
	}
	q, problems := Parse(got)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	for i, want := range [][]string{{into.String(), other.String()}, {"about " + from.String()}, {from.String()}} {
		if values := q.Where.Rules[i].Values; !slices.Equal(values, want) {
			t.Errorf("rule %d values = %v, want %v", i, values, want)
		}
	}
	if values := q.Where.Groups[0].Rules[0].Values; !slices.Equal(values, []string{into.String()}) {
		t.Errorf("director values = %v, want [%s]", values, into)
	}
}

func TestRewritePersonUnchanged(t *testing.T) {
	from, into := id.New(), id.New()
	for _, raw := range []string{
		`{"kinds":`,
		`{ "version":1, "kinds":["movie"] }`,
		fmt.Sprintf(`{ "version":1, "kinds":["movie"], "where":{"match":"all","rules":[{"field":"title","op":"contains","values":["%s"]}]}}`, from),
		fmt.Sprintf(`{ "version":1, "kinds":["movie"], "where":{"match":"all","rules":[{"field":"actor","op":"anyOf","values":["%s","bad"]}]}}`, from),
	} {
		if got, err := RewritePerson(raw, from, into); err != nil || got != raw {
			t.Errorf("RewritePerson(%q) = %q, %v", raw, got, err)
		}
	}
}
