package pluginlint

import (
	"slices"
	"sort"
	"testing"
)

// msgs is each problem's message, sorted.
func msgs(ps []Problem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Msg)
	}
	sort.Strings(out)
	return out
}

// ---- spanDocs ----

func TestSpanDocs(t *testing.T) {
	files := shipping([]string{"alpha", "beta"}, map[string]string{
		"alpha/skills/s/SKILL.md": "`alpha:a`\n",
		"alpha/agents/g.md":       "`alpha:b`\n",
		"beta/skills/t/SKILL.md":  "x",
	})
	docs := spanDocs(Input{Repo: load(t, files)})
	var paths []string
	var counts []int
	for _, d := range docs {
		paths = append(paths, d.Path)
		counts = append(counts, len(d.Spans))
	}
	wantPaths := []string{"alpha/skills/s/SKILL.md", "alpha/agents/g.md", "beta/skills/t/SKILL.md"}
	if !slices.Equal(paths, wantPaths) {
		t.Errorf("paths = %v, want %v", paths, wantPaths)
	}
	if !slices.Equal(counts, []int{1, 1, 0}) {
		t.Errorf("span counts = %v, want [1 1 0]", counts)
	}
}

// ---- unknownReferences ----

func TestUnknownReferences(t *testing.T) {
	files := shipping([]string{"alpha", "beta"}, map[string]string{
		"alpha/skills/draft/SKILL.md": "---\nname: draft\ndescription: Uses `alpha:ghost`.\n---\nUse `alpha:check`, `/beta:review <task> [owner/repo]` and `alpha:draft`.\n\nBut `alpha:ghost` and `/beta:nothing now` are not shipped.\n\n```\n`alpha:fenced`\nalpha:fenced\n```\n\nPlain alpha:prose and `see alpha:longer` and `alpha:docs/a.md` and `Alpha:upper`.\n",
		"alpha/agents/check.md":       "---\nname: check\n---\n| a |\n|---|\n| `beta:ghost` |\n",
		"beta/skills/review/SKILL.md": "x",
	})
	// The fenced block, plain prose, a longer span, a path-like span and an
	// uppercase span yield nothing; the description's span is read.
	got := places(Lint(Input{Repo: load(t, files)}))
	want := []string{
		"alpha/agents/check.md:6 unknown-reference",
		"alpha/skills/draft/SKILL.md:3 unknown-reference",
		"alpha/skills/draft/SKILL.md:7 unknown-reference",
		"alpha/skills/draft/SKILL.md:7 unknown-reference",
	}
	if !slices.Equal(got, want) {
		t.Errorf("places = %v, want %v", got, want)
	}
}

func TestUnknownReferenceMessage(t *testing.T) {
	files := shipping([]string{"alpha"}, map[string]string{
		"alpha/skills/check/SKILL.md": "Use `alpha:chek` and `alpha:ghost`.\n",
	})
	ps := Lint(Input{Repo: load(t, files)})
	if len(ps) != 2 || ps[0].Line != 1 || ps[1].Line != 1 {
		t.Fatalf("problems = %v, want two at line 1", ps)
	}
	want := []string{
		"`alpha:chek` names neither a skill nor an agent the alpha plugin ships; did you mean `alpha:check`?",
		"`alpha:ghost` names neither a skill nor an agent the alpha plugin ships",
	}
	for i, w := range want {
		if ps[i].Msg != w {
			t.Errorf("Msg %d = %q, want %q", i, ps[i].Msg, w)
		}
	}
}

// ---- unknownPrefixes ----

func TestUnknownPrefixes(t *testing.T) {
	files := shipping([]string{"alpha", "beta"}, map[string]string{
		"alpha/skills/one/SKILL.md": "Use `gamma:thing`, `file:line`, `alpha:one` and `alpah:one`.\n",
	})
	prefix := Lint(Input{Repo: load(t, files)})
	wantPlaces := []string{
		"alpha/skills/one/SKILL.md:1 unknown-prefix",
		"alpha/skills/one/SKILL.md:1 unknown-prefix",
		"alpha/skills/one/SKILL.md:1 unknown-prefix",
	}
	if got := places(prefix); !slices.Equal(got, wantPlaces) {
		t.Errorf("places = %v, want %v", got, wantPlaces)
	}
	wantMsgs := []string{
		"`alpah:one` has the prefix alpah, which is no plugin the repo ships and isn't listed under not_plugins in .mason-lint.yaml; did you mean `alpha`?",
		"`file:line` has the prefix file, which is no plugin the repo ships and isn't listed under not_plugins in .mason-lint.yaml",
		"`gamma:thing` has the prefix gamma, which is no plugin the repo ships and isn't listed under not_plugins in .mason-lint.yaml",
	}
	if got := msgs(prefix); !slices.Equal(got, wantMsgs) {
		t.Errorf("msgs = %q, want %q", got, wantMsgs)
	}

	files[".mason-lint.yaml"] = "version: 1\nnot_plugins: [file]\n"
	p, err := loadProfile(t, files)
	if err != nil {
		t.Fatalf("loadProfile: %v", err)
	}
	var got []string
	for _, pr := range Lint(Input{Repo: load(t, files), Profile: p}) {
		if pr.Code == CodeUnknownPrefix {
			got = append(got, pr.Msg[:7])
		}
	}
	if len(got) != 2 || got[0] != "`alpah:" || got[1] != "`gamma:" {
		t.Errorf("with profile, prefix problems = %q, want alpah and gamma", got)
	}
}

func TestShippedPrefixIgnoresNotPlugins(t *testing.T) {
	files := shipping([]string{"alpha"}, map[string]string{
		"alpha/skills/one/SKILL.md": "`alpha:ghost`\n",
		".mason-lint.yaml":          "version: 1\nnot_plugins: [alpha]\n",
	})
	p, err := loadProfile(t, files)
	if err != nil {
		t.Fatalf("loadProfile: %v", err)
	}
	got := places(Lint(Input{Repo: load(t, files), Profile: p}))
	want := []string{"alpha/skills/one/SKILL.md:1 unknown-reference"}
	if !slices.Equal(got, want) {
		t.Errorf("places = %v, want %v", got, want)
	}
}

func TestSpanChecksReadScannedFiles(t *testing.T) {
	files := shipping([]string{"alpha"}, map[string]string{
		"alpha/skills/one/SKILL.md": "x",
		"README.md":                 "| Skill |\n|---|\n| `alpha:one` |\n| `alpha:two` |\n\nAnd `gamma:x`.\n",
	})
	repo := load(t, files)
	prof := &Profile{Scan: []ScanEntry{{"README.md", 2}}}
	scanned, _, err := ReadScan(tree(files), repo, prof)
	if err != nil {
		t.Fatal(err)
	}
	got := places(Lint(Input{Repo: repo, Profile: prof, Scanned: scanned}))
	want := []string{"README.md:4 unknown-reference", "README.md:6 unknown-prefix"}
	if !slices.Equal(got, want) {
		t.Errorf("places = %v, want %v", got, want)
	}
	docs := spanDocs(Input{Repo: repo, Scanned: scanned})
	if n := len(docs); n != 2 || docs[0].Path != "alpha/skills/one/SKILL.md" || docs[1].Path != "README.md" {
		t.Errorf("spanDocs paths = %v, want the shipped skill then README.md", docs)
	}
}
