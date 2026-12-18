package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintCleanRepo(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".claude-plugin/marketplace.json":  `{"plugins": [{"name": "alpha", "source": "./alpha"}]}`,
		"alpha/.claude-plugin/plugin.json": `{"name": "alpha"}`,
		"alpha/skills/one/SKILL.md":        "---\nname: one\n---\n",
		".mason-lint.yaml":                 "version: 1\ngroups:\n  only: [alpha]\n",
	})
	code, out, errOut := mason("lint", dir)
	if code != 0 || out != "1 plugin: 0 problems\n" || errOut != "" {
		t.Errorf("got code %d, out %q, err %q", code, out, errOut)
	}
}

func TestLintReportsProblems(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".claude-plugin/marketplace.json":  `{"plugins": []}`,
		"stray/.claude-plugin/plugin.json": `{"name": "stray"}`,
	})
	code, out, errOut := mason("lint", dir)
	if code != 1 || errOut != "mason: found no .mason-lint.yaml; running only the general checks\n" {
		t.Errorf("got code %d, err %q", code, errOut)
	}
	if !strings.HasPrefix(out, "stray/.claude-plugin/plugin.json:1: unlisted-plugin: ") ||
		!strings.HasSuffix(out, "0 plugins: 1 problem\n") {
		t.Errorf("got out %q", out)
	}
}

func TestLintRefusesAProfile(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".claude-plugin/marketplace.json":  `{"plugins": []}`,
		"stray/.claude-plugin/plugin.json": `{"name": "stray"}`,
		".mason-lint.yaml":                 "version: 1\ngroups:\n  first: [ghost]\n",
	})
	code, out, errOut := mason("lint", dir)
	if code != 1 || out != "" {
		t.Errorf("got code %d, out %q", code, out)
	}
	if !strings.HasPrefix(errOut, ".mason-lint.yaml:3: ") || !strings.HasSuffix(errOut, "refused .mason-lint.yaml, so no check ran\n") {
		t.Errorf("got err %q", errOut)
	}
}

func TestLintCantReadTheProfile(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"r1/.claude-plugin/marketplace.json": `{"plugins": []}`,
		"r1/.mason-lint.yaml/version.yaml":   "version: 1\n",
	})
	t.Chdir(dir)
	code, out, errOut := mason("lint", "r1")
	if code != 1 || out != "" || errOut != "mason: r1: .mason-lint.yaml is a folder, not a file\n" {
		t.Errorf("got code %d, out %q, err %q", code, out, errOut)
	}
}

func TestLintBadUsage(t *testing.T) {
	if code, _, _ := mason("lint", "a", "b"); code != 2 {
		t.Errorf("two folders: got code %d, want 2", code)
	}
	if code, _, _ := mason("lint", ""); code != 2 {
		t.Errorf("empty folder: got code %d, want 2", code)
	}
}

func TestLintNamesTheFolderInErrors(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"afile":                               "x",
		"bad/.claude-plugin/marketplace.json": "{",
	})
	t.Chdir(dir)
	for args, want := range map[string]string{
		"afile":   "mason: afile isn't a folder; name a folder that holds a plugin marketplace\n",
		"missing": "mason: missing doesn't exist; name a folder that holds a plugin marketplace\n",
	} {
		if code, out, errOut := mason("lint", args); code != 1 || out != "" || errOut != want {
			t.Errorf("lint %s: got code %d, out %q, err %q, want err %q", args, code, out, errOut, want)
		}
	}
	if code, _, errOut := mason("lint", "bad"); code != 1 || !strings.HasPrefix(errOut, "mason: bad: .claude-plugin/marketplace.json: ") {
		t.Errorf("lint bad: got code %d, err %q", code, errOut)
	}
}

// TestLintGolden pins what mason lint prints for each marketplace check, a
// folder with no marketplace, a refused profile, the note when there is no
// profile, and its help; run with -update to rewrite
// testdata/lint.
func TestLintGolden(t *testing.T) {
	golden, err := filepath.Abs(filepath.Join("testdata", "lint", "problems.txt"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".claude-plugin/marketplace.json":            "{\n  \"plugins\": [\n    {\"name\": \"alpha\", \"source\": \"./alpha\"},\n    {\"name\": \"beta\", \"source\": \"./beta\"},\n    {\"name\": \"gamma\", \"source\": \"./gamma\"},\n    {\"name\": \"delta\", \"source\": {\"source\": \"github\", \"repo\": \"owner/delta\"}}\n  ]\n}\n",
		"alpha/.claude-plugin/plugin.json":           `{"name": "alpha"}`,
		"alpha/skills/one/SKILL.md":                  "---\nname: one\n---\n",
		"beta/.claude-plugin/plugin.json":            `{"name": "other"}`,
		"gamma/README.md":                            "Not a plugin.\n",
		"stray/.claude-plugin/plugin.json":           `{"name": "stray"}`,
		"empty/README.md":                            "No marketplace here.\n",
		"badprofile/.claude-plugin/marketplace.json": `{"plugins": []}`,
		"badprofile/.mason-lint.yaml":                "version: 1\ngroups:\n  first: [ghost]\nrules:\n  - source: nowhere\n    target: first\n    may_not_name: [agents]\n",
	})
	t.Chdir(dir)
	var sb strings.Builder
	for _, args := range [][]string{{"lint"}, {"lint", "empty"}, {"lint", "badprofile"}, {"lint", "--help"}} {
		goldenRun(t, &sb, args...)
	}
	got := sb.String()
	if *update {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// writeTree writes files under root, each path relative to it, making folders as needed.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLintNotesUnreadableFrontmatter(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".claude-plugin/marketplace.json":  `{"plugins": [{"name": "alpha", "source": "./alpha"}]}`,
		"alpha/.claude-plugin/plugin.json": `{"name": "alpha"}`,
		"alpha/skills/one/SKILL.md":        "---\nname: one\ndescription: a: b\n---\n",
	})
	code, out, errOut := mason("lint", dir)
	wantErr := "mason: found no .mason-lint.yaml; running only the general checks\n" +
		"mason: alpha/skills/one/SKILL.md:3: can't read its frontmatter as YAML (the header isn't valid YAML: mapping values are not allowed in this context), so its description goes unread and, for a skill, only its agent: line is read\n"
	if code != 0 || out != "1 plugin: 0 problems\n" || errOut != wantErr {
		t.Errorf("got code %d, out %q, err %q", code, out, errOut)
	}
}

func TestLintReadsScanFiles(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".claude-plugin/marketplace.json":  `{"plugins": [{"name": "alpha", "source": "./alpha"}]}`,
		"alpha/.claude-plugin/plugin.json": `{"name": "alpha"}`,
		"alpha/skills/one/SKILL.md":        "---\nname: one\n---\n",
		".mason-lint.yaml":                 "version: 1\nscan: [README.md]\n",
		"README.md":                        "Use `alpha:ghost`.\n",
	})
	code, out, errOut := mason("lint", dir)
	want := "README.md:1: unknown-reference: `alpha:ghost` names neither a skill nor an agent the alpha plugin ships\n1 plugin: 1 problem\n"
	if code != 1 || errOut != "" || out != want {
		t.Errorf("got code %d, out %q, err %q", code, out, errOut)
	}
}

func TestLintRefusesABadScanEntry(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"r/.claude-plugin/marketplace.json": `{"plugins": []}`,
		"r/.mason-lint.yaml":                "version: 1\nscan: ['../x.md']\n",
	})
	t.Chdir(dir)
	code, out, errOut := mason("lint", "r")
	want := ".mason-lint.yaml:2: the scan entry \"../x.md\" is outside the repo\nmason: r: refused .mason-lint.yaml, so no check ran\n"
	if code != 1 || out != "" || errOut != want {
		t.Errorf("got code %d, out %q, err %q", code, out, errOut)
	}
}

func lintTree(t *testing.T, extra map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		".claude-plugin/marketplace.json":  `{"plugins": [{"name": "alpha", "source": "./alpha"}]}`,
		"alpha/.claude-plugin/plugin.json": `{"name": "alpha"}`,
	}
	for k, v := range extra {
		files[k] = v
	}
	writeTree(t, dir, files)
	return dir
}

func TestLintNotesAScanEntryThatMatchesNothing(t *testing.T) {
	dir := lintTree(t, map[string]string{
		"README.md":        "`alpha:ghost`\n",
		".mason-lint.yaml": "version: 1\nscan: [Readme.md]\n",
	})
	code, out, errOut := mason("lint", dir)
	if code != 0 || out != "1 plugin: 0 problems\n" ||
		errOut != "mason: .mason-lint.yaml:2: the scan entry \"Readme.md\" matches no file, so nothing is checked for it\n" {
		t.Errorf("got code %d, out %q, err %q", code, out, errOut)
	}
}

func TestLintChecksAnAgentFieldInUnreadableFrontmatter(t *testing.T) {
	dir := lintTree(t, map[string]string{
		"alpha/skills/two/SKILL.md": "---\nname: two\ndescription: Use when: you need it\nagent: alpha:nohelper\n---\n",
	})
	code, out, _ := mason("lint", dir)
	if code != 1 || !strings.HasPrefix(out, "alpha/skills/two/SKILL.md:4: unknown-agent: ") {
		t.Errorf("unknown agent: got code %d, out %q", code, out)
	}
	dir = lintTree(t, map[string]string{
		"alpha/skills/two/SKILL.md": "---\nname: two\ndescription: Use when: you need it\nagent: [alpha\n---\n",
	})
	code, out, _ = mason("lint", dir)
	if code != 1 || !strings.HasPrefix(out, "alpha/skills/two/SKILL.md:4: unread-agent-field: ") {
		t.Errorf("unreadable line: got code %d, out %q", code, out)
	}
}

func TestLintChecksMappedTables(t *testing.T) {
	dir := lintTree(t, map[string]string{
		"alpha/skills/one/SKILL.md": "---\nname: one\n---\n",
		".mason-lint.yaml":          "version: 1\ntables:\n  - file: README.md\n    header: Skill\n    lists: skills\n",
		"README.md":                 "| Skill |\n|---|\n| `alpha:two` |\n",
	})
	code, out, errOut := mason("lint", dir)
	if code != 1 || errOut != "" ||
		!strings.Contains(out, "README.md:1: table-omits: ") ||
		!strings.Contains(out, "README.md:3: table-unshipped: ") ||
		!strings.HasSuffix(out, "1 plugin: 2 problems\n") {
		t.Errorf("got code %d, out %q, err %q", code, out, errOut)
	}
}
