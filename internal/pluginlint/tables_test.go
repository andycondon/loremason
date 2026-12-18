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

// ---- itemRows ----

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
	readme := "# Title\n\n| Skill | Ask |\n|---|---|\n| `alpha:one` | x |\n| `/beta:three <arg>` | x |\n| `alpha:ghost` | x |\n| `alpha:helper` | x |\n| plain text | x |\n| `zeta:x` | x |\n| `retired` | x |\n|  | x |\n"
	got := tableProblems(t, itemFiles("Skill", "skills", readme))
	wantSame(t, "places", places(got), []string{
		"README.md:3 table-omits",
		"README.md:7 table-unshipped",
		"README.md:8 table-unshipped",
		"README.md:9 table-unshipped",
		"README.md:10 table-unshipped",
		"README.md:11 table-unshipped",
	})
	if want := `the table headed "Skill" has a row, plain text, that names no <plugin>:<name>`; got[3].Msg != want {
		t.Errorf("nameless row msg = %q, want %q", got[3].Msg, want)
	}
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

// ---- pluginRows ----

func pluginFiles(readme string) map[string]string {
	return shipping([]string{"alpha", "beta", "gamma"}, map[string]string{
		"alpha/skills/one/SKILL.md":  "---\nname: one\n---\n",
		"alpha/skills/part/SKILL.md": "---\nname: part\n---\n",
		"alpha/agents/part.md":       "---\nname: part\n---\n",
		"alpha/agents/helper.md":     "---\nname: helper\n---\n",
		"beta/skills/three/SKILL.md": "---\nname: three\n---\n",
		"gamma/skills/four/SKILL.md": "---\nname: four\n---\n",
		"README.md":                  readme,
		".mason-lint.yaml":           "version: 1\ntables:\n  - file: README.md\n    header: Plugin\n    lists: plugins\n",
	})
}

func TestPluginsTable(t *testing.T) {
	readme := "| Plugin | Brings |\n|---|---|\n| `alpha` (the first) | the skills `one` and `part`; the agents `helper`; a hook |\n| `beta` | the skill `three`, `ghost` and `alpha:one` |\n| `zeta` | the skill `x` |\n| no span | `one` |\n|  | `one` |\n"
	got := tableProblems(t, pluginFiles(readme))
	wantSame(t, "places", places(got), []string{"README.md:1 table-omits", "README.md:4 table-unshipped", "README.md:5 table-unshipped", "README.md:6 table-unshipped"})
	wantSame(t, "msgs", msgs(got), []string{
		`the row for beta in the table headed "Plugin" names ghost, which beta ships as neither a skill nor an agent`,
		`the table headed "Plugin" has a row for the plugin zeta, which the repo doesn't ship; did you mean ` + "`beta`" + `?`,
		`the table headed "Plugin" has a row, no span, that names no plugin`,
		`the table headed "Plugin" has no row for the plugin gamma`,
	})
}

func TestPluginsTableRowLeavesOut(t *testing.T) {
	readme := "| Plugin | Brings |\n|---|---|\n| `alpha` | `one` |\n| `beta` | `three` |\n| `gamma` | `four` |\n"
	got := tableProblems(t, pluginFiles(readme))
	wantSame(t, "msgs", msgs(got), []string{
		`the row for alpha in the table headed "Plugin" doesn't name its agent helper`,
		`the row for alpha in the table headed "Plugin" doesn't name its agent part`,
		`the row for alpha in the table headed "Plugin" doesn't name its skill part`,
	})
	for _, p := range got {
		if p.Line != 3 || p.Code != CodeTableOmits {
			t.Errorf("got %v, want table-omits at line 3", p)
		}
	}
}

func TestPluginsTableIgnoresWording(t *testing.T) {
	rest := "| `beta` | `three` |\n| `gamma` | `four` |\n"
	for _, row := range []string{
		"| `alpha` | skills: `one`, `part` / agents: `helper` |\n",
		"| `alpha` | `helper`, `one`, `part` | |\n",
	} {
		readme := "| Plugin | Brings | More |\n|---|---|---|\n" + row + rest
		if got := tableProblems(t, pluginFiles(readme)); len(got) != 0 {
			t.Errorf("%q: got %v, want none", row, got)
		}
	}
}

func TestPluginsTableCellsBeyondTheFirst(t *testing.T) {
	readme := "| Plugin | Skills | Agents |\n|---|---|---|\n| `alpha` | `one`, `part` | `helper` |\n| `beta` | `three` | |\n| `gamma` | `four` | |\n"
	if got := tableProblems(t, pluginFiles(readme)); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

// A table of plugins doesn't check kinds: a skill listed as an agent, an agent
// as a skill, and a code span that is neither all read as names.
func TestPluginsTableDoesNotCheckKinds(t *testing.T) {
	rest := "| `beta` | `three` |\n| `gamma` | `four` |\n"
	swapped := "| Plugin | Brings |\n|---|---|\n| `alpha` | the agents `one`, `part`; the skills `helper` |\n" + rest
	if got := tableProblems(t, pluginFiles(swapped)); len(got) != 0 {
		t.Errorf("kind-swapped row: got %v, want none", got)
	}
	other := "| Plugin | Brings |\n|---|---|\n| `alpha` | `one`, `part`, `helper`; needs `mason` |\n" + rest
	got := tableProblems(t, pluginFiles(other))
	wantSame(t, "msgs", msgs(got), []string{
		`the row for alpha in the table headed "Plugin" names mason, which alpha ships as neither a skill nor an agent`,
	})
}

// ---- tablesNotFound ----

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

// ---- tableUnshipped ----

// A stale row in a scanned file is reported once, as unknown-reference; a row
// that resolves, but to an item of the other kind, is still table-unshipped.
func TestScannedUnknownReferenceIsNotReportedTwice(t *testing.T) {
	files := itemFiles("Skill", "skills", "| Skill |\n|---|\n| `alpha:one` |\n| `alpha:two` |\n| `beta:three` |\n| `alpha:ghost` |\n| `alpha:helper` |\n")
	files[".mason-lint.yaml"] += "scan: [README.md]\n"
	wantSame(t, "places", lintPlaces(t, files), []string{"README.md:6 unknown-reference", "README.md:7 table-unshipped"})
}

// A shipped plugin is a plugin even when not_plugins lists it, so a stale row
// naming it in a scanned file is reported once, as unknown-reference.
func TestScannedShippedNotPluginsRowIsReportedOnce(t *testing.T) {
	files := itemFiles("Skill", "skills", "| Skill |\n|---|\n| `alpha:one` |\n| `alpha:two` |\n| `beta:three` |\n| `alpha:gone` |\n")
	files[".mason-lint.yaml"] += "scan: [README.md]\nnot_plugins: [alpha]\n"
	wantSame(t, "places", lintPlaces(t, files), []string{"README.md:6 unknown-reference"})
}

func TestShippedBodyUnknownReferenceIsNotReportedTwice(t *testing.T) {
	files := itemFiles("Skill", "skills", "")
	delete(files, "README.md")
	files["alpha/skills/one/SKILL.md"] = "---\nname: one\n---\n\n| Skill |\n|---|\n| `alpha:one` |\n| `alpha:two` |\n| `beta:three` |\n| `alpha:gone` |\n"
	files[".mason-lint.yaml"] = "version: 1\ntables:\n  - file: alpha/skills/one/SKILL.md\n    header: Skill\n    lists: skills\n"
	wantSame(t, "places", lintPlaces(t, files), []string{"alpha/skills/one/SKILL.md:10 unknown-reference"})
}

func TestScannedNotPluginsRowIsStillTableUnshipped(t *testing.T) {
	files := itemFiles("Skill", "skills", "| Skill |\n|---|\n| `alpha:one` |\n| `alpha:two` |\n| `beta:three` |\n| `zeta:x` |\n")
	files[".mason-lint.yaml"] += "scan: [README.md]\nnot_plugins: [zeta]\n"
	wantSame(t, "places", lintPlaces(t, files), []string{"README.md:6 table-unshipped"})
}

func lintPlaces(t *testing.T, files map[string]string) []string {
	t.Helper()
	repo := load(t, files)
	prof, err := LoadProfile(tree(files), repo)
	if err != nil {
		t.Fatalf("LoadProfile: %v", err)
	}
	tables, err := ReadTables(tree(files), prof)
	if err != nil {
		t.Fatal(err)
	}
	scanned, _, err := ReadScan(tree(files), repo, prof)
	if err != nil {
		t.Fatal(err)
	}
	return places(Lint(Input{Repo: repo, Profile: prof, Tables: tables, Scanned: scanned}))
}
