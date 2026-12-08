package main

import (
	"os"
	"path/filepath"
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

const heldPart = "---\nid: part_a1b2c3\ntitle: AC100\nmanufacturer: Acme\npart_number: AC100\nlifecycle: active\ndatasheets: [%s]\ncreated: 2026-11-22\n---\n"

func fileArtifact(id, path, sum string) string {
	return "---\nid: " + id + "\ntitle: Sheet " + id + "\nkind: file\npath: " + path + "\nsha256: \"" + sum + "\"\ncreated: 2026-11-22\n---\n"
}

func TestValidateWarnsAboutHeldFilesThroughTheRoot(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.pdf")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace(t, map[string]string{
		"part/part_a1b2c3.md":    strings.Replace(heldPart, "%s", "art_aaaaaa, art_bbbbbb", 1),
		"artifact/art_aaaaaa.md": fileArtifact("art_aaaaaa", "datasheets/a.pdf", strings.Repeat("0", 64)),
		"artifact/art_bbbbbb.md": fileArtifact("art_bbbbbb", "datasheets/out.pdf", testws.SumHex([]byte("secret"))),
	})
	if err := os.MkdirAll(filepath.Join(w.Root, "datasheets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Root, "datasheets", "a.pdf"), []byte("sheet"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(w.Root, "datasheets", "out.pdf")); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	code, out, errOut := mason("validate")
	for _, want := range []string{"has changed since its checksum was recorded", "part_a1b2c3", "can't read datasheets/out.pdf as a file inside the workspace"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if code != 0 || errOut != "" {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if t.Failed() {
		t.Logf("stdout:\n%s", out)
	}
}

// Only validate reads every held file; rehash reads the one it is asked about
// (see rehash_test.go).
func TestOnlyValidateReadsEveryHeldFile(t *testing.T) {
	newWorkspace(t, map[string]string{
		"initiative/ini_a1b2c3.md": "---\nid: ini_a1b2c3\ntitle: Gadgets\nslug: gadgets\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
		"artifact/art_aaaaaa.md":   fileArtifact("art_aaaaaa", "datasheets/gone.pdf", strings.Repeat("0", 64)),
	})
	for _, args := range [][]string{{"sync"}, {"find", "gadgets"}, {"where", "gadgets"}} {
		_, out, errOut := mason(args...)
		if all := out + errOut; strings.Contains(all, "datasheets/gone.pdf") || strings.Contains(all, "no file at") {
			t.Errorf("%v read held files:\n%s", args, all)
		}
	}
	if code, out, _ := mason("validate"); code != 0 || !strings.Contains(out, "no file at datasheets/gone.pdf") {
		t.Errorf("validate: exit %d\n%s", code, out)
	}
}

func TestValidateWarnsAboutAProductCheckoutItCantOpen(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"artifact/art_aaaaaa.md": fileArtifact("art_aaaaaa", "iot:a.txt", strings.Repeat("0", 64)),
	})
	if err := os.WriteFile(filepath.Join(w.Root, ".loremason", "config.yaml"), []byte("version: "+testws.Version+"\nproducts:\n  iot: ../nosuch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := mason("validate")
	if code != 0 || errOut != "" || !strings.Contains(out, "couldn't check iot:a.txt") || !strings.Contains(out, "not known to be unchanged") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}

func TestValidateFindsAProductCheckoutFromAWorktree(t *testing.T) {
	w, file := productFile(t, "board")
	testws.Git(t, w.Root, "init", "-q")
	testws.Git(t, w.Root, "add", ".")
	testws.Git(t, w.Root, "commit", "-q", "-m", "workspace")
	wt := filepath.Join(w.Root, ".worktrees", "wt")
	testws.Git(t, w.Root, "worktree", "add", "-q", "--detach", wt)
	t.Setenv("LOREMASON_WORKSPACE", wt)

	code, out, errOut := mason("validate")
	if code != 0 || errOut != "" || !strings.Contains(out, "0 warnings") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
	for _, bad := range []string{"couldn't check", "isn't a product", "no file at"} {
		if strings.Contains(out, bad) {
			t.Errorf("stdout has %q:\n%s", bad, out)
		}
	}
	if err := os.WriteFile(file, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := mason("validate"); code != 0 || !strings.Contains(out, "has changed") {
		t.Errorf("after change: exit %d\n%s", code, out)
	}
}

// ---- validate <record> ----

const (
	goodPlan = "---\nid: plan_a1a1a1\ntitle: One\nstatus: accepted\ncreated: 2026-11-22\n---\n\nBody.\n"
	badPlan  = "---\nid: plan_b2b2b2\ntitle: Two\nstatus: nonsense\ncreated: 2026-11-22\n---\n\nBody.\n"
)

func TestValidateRecordPassesWhileAnotherHasErrors(t *testing.T) {
	newWorkspace(t, map[string]string{"plan/plan_a1a1a1.md": goodPlan, "plan/plan_b2b2b2.md": badPlan})
	code, out, errOut := mason("validate", "plan_a1a1a1")
	if code != 0 || errOut != "" || out != "graph/plan/plan_a1a1a1.md and the held files it touches: 0 errors, 0 warnings\n" {
		t.Errorf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	if code, _, _ := mason("validate"); code != 1 {
		t.Errorf("the whole workspace should fail, exit %d", code)
	}
}

func TestValidateRecordWithErrorsFailsAndNamesThem(t *testing.T) {
	newWorkspace(t, map[string]string{"plan/plan_a1a1a1.md": goodPlan, "plan/plan_b2b2b2.md": badPlan})
	code, out, errOut := mason("validate", "plan_b2b2b2")
	if code != 1 || errOut != "" || !strings.Contains(out, "graph/plan/plan_b2b2b2.md:") || strings.Contains(out, "plan_a1a1a1") || !strings.Contains(out, "graph/plan/plan_b2b2b2.md and the held files it touches: 1 error, 0 warnings\n") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}

func TestValidateUnknownRecord(t *testing.T) {
	newWorkspace(t, map[string]string{"plan/plan_a1a1a1.md": goodPlan})
	code, out, errOut := mason("validate", "plan_a1a1a2")
	if code != 1 || out != "" || !strings.Contains(errOut, "no record is called `plan_a1a1a2`") {
		t.Errorf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

const danglingPart = "---\nid: part_d4d4d4\ntitle: A part\nmanufacturer: \"\"\npart_number: \"\"\nlifecycle: active\ndatasheets: [art_zzzzzz]\ncreated: 2026-11-22\n---\n\nBody.\n"

// A link to a record that doesn't exist is reported, not a crash.
func TestValidateRecordWithADanglingLink(t *testing.T) {
	newWorkspace(t, map[string]string{"part/part_d4d4d4.md": danglingPart})
	code, out, errOut := mason("validate", "part_d4d4d4")
	if code != 1 || errOut != "" || !strings.Contains(out, "points at `art_zzzzzz`, which doesn't exist") || !strings.HasSuffix(out, "graph/part/part_d4d4d4.md and the held files it touches: 1 error, 0 warnings\n") {
		t.Errorf("exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}
