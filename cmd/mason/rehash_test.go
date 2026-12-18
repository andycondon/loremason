package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/observe/observetest"
	"github.com/andycondon/loremason/internal/testws"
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

func TestRehashAcknowledgesTheLatestCopy(t *testing.T) {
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
