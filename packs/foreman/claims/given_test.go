package claims_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/andycondon/loremason/packs/foreman/claims"
)

func TestParseGivenReadsClaimsAsYAMLOrJSON(t *testing.T) {
	want := []claims.Given{{
		Text:  "It builds.",
		Basis: "enforced",
		Proofs: []claims.Place{
			{File: "a.go", First: 12, Last: 20},
			{File: "b.go", First: 7, Last: 7},
			{File: "c.go", Whole: true},
		},
	}}
	for name, input := range map[string]string{
		"YAML": `claims:
  - text: It builds.
    basis: enforced
    proofs:
      - {file: a.go, lines: 12-20}
      - {file: b.go, lines: 7}
      - {file: c.go, whole: true}
`,
		"JSON": `{"claims":[{"text":"It builds.","basis":"enforced","proofs":[` +
			`{"file":"a.go","lines":"12-20"},{"file":"b.go","lines":7},{"file":"c.go","whole":true}]}]}`,
	} {
		got, err := claims.ParseGiven([]byte(input))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, %v; want %+v", name, got, err, want)
		}
	}
}

func TestParseGivenAllowsNoClaims(t *testing.T) {
	got, err := claims.ParseGiven([]byte("claims: []\n"))
	if err != nil || len(got) != 0 {
		t.Errorf("got %+v, %v; want no claims", got, err)
	}
}

func TestParseGivenRefuses(t *testing.T) {
	proof := func(keys string) string {
		return "claims:\n- {text: First., proofs: []}\n- text: |\n    Second\n    claim.\n  proofs:\n  - {file: a.go" + keys + "}\n"
	}
	named := []string{`claim 2 ("Second claim.")`, "a.go"}
	for name, c := range map[string]struct {
		input string
		says  []string
	}{
		"an unknown top key":       {"claims: []\nextra: 1\n", []string{"unknown key extra"}},
		"an unknown claim key":     {"claims:\n- {txt: a}\n", []string{"unknown key txt"}},
		"an unknown proof key":     {proof(", line: 3"), []string{"unknown key line"}},
		"a second document":        {"claims: []\n---\nclaims: []\n", []string{"one document"}},
		"empty input":              {"", []string{"`claims` is missing"}},
		"no claims key":            {"{}\n", []string{"`claims` is missing"}},
		"lines that are words":     {proof(", lines: twelve"), append([]string{"isn't a line number"}, named...)},
		"lines that are a list":    {proof(", lines: [1, 2]"), append([]string{"isn't a line number"}, named...)},
		"lines with three numbers": {proof(", lines: 1-2-3"), append([]string{"isn't a line number"}, named...)},
		"a number too large":       {proof(", lines: 99999999999999999999"), append([]string{"too large"}, named...)},
		"both lines and whole":     {proof(", lines: 3, whole: true"), append([]string{"not both"}, named...)},
		"neither lines nor whole":  {proof(""), append([]string{"neither"}, named...)},
		"a blank lines":            {proof(", lines: "), append([]string{"neither"}, named...)},
	} {
		_, err := claims.ParseGiven([]byte(c.input))
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		for _, say := range c.says {
			if !strings.Contains(err.Error(), say) {
				t.Errorf("%s: %q doesn't say %q", name, err, say)
			}
		}
	}
}

func TestParseGivenLetsThroughWhatIsRefusedLater(t *testing.T) {
	got, err := claims.ParseGiven([]byte(`claims:
- {basis: told, proofs: [{file: a.go, lines: 1}]}
- {text: No proof., basis: told}
- {text: No basis., proofs: [{file: a.go, lines: 20-12}]}
- {text: Unknown basis., basis: guessed, proofs: [{file: a.go, lines: 0}]}
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []claims.Given{
		{Basis: "told", Proofs: []claims.Place{{File: "a.go", First: 1, Last: 1}}},
		{Text: "No proof.", Basis: "told"},
		{Text: "No basis.", Proofs: []claims.Place{{File: "a.go", First: 20, Last: 12}}},
		{Text: "Unknown basis.", Basis: "guessed", Proofs: []claims.Place{{File: "a.go"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
