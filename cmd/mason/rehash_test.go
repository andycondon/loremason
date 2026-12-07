package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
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
