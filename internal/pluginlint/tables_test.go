package pluginlint

import (
	"slices"
	"testing"
)

// ---- ReadTables ----

func TestReadTablesMapped(t *testing.T) {
	profile := `version: 1
tables:
  - file: README.md
    header: Skill
    lists: skills
  - file: README.md
    header: Agent
    lists: agents
  - file: ./docs/x.md
    header: Plugin
    lists: plugins
  - file: gone.md
    header: Plugin
    lists: plugins
  - file: Readme.md
    header: Skill
    lists: skills
`
	fsys := tree(shipping([]string{"alpha"}, map[string]string{
		ProfilePath: profile,
		"README.md": "# R\n\n| Skill | x |\n|---|---|\n| `a:s1` | y |\n\n| Skill | z |\n|---|---|\n| `a:s2` | y |\n",
		"docs/x.md": "| Plugin | Brings |\n|---|---|\n| `a` | b |\n",
	}))
	r, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	p, err := LoadProfile(fsys, r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadTables(fsys, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("got %d mapped tables, want 5", len(got))
	}
	if !got[0].File || got[0].Found == nil || got[0].Found.Line != 3 {
		t.Errorf("first = %+v", got[0])
	}
	if !got[1].File || got[1].Found != nil {
		t.Errorf("missing header = %+v", got[1])
	}
	if got[2].Entry.File != "docs/x.md" || !got[2].File || got[2].Found == nil {
		t.Errorf("cleaned path = %+v", got[2])
	}
	if got[3].File || got[3].Found != nil {
		t.Errorf("gone = %+v", got[3])
	}
	if got[4].File || got[4].Found != nil {
		t.Errorf("exact case = %+v", got[4])
	}
}

func TestReadTablesWithoutProfile(t *testing.T) {
	fsys := tree(nil)
	for _, p := range []*Profile{nil, {}} {
		if got, err := ReadTables(fsys, p); got != nil || err != nil {
			t.Errorf("ReadTables(%+v) = %v, %v; want nil, nil", p, got, err)
		}
	}
}

// tableProblems is the table problems Lint reports for a repo made of files.
func tableProblems(t *testing.T, files map[string]string) []Problem {
	t.Helper()
	repo := load(t, files)
	prof, err := LoadProfile(tree(files), repo)
	if err != nil {
		t.Fatalf("LoadProfile: %v", err)
	}
	tables, err := ReadTables(tree(files), prof)
	if err != nil {
		t.Fatalf("ReadTables: %v", err)
	}
	var out []Problem
	for _, p := range Lint(Input{Repo: repo, Profile: prof, Tables: tables}) {
		switch p.Code {
		case CodeTableNotFound, CodeTableOmits, CodeTableUnshipped:
			out = append(out, p)
		}
	}
	return out
}

func wantSame(t *testing.T, name string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", name, got, want)
	}
}

// ---- tablesNotFound ----

func TestTableChecksAreResolutionChecks(t *testing.T) {
	for _, code := range []Code{CodeTableNotFound, CodeTableOmits, CodeTableUnshipped} {
		found := false
		for _, c := range checks {
			if c.Code == code {
				found = true
				if c.Kind != Resolution {
					t.Errorf("%s kind = %v, want resolution", code, c.Kind)
				}
			}
		}
		if !found {
			t.Errorf("%s is not in checks", code)
		}
	}
}

func TestTablesNotFound(t *testing.T) {
	files := shipping([]string{"alpha"}, map[string]string{
		".mason-lint.yaml": "version: 1\ntables:\n  - file: gone.md\n    header: Skill\n    lists: skills\n  - file: README.md\n    header: Agent\n    lists: agents\n",
		"README.md":        "| Skill |\n|---|\n| x |\n",
	})
	got := tableProblems(t, files)
	wantSame(t, "places", places(got), []string{".mason-lint.yaml:3 table-not-found", ".mason-lint.yaml:6 table-not-found"})
	wantSame(t, "msgs", msgs(got), []string{
		`README.md has no table whose first header cell is "Agent", so it isn't checked`,
		`the tables entry names gone.md, which is no file in the repo, so its table isn't checked`,
	})
}

// ---- table of skills or agents ----

func itemFiles(header, lists, readme string) map[string]string {
	return shipping([]string{"alpha", "beta"}, map[string]string{
		"alpha/skills/one/SKILL.md":  "---\nname: one\n---\n",
		"alpha/skills/two/SKILL.md":  "---\nname: two\n---\n",
		"alpha/agents/helper.md":     "---\nname: helper\n---\n",
		"beta/skills/three/SKILL.md": "---\nname: three\n---\n",
		"README.md":                  readme,
		".mason-lint.yaml":           "version: 1\ntables:\n  - file: README.md\n    header: " + header + "\n    lists: " + lists + "\n",
	})
}

func TestSkillsTable(t *testing.T) {
	readme := "# Title\n\n| Skill | Ask |\n|---|---|\n| `alpha:one` | x |\n| `/beta:three <arg>` | x |\n| `alpha:ghost` | x |\n| `alpha:helper` | x |\n| plain text | x |\n| `zeta:x` | x |\n"
	got := tableProblems(t, itemFiles("Skill", "skills", readme))
	wantSame(t, "places", places(got), []string{
		"README.md:3 table-omits",
		"README.md:7 table-unshipped",
		"README.md:8 table-unshipped",
		"README.md:10 table-unshipped",
	})
	if got[0].Msg != `the table headed "Skill" has no row for the skill alpha:two` {
		t.Errorf("omits msg = %q", got[0].Msg)
	}
	if want := `the table headed "Skill" has a row for alpha:ghost, which is no skill a shipped plugin ships`; len(got[1].Msg) < len(want) || got[1].Msg[:len(want)] != want {
		t.Errorf("unshipped msg = %q, want prefix %q", got[1].Msg, want)
	}
}

func TestAgentsTable(t *testing.T) {
	readme := "| Agent |\n|---|\n| `alpha:one` |\n"
	got := tableProblems(t, itemFiles("Agent", "agents", readme))
	wantSame(t, "places", places(got), []string{"README.md:1 table-omits", "README.md:3 table-unshipped"})
	if got[0].Msg != `the table headed "Agent" has no row for the agent alpha:helper` {
		t.Errorf("omits msg = %q", got[0].Msg)
	}
}

func TestTableOmitsNothingWhenEveryItemHasARow(t *testing.T) {
	readme := "| Skill |\n|---|\n| `alpha:one` |\n| `alpha:two` |\n| `beta:three` |\n"
	if got := tableProblems(t, itemFiles("Skill", "skills", readme)); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}
