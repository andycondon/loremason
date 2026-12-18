package pluginlint

import (
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/diag"
)

// ---- ReadScan ----

func TestReadScan(t *testing.T) {
	files := shipping([]string{"alpha"}, map[string]string{
		"alpha/skills/one/SKILL.md": "---\nname: one\n---\n",
		"README.md":                 "Use `alpha:one`.\n",
		"CLAUDE.md":                 "x\n",
		"docs/a.md":                 "---\ntitle: x\n---\n`alpha:two`\n",
		"docs/sub/b.md":             "x",
		"docs/sub/c.txt":            "x",
		"docs/.hidden/d.md":         "`alpha:three`",
		".github/e.md":              "x",
		"notes/f.md":                "x",
	})
	repo := load(t, files)
	prof := &Profile{Scan: []string{"README.md", "./CLAUDE.md", "docs/**/*.md", ".github/e.md", "missing.md", "*.md", "alpha/skills/*/SKILL.md", "nowhere/**/*.md"}}
	docs, err := ReadScan(tree(files), repo, prof)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	byPath := map[string]Doc{}
	for _, d := range docs {
		got = append(got, d.Path)
		byPath[d.Path] = d
	}
	want := []string{".github/e.md", "CLAUDE.md", "README.md", "docs/a.md", "docs/sub/b.md"}
	if !slices.Equal(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
	wantSpans := []Span{{Pos: diag.Pos{Path: "README.md", Line: 1}, Ref: Ref{"alpha", "one"}, Text: "alpha:one"}}
	if s := byPath["README.md"].Spans; !slices.Equal(s, wantSpans) {
		t.Errorf("README.md spans = %v, want %v", s, wantSpans)
	}
	if s := byPath["docs/a.md"].Spans; len(s) != 1 || s[0].Line != 4 {
		t.Errorf("docs/a.md spans = %v, want one at line 4", s)
	}
}

func TestReadScanNothingToScan(t *testing.T) {
	files := shipping([]string{"alpha"}, nil)
	repo := load(t, files)
	for _, prof := range []*Profile{nil, {}} {
		docs, err := ReadScan(tree(files), repo, prof)
		if docs != nil || err != nil {
			t.Errorf("ReadScan(%v) = %v, %v; want nil, nil", prof, docs, err)
		}
	}
}

func TestReadScanRefusesEntries(t *testing.T) {
	files := shipping([]string{"alpha"}, nil)
	repo := load(t, files)
	for _, c := range []struct{ entry, want string }{
		{"../x.md", `.mason-lint.yaml: the scan entry "../x.md" is outside the repo`},
		{"/abs.md", `.mason-lint.yaml: the scan entry "/abs.md" is outside the repo`},
		{"a/../../x.md", `.mason-lint.yaml: the scan entry "a/../../x.md" is outside the repo`},
		{"docs/[.md", `.mason-lint.yaml: the scan entry "docs/[.md" isn't a valid glob`},
	} {
		_, err := ReadScan(tree(files), repo, &Profile{Scan: []string{c.entry}})
		if err == nil || err.Error() != c.want {
			t.Errorf("entry %q: error = %v, want %q", c.entry, err, c.want)
		}
	}
}

// ---- matchSegs ----

func TestMatchSegs(t *testing.T) {
	for _, c := range []struct {
		pat, name string
		want      bool
	}{
		{"docs/**/*.md", "docs/a.md", true},
		{"docs/**/*.md", "docs/x/y/a.md", true},
		{"docs/**/*.md", "docs/a.txt", false},
		{"**/*.md", "b.md", true},
		{"**/*.md", "a/b.md", true},
		{"*.md", "a/b.md", false},
		{"docs/*.md", "docs/x/a.md", false},
		{"docs/**", "docs/x/a.md", true},
		{"a/**/b/*.md", "a/b/c.md", true},
		{"README.md", "README.md", true},
		{"readme.md", "README.md", false},
	} {
		if got := matchSegs(strings.Split(c.pat, "/"), strings.Split(c.name, "/")); got != c.want {
			t.Errorf("matchSegs(%q, %q) = %v, want %v", c.pat, c.name, got, c.want)
		}
	}
}
