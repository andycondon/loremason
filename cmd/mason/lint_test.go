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
	if code != 1 || errOut != "" {
		t.Errorf("got code %d, err %q", code, errOut)
	}
	if !strings.HasPrefix(out, "stray/.claude-plugin/plugin.json:1: unlisted-plugin: ") ||
		!strings.HasSuffix(out, "0 plugins: 1 problem\n") {
		t.Errorf("got out %q", out)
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
// folder with no marketplace, and its help; run with -update to rewrite
// testdata/lint.
func TestLintGolden(t *testing.T) {
	golden, err := filepath.Abs(filepath.Join("testdata", "lint", "problems.txt"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".claude-plugin/marketplace.json":  "{\n  \"plugins\": [\n    {\"name\": \"alpha\", \"source\": \"./alpha\"},\n    {\"name\": \"beta\", \"source\": \"./beta\"},\n    {\"name\": \"gamma\", \"source\": \"./gamma\"},\n    {\"name\": \"delta\", \"source\": {\"source\": \"github\", \"repo\": \"owner/delta\"}}\n  ]\n}\n",
		"alpha/.claude-plugin/plugin.json": `{"name": "alpha"}`,
		"alpha/skills/one/SKILL.md":        "---\nname: one\n---\n",
		"beta/.claude-plugin/plugin.json":  `{"name": "other"}`,
		"gamma/README.md":                  "Not a plugin.\n",
		"stray/.claude-plugin/plugin.json": `{"name": "stray"}`,
		"empty/README.md":                  "No marketplace here.\n",
	})
	t.Chdir(dir)
	var sb strings.Builder
	for _, args := range [][]string{{"lint"}, {"lint", "empty"}, {"lint", "--help"}} {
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
