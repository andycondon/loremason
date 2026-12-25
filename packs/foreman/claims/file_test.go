package claims_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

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

func TestWriteKeepsTheLinesExactly(t *testing.T) {
	for name, lines := range map[string]string{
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
	} {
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
