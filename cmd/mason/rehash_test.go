package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

func sumHex(s string) string {
	b := sha256.Sum256([]byte(s))
	return hex.EncodeToString(b[:])
}

// productFile is a workspace whose file artifact art_aaaaaa holds iot:a.txt,
// recorded as having contents "board"; the file on disk now says now.
func productFile(t *testing.T, now string) (*testws.Workspace, string) {
	t.Helper()
	w := newWorkspace(t, map[string]string{
		"artifact/art_aaaaaa.md": fileArtifact("art_aaaaaa", "iot:a.txt", sumHex("board")),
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
	want := "graph/artifact/art_aaaaaa.md: set sha256 to " + sumHex("board v2") + " (recorded: " + sumHex("board") + ")\n"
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
	if code != 0 || !strings.Contains(out, "set sha256 to "+sumHex("board v2")) {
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
	if got := w.Read("artifact/art_aaaaaa.md"); !strings.Contains(got, sumHex("board v2")) {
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
		"artifact/art_aaaaaa.md": fileArtifact("art_aaaaaa", "datasheets/a.pdf", sumHex("sheet")),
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
