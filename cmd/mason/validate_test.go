package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache/cachetest"
	"github.com/andycondon/loremason/packs/foreman/tracker"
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

// ---- the warning about a record that mentions only superseded decisions ----

// keyLine returns the 1-based number of the first line of rel (relative to
// graph/) that starts with key and a colon. Sync can rewrite a header, so tests
// read it after syncing.
func keyLine(t *testing.T, w *testws.Workspace, rel, key string) int {
	t.Helper()
	for i, l := range strings.Split(w.Read(rel), "\n") {
		if strings.HasPrefix(l, key+":") {
			return i + 1
		}
	}
	t.Fatalf("%s has no `%s` line", rel, key)
	return 0
}

// mentionsWarning is the line validate prints for rel, naming the decisions.
func mentionsWarning(t *testing.T, w *testws.Workspace, rel, ids string) string {
	t.Helper()
	return fmt.Sprintf("graph/%s:%d: warning: every decision that `mentions` leads to is superseded: %s; point it at what is in force now\n",
		rel, keyLine(t, w, rel, "mentions"), ids)
}

const (
	mentionsReq  = "requirement/req_r1r1r1.md"
	mentionsTask = "task/task_t1t1t1.md"
)

func mentionsRecords(mentions string) map[string]string {
	return map[string]string{
		"decision/dec_a1a1a1.md": rec("dec_a1a1a1", "D", "status: superseded"),
		"decision/dec_b2b2b2.md": rec("dec_b2b2b2", "D", "status: superseded"),
		mentionsReq:              rec("req_r1r1r1", "R", "statement: Reads files", "status: accepted", "mentions: "+mentions),
	}
}

func TestValidateWarnsAboutMentionsOfOnlySupersededDecisions(t *testing.T) {
	rows := map[string]string{
		mentionsReq:  rec("req_r1r1r1", "R", "statement: Reads files", "status: accepted", "mentions: [dec_a1a1a1, dec_b2b2b2]"),
		mentionsTask: rec("task_t1t1t1", "T", "status: accepted", "progress: todo", "mentions: [dec_a1a1a1, dec_b2b2b2]"),
	}
	for rel, record := range rows {
		t.Run(rel, func(t *testing.T) {
			w := newWorkspace(t, map[string]string{
				"decision/dec_a1a1a1.md": rec("dec_a1a1a1", "D", "status: superseded"),
				"decision/dec_b2b2b2.md": rec("dec_b2b2b2", "D", "status: superseded"),
				rel:                      record,
			})
			mustMason(t, "sync")
			code, out, errOut := mason("validate")
			want := mentionsWarning(t, w, rel, "dec_a1a1a1, dec_b2b2b2")
			if code != 0 || errOut != "" || !strings.Contains(out, want) || !strings.HasSuffix(out, "0 errors, 1 warning\n") {
				t.Errorf("exit %d, stderr %q, want %q in stdout:\n%s", code, errOut, want, out)
			}
		})
	}
}

func TestValidateRecordShowsTheMentionsWarning(t *testing.T) {
	w := newWorkspace(t, mentionsRecords("[dec_a1a1a1, dec_b2b2b2]"))
	mustMason(t, "sync")
	code, out, errOut := mason("validate", "req_r1r1r1")
	want := mentionsWarning(t, w, mentionsReq, "dec_a1a1a1, dec_b2b2b2")
	if code != 0 || errOut != "" || !strings.Contains(out, want) || !strings.HasSuffix(out, "graph/requirement/req_r1r1r1.md and the held files it touches: 0 errors, 1 warning\n") {
		t.Errorf("exit %d, stderr %q, want %q in stdout:\n%s", code, errOut, want, out)
	}
}

func TestValidateMentionsWarningClearsOnceFixed(t *testing.T) {
	records := mentionsRecords("[dec_a1a1a1]")
	records["decision/dec_b2b2b2.md"] = rec("dec_b2b2b2", "D", "status: accepted", "supersedes: [dec_a1a1a1]")
	w := newWorkspace(t, records)
	mustMason(t, "sync")
	code, out, errOut := mason("validate")
	if want := mentionsWarning(t, w, mentionsReq, "dec_a1a1a1"); code != 0 || errOut != "" || !strings.Contains(out, want) {
		t.Fatalf("before the fix: exit %d, stderr %q, want %q in stdout:\n%s", code, errOut, want, out)
	}
	w.Edit(mentionsReq, "mentions: [dec_a1a1a1]", "mentions: [dec_b2b2b2]")
	mustMason(t, "sync")
	code, out, errOut = mason("validate")
	if code != 0 || errOut != "" || strings.Contains(out, "leads to is superseded") || !strings.HasSuffix(out, "0 errors, 0 warnings\n") {
		t.Errorf("after the fix: exit %d, stderr %q, stdout:\n%s", code, errOut, out)
	}
}

const implementsWarning = "warning: no `implements` link, though ini_a1b2c3 has a prd in force: prd_b2b2b2; add one"

// prdFiles is an initiative with an accepted PRD, and the task given.
func prdFiles(task map[string]string) map[string]string {
	files := map[string]string{
		"initiative/" + ini + ".md": rec(ini, "Search", "slug: search", "status: active", "purpose: Find things."),
		"prd/prd_b2b2b2.md":         rec("prd_b2b2b2", "Find things fast", "status: accepted", "part_of: "+ini),
	}
	for k, v := range task {
		files[k] = v
	}
	return files
}

func prdLocalTask() map[string]string {
	return map[string]string{
		"task/task_t1t1t1.md": rec("task_t1t1t1", "Build the index", "status: accepted", "part_of: "+ini, "implements: []"),
	}
}

func TestValidateWarnsAboutATaskUnderAPRDThatImplementsNothing(t *testing.T) {
	newWorkspace(t, prdFiles(prdLocalTask()))
	mustMason(t, "sync")
	code, out, errOut := mason("validate")
	want := "graph/task/task_t1t1t1.md:6: " + implementsWarning + "\n3 records: 0 errors, 1 warning\n"
	if code != 0 || errOut != "" || out != want {
		t.Errorf("exit %d, stderr %q, want stdout %q, got:\n%s", code, errOut, want, out)
	}
}

func TestValidateRecordShowsTheImplementsWarning(t *testing.T) {
	newWorkspace(t, prdFiles(prdLocalTask()))
	code, out, errOut := mason("validate", "task_t1t1t1")
	want := "graph/task/task_t1t1t1.md:6: " + implementsWarning + "\ngraph/task/task_t1t1t1.md and the held files it touches: 0 errors, 1 warning\n"
	if code != 0 || errOut != "" || out != want {
		t.Errorf("exit %d, stderr %q, want stdout %q, got:\n%s", code, errOut, want, out)
	}
}

func TestValidateReadsAPromotedTasksStateFromTheCacheOnly(t *testing.T) {
	closed := func(opts ...cachetest.Option) func(*testing.T, *testws.Workspace) {
		return func(t *testing.T, w *testws.Workspace) {
			cachetest.Issue(t, w, issueURL, "Issue title", "Body.", append(opts, cachetest.State(tracker.Closed))...)
		}
	}
	cases := []struct {
		name  string
		cache func(t *testing.T, w *testws.Workspace)
		warns bool
	}{
		{"cached open", func(t *testing.T, w *testws.Workspace) { cachetest.Issue(t, w, issueURL, "Issue title", "Body.") }, true},
		{"never fetched", func(*testing.T, *testws.Workspace) {}, true},
		{"cached not found", closed(cachetest.NotFound()), true},
		{"cached closed", closed(), false},
		{"moved, closed at the new address", closed(cachetest.CurrentURL("https://github.com/o/r/issues/9")), false},
		{"closed, checked a year ago", closed(cachetest.CheckedAt(time.Now().AddDate(-1, 0, 0))), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := prdFiles(map[string]string{
				"artifact/art_a1a1a1.md": rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL),
				"task/task_p1p1p1.md":    "---\nid: task_p1p1p1\ntitle: Promoted one\nstatus: accepted\npart_of: " + ini + "\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nSee the issue.\n",
			})
			w := newWorkspace(t, files)
			c.cache(t, w)
			mustMason(t, "sync")
			code, out, errOut := mason("validate")
			want := "4 records: 0 errors, 0 warnings\n"
			if c.warns {
				want = "graph/task/task_p1p1p1.md:1: " + implementsWarning + "\n4 records: 0 errors, 1 warning\n"
			}
			if code != 0 || errOut != "" || out != want {
				t.Errorf("exit %d, stderr %q, want stdout %q, got:\n%s", code, errOut, want, out)
			}
		})
	}
}
