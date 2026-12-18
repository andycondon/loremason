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
		"docs/a.md":                 "---\ndescription: See the `alpha:front` skill\n---\n`alpha:two`\n",
		"docs/sub/b.md":             "x",
		"docs/sub/c.txt":            "x",
		"docs/.hidden/d.md":         "`alpha:three`",
		".github/e.md":              "x",
		"notes/f.md":                "x",
	})
	repo := load(t, files)
	var entries []ScanEntry
	for i, e := range []string{"README.md", "./CLAUDE.md", "docs/**/*.md", ".github/e.md", "missing.md", "*.md", "alpha/skills/*/SKILL.md", "nowhere/**/*.md", "Readme.md", "docs", "notes/*.txt"} {
		entries = append(entries, ScanEntry{e, i + 3})
	}
	docs, unmatched, err := ReadScan(tree(files), repo, &Profile{Scan: entries})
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
	wantUnmatched := []ScanEntry{{"missing.md", 7}, {"nowhere/**/*.md", 10}, {"Readme.md", 11}, {"docs", 12}, {"notes/*.txt", 13}}
	if !slices.Equal(unmatched, wantUnmatched) {
		t.Errorf("unmatched = %v, want %v", unmatched, wantUnmatched)
	}
	wantSpans := []Span{{Pos: diag.Pos{Path: "README.md", Line: 1}, Ref: Ref{"alpha", "one"}, Text: "alpha:one"}}
	if s := byPath["README.md"].Spans; !slices.Equal(s, wantSpans) {
		t.Errorf("README.md spans = %v, want %v", s, wantSpans)
	}
	if s := byPath["docs/a.md"].Spans; len(s) != 1 || s[0].Line != 4 || s[0].Ref != (Ref{"alpha", "two"}) {
		t.Errorf("docs/a.md spans = %v, want alpha:two alone, at line 4", s)
	}
}

// A link a glob matches that loops, or leads to no file, counts as nothing
// there: no error, and no doc.
func TestReadScanSkipsALinkItCantFollow(t *testing.T) {
	files := shipping([]string{"alpha"}, map[string]string{"docs/a.md": "x", "README.md": "x"})
	fsys := symlinked(t, files, map[string]string{"docs/loop.md": "loop.md", "docs/dang.md": "nowhere.md", "docs/notdir.md": "../README.md/x.md"})
	repo, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	docs, _, err := ReadScan(fsys, repo, &Profile{Scan: []ScanEntry{{"docs/*.md", 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 || docs[0].Path != "docs/a.md" {
		t.Errorf("docs = %v, want docs/a.md alone", docs)
	}
}

func TestReadScanNothingToScan(t *testing.T) {
	files := shipping([]string{"alpha"}, nil)
	repo := load(t, files)
	for _, prof := range []*Profile{nil, {}} {
		docs, unmatched, err := ReadScan(tree(files), repo, prof)
		if docs != nil || unmatched != nil || err != nil {
			t.Errorf("ReadScan(%v) = %v, %v, %v; want nil, nil, nil", prof, docs, unmatched, err)
		}
	}
}

// Frontmatter that is a YAML mapping is skipped even when it holds YAML a
// record can't hold, such as a key written twice.
func TestReadScanSkipsFrontmatterWithADuplicateKey(t *testing.T) {
	files := shipping([]string{"alpha"}, map[string]string{
		"docs/dup.md": "---\ntitle: x\ntitle: y\ndescription: See the `alpha:ghost4` skill\n---\nbody\n",
	})
	docs, _, err := ReadScan(tree(files), load(t, files), &Profile{Scan: []ScanEntry{{"docs/dup.md", 3}}})
	if err != nil || len(docs) != 1 {
		t.Fatalf("got %v, %v", docs, err)
	}
	if s := docs[0].Spans; len(s) != 0 {
		t.Errorf("spans = %v, want none", s)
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

func TestReadScanThematicBreakIsNotFrontmatter(t *testing.T) {
	files := shipping([]string{"alpha"}, map[string]string{
		"README.md": "---\nIntro `alpha:one`\n---\nRest `alpha:two`\n",
	})
	docs, _, err := ReadScan(tree(files), load(t, files), &Profile{Scan: []ScanEntry{{"README.md", 3}}})
	if err != nil || len(docs) != 1 {
		t.Fatalf("got %v, %v", docs, err)
	}
	var got []string
	for _, sp := range docs[0].Spans {
		got = append(got, sp.Text)
	}
	if want := []string{"alpha:one", "alpha:two"}; !slices.Equal(got, want) {
		t.Errorf("spans = %q, want %q", got, want)
	}
}
