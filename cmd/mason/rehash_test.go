package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/observe/observetest"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/tracker"
	"github.com/andycondon/loremason/packs/foreman/tracker/trackertest"
)

// productFile is a workspace whose file artifact art_aaaaaa holds iot:a.txt,
// recorded as having contents "board"; the file on disk now says now.
func productFile(t *testing.T, now string) (*testws.Workspace, string) {
	t.Helper()
	w := newWorkspace(t, map[string]string{
		"artifact/art_aaaaaa.md": fileArtifact("art_aaaaaa", "iot:a.txt", testws.SumHex([]byte("board"))),
	})
	if err := os.WriteFile(filepath.Join(w.Root, ".loremason", "config.yaml"), []byte("version: "+testws.Version+"\nproducts:\n  iot: ../iot\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	product := filepath.Join(w.Root, "..", "iot")
	if err := os.MkdirAll(product, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(product, "a.txt")
	if err := os.WriteFile(file, []byte(now), 0o644); err != nil {
		t.Fatal(err)
	}
	return w, file
}

func TestRehashWithoutAReasonShowsTheChecksumsAndWritesNothing(t *testing.T) {
	w, _ := productFile(t, "board v2")
	before := snapshot(t, w)
	code, out, errOut := mason("rehash", "art_aaaaaa")
	want := "graph/artifact/art_aaaaaa.md: set sha256 to " + testws.SumHex([]byte("board v2")) + " (recorded: " + testws.SumHex([]byte("board")) + ")\n"
	if code != 0 || out != want || errOut != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want stdout %q", code, out, errOut, want)
	}
	sameFiles(t, w, before)
}

func TestRehashRecordsTheCurrentChecksumWithEvidence(t *testing.T) {
	w, _ := productFile(t, "board v2")
	if code, out, _ := mason("validate"); code != 0 || !strings.Contains(out, "has changed since its checksum was recorded") {
		t.Fatalf("validate before: exit %d\n%s", code, out)
	}
	code, out, errOut := mason("rehash", "art_aaaaaa", "-m", "re-read")
	if code != 0 || !strings.Contains(out, "set sha256 to "+testws.SumHex([]byte("board v2"))) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	mustMason(t, "sync") // records the evidence's fingerprint
	if code, out, _ := mason("validate"); code != 0 || !strings.Contains(out, "0 warnings") {
		t.Errorf("validate after: exit %d\n%s", code, out)
	}
	evPath := strings.Split(out, "\n")[0]
	data, err := os.ReadFile(evPath)
	if err != nil {
		t.Fatal(err)
	}
	if ev := string(data); !strings.Contains(ev, "re-read") || !strings.Contains(ev, "- art_aaaaaa") || !strings.Contains(ev, "Rehash of art_aaaaaa: iot:a.txt") {
		t.Errorf("evidence:\n%s", ev)
	}
	if got := w.Read("artifact/art_aaaaaa.md"); !strings.Contains(got, testws.SumHex([]byte("board v2"))) {
		t.Errorf("artifact:\n%s", got)
	}
	// Run again: nothing to record.
	code, out, _ = mason("rehash", "art_aaaaaa", "-m", "again")
	if code != 0 || out != "iot:a.txt already matches its recorded checksum\n" {
		t.Errorf("again: exit %d, stdout %q", code, out)
	}
}

func TestRehashOfAWorkspaceFile(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"artifact/art_aaaaaa.md": fileArtifact("art_aaaaaa", "datasheets/a.pdf", testws.SumHex([]byte("sheet"))),
	})
	if err := os.MkdirAll(filepath.Join(w.Root, "datasheets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Root, "datasheets", "a.pdf"), []byte("sheet rev B"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustMason(t, "rehash", "art_aaaaaa", "-m", "rev B")
	mustMason(t, "sync")
	if code, out, _ := mason("validate"); code != 0 || !strings.Contains(out, "0 warnings") {
		t.Errorf("validate: exit %d\n%s", code, out)
	}
}

func TestRehashWithABlankReasonIsAUsageError(t *testing.T) {
	w, _ := productFile(t, "board v2")
	before := snapshot(t, w)
	for _, m := range []string{"", "  \t"} {
		code, out, errOut := mason("rehash", "art_aaaaaa", "-m", m)
		if code != 2 || out != "" || !strings.Contains(errOut, "-m needs a reason") {
			t.Errorf("-m %q: exit %d, stdout %q, stderr %q", m, code, out, errOut)
		}
	}
	sameFiles(t, w, before)
}

func TestRehashOfAnUnknownProductRefusesAndWritesNothing(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"artifact/art_aaaaaa.md": fileArtifact("art_aaaaaa", "nosuch:a.txt", strings.Repeat("0", 64)),
	})
	mustMason(t, "sync") // makes the lock file, which -m takes
	before := snapshot(t, w)
	code, out, errOut := mason("rehash", "art_aaaaaa", "-m", "why")
	if code != 1 || out != "" || !strings.Contains(errOut, "isn't a product this workspace knows") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	sameFiles(t, w, before)
	if out := mustMason(t, "stale"); out != "" {
		t.Errorf("stale:\n%s", out)
	}
}

func TestRehashOfAMatchingFileSaysSo(t *testing.T) {
	w, _ := productFile(t, "board")
	mustMason(t, "sync") // makes the lock file, which -m takes
	before := snapshot(t, w)
	code, out, errOut := mason("rehash", "art_aaaaaa", "-m", "why")
	if code != 0 || out != "iot:a.txt already matches its recorded checksum\n" || errOut != "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	sameFiles(t, w, before)
}

func TestRehashHelpIsWired(t *testing.T) {
	code, out, _ := mason("rehash", "--help")
	if code != 0 || !strings.Contains(out, "mason rehash <artifact>") || !strings.Contains(out, "-m") {
		t.Errorf("exit %d\n%s", code, out)
	}
	for _, words := range []string{
		"show how the source an artifact names changed since it was acknowledged, or with -m acknowledge the change, with the reason as evidence: a held file or an issue",
		"why the change to the source (a held file or an issue) is acknowledged; writes the evidence and records the new checksum or fingerprint on the artifact. A blank reason is an error",
	} {
		if !strings.Contains(out, words) {
			t.Errorf("help lacks %q\n%s", words, out)
		}
	}
}

func TestRehashWritesNothingWhenTheArtifactCannotBeWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only folder")
	}
	w, _ := productFile(t, "board v2")
	mustMason(t, "sync") // makes the lock file, which -m takes
	dir := filepath.Join(w.Root, "graph", "artifact")
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	before := snapshot(t, w)
	code, out, errOut := mason("rehash", "art_aaaaaa", "-m", "why")
	if code != 1 || out != "" || errOut == "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	sameFiles(t, w, before)
}

func TestRehashOfABrokenArtifactRefusesAndWritesNothing(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"artifact/art_aaaaaa.md": fileArtifact("art_aaaaaa", "datasheets/a.pdf", ""),
	})
	if err := os.MkdirAll(filepath.Join(w.Root, "datasheets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Root, "datasheets", "a.pdf"), []byte("sheet"), 0o644); err != nil {
		t.Fatal(err)
	}
	mason("sync") // fails on the broken artifact, but makes the lock file, which -m takes
	before := snapshot(t, w)
	code, out, errOut := mason("rehash", "art_aaaaaa", "-m", "why")
	if code != 1 || out != "" || !strings.Contains(errOut, "has errors; fix them first") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	sameFiles(t, w, before)
}

func TestRehashWaitsForTheWorkspaceLock(t *testing.T) {
	w, _ := productFile(t, "board v2")
	ws, err := workspace.Find(w.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := ws.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	done := make(chan int, 1)
	go func() {
		code, _, _ := mason("rehash", "art_aaaaaa", "-m", "waits")
		done <- code
	}()
	select {
	case <-done:
		t.Fatal("rehash finished while the lock was held")
	case <-time.After(300 * time.Millisecond):
	}
	unlock()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("exit %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("rehash never finished after the lock was released")
	}
}

// issueWorkspace is a workspace whose issue artifact art_a1a1a1 (at issueURL)
// acknowledges the copy with title and body old, and a stand-in provider
// holding the copy now. A task tracked in the artifact makes it a source.
func issueWorkspace(t *testing.T, old, now string) (*testws.Workspace, *observetest.Fake) {
	t.Helper()
	f := observetest.New()
	f.Set(issueURL, "Issue title", old, "open")
	ack := f.Set(issueURL, "Issue title", old, "open")
	f.Set(issueURL, "Issue title", now, "open")
	files := promotedFiles(t)
	files["artifact/art_a1a1a1.md"] = rec("art_a1a1a1", "Issue one", "kind: issue", "url: "+issueURL, "acked_fp: \""+ack.String()+"\"")
	w := newWorkspace(t, files)
	useProvider(t, f)
	mustMason(t, "sync") // makes the lock file, which -m takes
	return w, f
}

func failTracker(t *testing.T) {
	t.Helper()
	old := newTracker
	newTracker = func() tracker.Tracker {
		t.Fatal("the tracker was asked")
		return trackertest.NewStrict(t)
	}
	t.Cleanup(func() { newTracker = old })
}

func TestRehashOfAnIssueWithoutAReasonShowsTheChangeAndWritesNothing(t *testing.T) {
	w, _ := issueWorkspace(t, "one\n", "two\n")
	before := snapshot(t, w)
	code, out, errOut := mason("rehash", "art_a1a1a1")
	if code != 0 || errOut != "" || !strings.Contains(out, "two") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	sameFiles(t, w, before)
}

func TestRehashOfAnIssueAsksTheTrackerNothing(t *testing.T) {
	w, _ := issueWorkspace(t, "one\n", "two\n")
	failTracker(t)
	mustMason(t, "rehash", "art_a1a1a1")
	mustMason(t, "rehash", "art_a1a1a1", "-m", "re-read")
	_ = w
}

func TestAFirstChecksumFlagsNoPart(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"artifact/art_aaaaaa.md": "---\nid: art_aaaaaa\ntitle: Sheet\nkind: file\npath: datasheets/a.pdf\ncreated: 2026-11-22\n---\n",
		"part/part_a1b2c3.md":    strings.Replace(heldPart, "%s", "art_aaaaaa", 1),
	})
	if err := os.MkdirAll(filepath.Join(w.Root, "datasheets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Root, "datasheets", "a.pdf"), []byte("sheet"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustMason(t, "sync")
	mustMason(t, "rehash", "art_aaaaaa", "-m", "first read")
	mustMason(t, "sync")
	if got := w.Read("artifact/art_aaaaaa.md"); !strings.Contains(got, testws.SumHex([]byte("sheet"))) {
		t.Errorf("artifact:\n%s", got)
	}
	if out := mustMason(t, "stale"); out != "" {
		t.Errorf("stale:\n%s", out)
	}
}

func TestRehashBeforeTheUpgradeAsksForSync(t *testing.T) {
	files := promotedFiles(t)
	old := tracker.Issue{Title: "Issue title", Body: "one\n"}.Fingerprint().String()
	files["task/task_p1p1p1.md"] = strings.Replace(files["task/task_p1p1p1.md"], "tracked_in: [art_a1a1a1]", "tracked_in: [art_a1a1a1]\nissue_fp: \""+old+"\"", 1)
	w := newWorkspace(t, files)
	f := observetest.New()
	f.Set(issueURL, "Issue title", "two\n", "open")
	useProvider(t, f)
	before := snapshot(t, w)
	code, out, errOut := mason("rehash", "art_a1a1a1")
	if code != 1 || out != "" || !strings.Contains(errOut, "run mason sync to move it to art_a1a1a1") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	sameFiles(t, w, before)
}

func TestRehashOfAnUnreadableFileRefuses(t *testing.T) {
	cases := []struct{ name, want string }{
		{"missing", "no file at iot:a.txt"},
		{"not a regular file", "a held file must be a regular file"},
		{"a checkout that can't be opened", "can't be opened"},
		{"unknown product", "isn't a product this workspace knows"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, file := productFile(t, "board v2")
			switch c.name {
			case "missing":
				os.Remove(file)
			case "not a regular file":
				os.Remove(file)
				if err := os.Mkdir(file, 0o755); err != nil {
					t.Fatal(err)
				}
			case "a checkout that can't be opened":
				if err := os.Rename(filepath.Join(w.Root, "..", "iot"), filepath.Join(w.Root, "..", "iot-gone")); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Rename(filepath.Join(w.Root, "..", "iot-gone"), filepath.Join(w.Root, "..", "iot")) })
			case "unknown product":
				cfg := filepath.Join(w.Root, ".loremason", "config.yaml")
				if err := os.WriteFile(cfg, []byte("version: "+testws.Version+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			mustMason(t, "sync")
			before := snapshot(t, w)
			code, out, errOut := mason("rehash", "art_aaaaaa", "-m", "why")
			if code != 1 || out != "" || !strings.Contains(errOut, c.want) {
				t.Errorf("exit %d, stdout %q, stderr %q; want %q", code, out, errOut, c.want)
			}
			if _, vout, _ := mason("validate"); !strings.Contains(vout, c.want) {
				t.Errorf("validate lacks %q:\n%s", c.want, vout)
			}
			sameFiles(t, w, before)
			if out := mustMason(t, "stale"); out != "" {
				t.Errorf("stale:\n%s", out)
			}
		})
	}
}

func TestRehashOfAnUnreadableIssueRefuses(t *testing.T) {
	t.Run("never fetched", func(t *testing.T) {
		w, f := issueWorkspace(t, "one\n", "two\n")
		useProvider(t, observetest.New())
		_ = f
		before := snapshot(t, w)
		code, out, errOut := mason("rehash", "art_a1a1a1", "-m", "why")
		if code != 1 || out != "" || !strings.Contains(errOut, "the issue isn't in this checkout's cache") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
		}
		sameFiles(t, w, before)
		if out := mustMason(t, "stale"); out != "" {
			t.Errorf("stale:\n%s", out)
		}
	})
	t.Run("deleted", func(t *testing.T) {
		w, f := issueWorkspace(t, "one\n", "two\n")
		f.SetNotFound(issueURL)
		f.SetAge(issueURL, 3*time.Hour)
		before := snapshot(t, w)
		code, out, errOut := mason("rehash", "art_a1a1a1", "-m", "why")
		if code != 1 || out != "" || !strings.Contains(errOut, "the issue couldn't be found or read (checked 3h ago)") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
		}
		sameFiles(t, w, before)
	})
}

func TestRehashOfAnUnchangedIssueSaysSo(t *testing.T) {
	w, _ := issueWorkspace(t, "one\n", "one\n")
	before := snapshot(t, w)
	for _, args := range [][]string{{"rehash", "art_a1a1a1"}, {"rehash", "art_a1a1a1", "-m", "why"}} {
		code, out, errOut := mason(args...)
		if code != 0 || errOut != "" || !strings.Contains(out, "already matches its acknowledged fingerprint") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	sameFiles(t, w, before)
}

func TestRehashAcknowledgesTheLatestCopy(t *testing.T) {
	t.Run("file", func(t *testing.T) {
		w, file := productFile(t, "board v2")
		mustMason(t, "sync")
		mustMason(t, "rehash", "art_aaaaaa", "-m", "v2")
		if err := os.WriteFile(file, []byte("board v3"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := w.Read("artifact/art_aaaaaa.md"); !strings.Contains(got, testws.SumHex([]byte("board v2"))) {
			t.Errorf("artifact:\n%s", got)
		}
		if _, out, _ := mason("validate"); !strings.Contains(out, "has changed since its checksum was recorded") {
			t.Errorf("validate:\n%s", out)
		}
	})
	t.Run("issue", func(t *testing.T) {
		w, f := issueWorkspace(t, "one\n", "two\n")
		mustMason(t, "rehash", "art_a1a1a1", "-m", "two")
		want := observetest.FP("Issue title", "two\n").String()
		if got := w.Read("artifact/art_a1a1a1.md"); !strings.Contains(got, `acked_fp: "`+want+`"`) {
			t.Errorf("artifact:\n%s", got)
		}
		if code, out, _ := mason("rehash", "art_a1a1a1"); code != 0 || !strings.Contains(out, "already matches") {
			t.Errorf("exit %d, stdout %q", code, out)
		}
		f.Set(issueURL, "Issue title", "three\n", "open")
		if code, out, _ := mason("rehash", "art_a1a1a1"); code != 0 || !strings.Contains(out, "three") {
			t.Errorf("a later change: exit %d, stdout %q", code, out)
		}
	})
}

func TestRehashWithAStandInProvider(t *testing.T) {
	w, _ := issueWorkspace(t, "one\n", "two\n")
	failTracker(t)
	code, out, errOut := mason("rehash", "art_a1a1a1", "-m", "two")
	if code != 0 || !strings.Contains(out, "the copy fetched") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	ev, err := os.ReadFile(strings.Split(out, "\n")[0])
	if err != nil {
		t.Fatal(err)
	}
	if got := string(ev); !strings.Contains(got, "Rehash of art_a1a1a1: "+issueURL) || !strings.Contains(got, "two") {
		t.Errorf("evidence:\n%s", got)
	}
	if got := w.Read("artifact/art_a1a1a1.md"); !strings.Contains(got, observetest.FP("Issue title", "two\n").String()) {
		t.Errorf("artifact:\n%s", got)
	}
}
