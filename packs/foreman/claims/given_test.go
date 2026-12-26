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

func TestParseGivenKeepsABlankItemInItsPlace(t *testing.T) {
	proof := claims.Place{File: "a.go", First: 1, Last: 1}
	want := []claims.Given{
		{},
		{Text: "It builds.", Basis: "told", Proofs: []claims.Place{{}, proof}},
	}
	for name, input := range map[string]string{
		"YAML": `claims:
  -
  - text: It builds.
    basis: told
    proofs:
      - ~
      - {file: a.go, lines: 1}
`,
		"JSON": `{"claims":[null,{"text":"It builds.","basis":"told","proofs":[null,{"file":"a.go","lines":1}]}]}`,
	} {
		got, err := claims.ParseGiven([]byte(input))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, %v; want %+v", name, got, err, want)
		}
	}
}

func TestParseGivenRefuses(t *testing.T) {
	proof := func(keys string) string {
		return "claims:\n- {text: First., proofs: []}\n- text: |\n    Second\n    claim.\n  proofs:\n  - {file: a.go" + keys + "}\n"
	}
	named := []string{`claim 2 ("Second claim.")`, "a.go"}
	shape := func(line string) []string {
		return []string{line + ": a value of the wrong shape", "`claims` is a list", "`proofs` a list", "`whole` is true or false"}
	}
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
		"after a blank claim": {
			"claims:\n-\n- {text: Second., proofs: [{file: a.go}]}\n",
			[]string{`claim 2 ("Second.")`, "a.go", "neither"},
		},
		"claims that are a map":           {"claims: {text: a}\n", shape("line 1")},
		"claims starting with a break":    {`claims: "\nabc"`, shape("line 1")},
		"proofs with an early line break": {"claims:\n- {text: a, proofs: \"ab\\ncdefghijkl\"}\n", shape("line 2")},
		"a text that is a list":           {"claims:\n- {text: [a]}\n", shape("line 2")},
		"an unknown key with a break":     {`{"claims":[],"a\nb":1}`, []string{"unknown key a\nb"}},
	} {
		_, err := claims.ParseGiven([]byte(c.input))
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if strings.Contains(err.Error(), "claims.given") {
			t.Errorf("%s: %q names a Go type", name, err)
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

func TestParseUpdate(t *testing.T) {
	one := []claims.Given{{Text: "It builds.", Basis: "told"}}
	for name, c := range map[string]struct {
		input string
		given []claims.Given
		drop  []string
	}{
		"both":   {"claims:\n- {text: It builds., basis: told}\ndrop: [It runs.]\n", one, []string{"It runs."}},
		"claims": {`{"claims":[{"text":"It builds.","basis":"told"}]}`, one, nil},
		"drop":   {"drop:\n- It runs.\n- It stops.\n", nil, []string{"It runs.", "It stops."}},
	} {
		given, drop, err := claims.ParseUpdate([]byte(c.input))
		if err != nil || !reflect.DeepEqual(given, c.given) || !reflect.DeepEqual(drop, c.drop) {
			t.Errorf("%s: got %+v, %q, %v; want %+v, %q", name, given, drop, err, c.given, c.drop)
		}
	}
}

func TestParseUpdateRefuses(t *testing.T) {
	for name, c := range map[string]struct{ input, says string }{
		"empty input":             {"", "nothing to change"},
		"two empty lists":         {"claims: []\ndrop: []\n", "nothing to change"},
		"an unknown key":          {"drop: [a]\nextra: 1\n", "unknown key extra"},
		"a second document":       {"drop: [a]\n---\ndrop: [b]\n", "one document"},
		"a drop that is a string": {"drop: It runs.\n", "`drop` is a list of sentences"},
		"a proof with no lines":   {"claims:\n- {text: a, proofs: [{file: a.go}]}\n", "neither"},
	} {
		if _, _, err := claims.ParseUpdate([]byte(c.input)); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: got %v, want it to say %q", name, err, c.says)
		}
	}
	if _, err := claims.ParseGiven([]byte("claims: []\ndrop: [a]\n")); err == nil || !strings.Contains(err.Error(), "unknown key drop") {
		t.Errorf("ParseGiven took drop: %v", err)
	}
}
