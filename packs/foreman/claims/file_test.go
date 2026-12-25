package claims_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andycondon/loremason/packs/foreman/claims"
	"go.yaml.in/yaml/v3"
)

// folder is a temp folder with a docs folder in it.
func folder(t *testing.T) string {
	t.Helper()
	top := t.TempDir()
	if err := os.Mkdir(filepath.Join(top, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	return top
}

func readBack(t *testing.T, top, file string) (claims.Saved, string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	var s claims.Saved
	if err := yaml.Unmarshal(data, &s); err != nil {
		t.Fatalf("%v in\n%s", err, data)
	}
	return s, string(data)
}

func saved(text string, proofs ...claims.Proof) claims.Saved {
	return claims.Saved{Page: "docs/guide.md", Claims: []claims.Claim{{Text: text, Basis: claims.Told, Proofs: proofs}}}
}

func TestWritePutsTheClaimsBesideThePage(t *testing.T) {
	top := folder(t)
	file, err := claims.Write(top, saved("It builds.",
		claims.Proof{File: "a.go", Name: "Build", Lines: "func Build() {\n}\n"},
		claims.Proof{File: "b.go", Hash: "abc"}))
	if err != nil || file != "docs/guide.claims.yaml" {
		t.Fatalf("got %q, %v; want docs/guide.claims.yaml", file, err)
	}
	_, data := readBack(t, top, file)
	want := `# foreman docs save writes this file; don't edit it by hand.
page: docs/guide.md
claims:
    - text: It builds.
      basis: told
      proofs:
        - file: a.go
          name: Build
          lines: |
            func Build() {
            }
        - file: b.go
          hash: abc
`
	if data != want {
		t.Errorf("got\n%s\nwant\n%s", data, want)
	}
}

func TestWriteReplacesTheWholeFile(t *testing.T) {
	top := folder(t)
	if _, err := claims.Write(top, saved("The old claim, which is the longer one.", claims.Proof{File: "old.go", Hash: "1"})); err != nil {
		t.Fatal(err)
	}
	want := saved("New.", claims.Proof{File: "new.go", Hash: "2"})
	file, err := claims.Write(top, want)
	if err != nil {
		t.Fatal(err)
	}
	got, data := readBack(t, top, file)
	if !reflect.DeepEqual(got, want) || strings.Contains(data, "old.go") {
		t.Errorf("the first set is still there:\n%s", data)
	}
	entries, err := os.ReadDir(filepath.Join(top, "docs"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("got %v, want only the claims file", entries)
	}
}

// exactLines are texts that YAML could change.
var exactLines = map[string]string{
	"tabs":                        "func f() {\n\treturn\n}\n",
	"a leading tab":               "\treturn nil\n\t}\n",
	"leading spaces":              "    a\n  b\n",
	"trailing spaces":             "a  \nb \n",
	"CRLF":                        "a\r\nb\r\n",
	"a leading blank line":        "\nfoo\n",
	"a blank line, then a tab":    "\n\tfoo\n",
	"a --- line":                  "a\n---\nb\n",
	"starting with a --- line":    "---\ntitle: x\n---\n",
	"Unicode's line breaks":       "a\u2028b\u2029c\u0085d\n",
	"bytes that aren't UTF-8":     "a\xff\xfe\nb\n",
	"a word YAML reads otherwise": "null",
}

func TestWriteKeepsTheLinesExactly(t *testing.T) {
	for name, lines := range exactLines {
		top := folder(t)
		want := saved(lines, claims.Proof{File: "a.go", Name: lines, Lines: lines})
		file, err := claims.Write(top, want)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, data := readBack(t, top, file); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %q, want %q, from\n%s", name, got.Claims[0].Proofs[0].Lines, lines, data)
		}
	}
}

func TestReadGivesBackWhatWriteWrote(t *testing.T) {
	for name, want := range map[string]claims.Saved{
		"no claims": {Page: "docs/guide.md", Claims: []claims.Claim{}},
		"each kind of proof": saved("It builds.",
			claims.Proof{File: "a.go", Name: "Build", Lines: "func Build() {\n}"}, claims.Proof{File: "b.go", Hash: "abc"}),
	} {
		top := folder(t)
		assertReadsBack(t, name, top, want)
	}
	for name, lines := range exactLines {
		top := folder(t)
		assertReadsBack(t, name, top, saved(lines, claims.Proof{File: "a.go", Name: lines, Lines: lines}))
	}
}

func assertReadsBack(t *testing.T, name, top string, want claims.Saved) {
	t.Helper()
	file, err := claims.Write(top, want)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	got, err := claims.Read(os.DirFS(top), file)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %+v, want %+v", name, got, want)
	}
}

func TestReadGivesBackHowManyPlacesHaveTheLines(t *testing.T) {
	top := folder(t)
	want := saved("It builds.", claims.Proof{File: "a.go", Name: "Build", Lines: "go()", Copies: 2})
	assertReadsBack(t, "copies", top, want)
	_, data := readBack(t, top, "docs/guide.claims.yaml")
	if part := "          lines: go()\n          copies: 2\n"; !strings.Contains(data, part) {
		t.Errorf("got\n%s\nwant it to hold\n%s", data, part)
	}
}

func TestReadRefusesAFileThatCouldLoseAClaim(t *testing.T) {
	const page = "page: docs/a.md\n"
	claim := func(proofs string) string { return page + "claims:\n- text: It works.\n  proofs: " + proofs + "\n" }
	for name, tc := range map[string]struct{ text, want string }{
		"not YAML":            {"page: [", "yaml:"},
		"an unknown key":      {page + "claims: []\nmore: 1\n", "line 3: unknown key more"},
		"a wrong shape":       {page + "claims: 1\n", "a value of the wrong shape: `claims` is a list"},
		"copies not a number": {claim("[{file: a, lines: x, copies: two}]"), "`copies` is a number"},
		"a second document":   {page + "claims: []\n---\nx: 1\n", "one document"},
		"empty":               {"", "`page` is missing or blank"},
		"no page":             {"claims: []\n", "`page` is missing or blank"},
		"no claims":           {page, "`claims` is missing or blank"},
		"blank claims":        {page + "claims:\n", "`claims` is missing or blank"},
		"a blank claim":       {page + "claims:\n-\n", "claim 1 is blank"},
		"no text":             {page + "claims:\n- proofs: [{file: a, hash: b}]\n", "the claim has no text"},
		"no proof":            {claim("[]"), `claim 1 ("It works."): the claim has no proof`},
		"a blank proof":       {claim("[~]"), "a proof names no file"},
		"no file":             {claim("[{hash: b}]"), "a proof names no file"},
		"no lines or hash":    {claim("[{file: a}]"), "either `lines` or `hash`"},
		"both lines and hash": {claim("[{file: a, lines: x, hash: b}]"), "either `lines` or `hash`"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := claims.Read(fstest.MapFS{"docs/a.claims.yaml": {Data: []byte(tc.text)}}, "docs/a.claims.yaml")
			if err == nil || !strings.HasPrefix(err.Error(), "docs/a.claims.yaml: ") || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want %q", err, tc.want)
			}
			if err != nil && strings.Contains(err.Error(), "claims.onDisk") {
				t.Errorf("a Go type is named: %v", err)
			}
		})
	}
	if _, err := claims.Read(fstest.MapFS{}, "no.claims.yaml"); err == nil || err.Error() != "no.claims.yaml: the file isn't there" {
		t.Errorf("got %v", err)
	}
}
