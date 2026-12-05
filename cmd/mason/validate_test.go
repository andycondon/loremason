package main

import (
	"os"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

func TestValidatePrintsProblemsAndASummary(t *testing.T) {
	useVersion(t, "test")
	const fixture = "../../testdata/check/wrong-target-type"
	// validate opens the index, which writes to the workspace, so it runs on
	// a copy.
	copy := t.TempDir()
	if err := os.CopyFS(copy, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOREMASON_WORKSPACE", copy)
	want, err := os.ReadFile(fixture + "/want.txt")
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := mason("validate")
	if code != 1 || errOut != "" || out != string(want)+"4 records: 4 errors, 0 warnings\n" {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}

func TestValidateCleanWorkspace(t *testing.T) {
	newWorkspace(t, nil)
	if code, out, errOut := mason("validate"); code != 0 || errOut != "" || out != "0 records: 0 errors, 0 warnings\n" {
		t.Errorf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

func TestVersionMismatchWarns(t *testing.T) {
	newWorkspace(t, nil)
	useVersion(t, "other")
	if code, _, errOut := mason("validate"); code != 0 || errOut != "mason: warning: this is mason other, but the workspace uses test\n" {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestNoWorkspace(t *testing.T) {
	t.Setenv("LOREMASON_WORKSPACE", "")
	t.Chdir(t.TempDir())
	if code, _, errOut := mason("validate"); code != 1 || !strings.Contains(errOut, "no workspace here") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestValidateSkipsAllowedFiles(t *testing.T) {
	w := newWorkspace(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	cfg := w.Path("../.loremason/config.yaml")
	if err := os.WriteFile(cfg, []byte("version: "+testws.Version+"\nallow:\n  - \"*.comments.json\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.Write("belief/bel_7k3m9q.md.comments.json", "{}")
	if code, out, errOut := mason("validate"); code != 0 || errOut != "" || out != "1 record: 0 errors, 0 warnings\n" {
		t.Errorf("allowed file: exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	w.Write("belief/notes.txt", "x")
	if code, out, _ := mason("validate"); code != 1 || !strings.Contains(out, "graph/belief/notes.txt:1: error: only record files (<id>.md) belong here") {
		t.Errorf("stray file: exit %d\n%s", code, out)
	}
	if err := os.WriteFile(cfg, []byte("version: "+testws.Version+"\nallow: [\"*.md\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := mason("validate"); code != 1 || !strings.Contains(errOut, "config.yaml") || !strings.Contains(errOut, `"*.md"`) {
		t.Errorf("bad pattern: exit %d, stderr %q", code, errOut)
	}
}

func TestQueryDoesNotWarnAboutAllowedFiles(t *testing.T) {
	w := newWorkspace(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	cfg := w.Path("../.loremason/config.yaml")
	if err := os.WriteFile(cfg, []byte("version: "+testws.Version+"\nallow:\n  - \"*.comments.json\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.Write("belief/bel_7k3m9q.md.comments.json", "{}")
	if code, out, errOut := mason("show", "bel_7k3m9q"); code != 0 || errOut != "" || !strings.Contains(out, "bel_7k3m9q") {
		t.Errorf("show: exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	if code, _, errOut := mason("find", "belief"); code != 0 || errOut != "" {
		t.Errorf("find: exit %d, stderr %q", code, errOut)
	}
	w.Write("belief/notes.txt", "x")
	if _, _, errOut := mason("show", "bel_7k3m9q"); !strings.Contains(errOut, "the graph has 1 error") {
		t.Errorf("a stray file should warn, stderr %q", errOut)
	}
}

func TestAllowSettingMustBeAList(t *testing.T) {
	w := newWorkspace(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	cfg := w.Path("../.loremason/config.yaml")
	if err := os.WriteFile(cfg, []byte("version: "+testws.Version+"\nallow: \"*.json\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := mason("validate"); code != 1 || !strings.Contains(errOut, "`allow` should be a list of file name patterns") || strings.Contains(errOut, "graph.Allowed") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}
