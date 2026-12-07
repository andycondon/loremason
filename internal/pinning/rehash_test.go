package pinning

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws"
)

func sumOfText(s string) string {
	b := sha256.Sum256([]byte(s))
	return hex.EncodeToString(b[:])
}

// heldWorkspace is a workspace with one file artifact for datasheets/a.pdf,
// whose recorded checksum is sumLine (a whole header line, or "" for none).
func heldWorkspace(t *testing.T, sumLine string) *testws.Workspace {
	t.Helper()
	text := "---\nid: art_aaaaaa\ntitle: Sheet\nkind: file\npath: datasheets/a.pdf\n" + sumLine + "created: 2026-11-22\n---\n"
	w := testws.New(t, map[string]string{"artifact/art_aaaaaa.md": text})
	if err := os.MkdirAll(filepath.Join(w.Root, "datasheets"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSheet(t, w, "first")
	return w
}

func writeSheet(t *testing.T, w *testws.Workspace, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(w.Root, "datasheets", "a.pdf"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func diskOf(w *testws.Workspace) check.Disk { return check.Disk{Workspace: os.DirFS(w.Root)} }

func rehash(t *testing.T, w *testws.Workspace, id string) (*Plan, error) {
	t.Helper()
	res := checked(t, w)
	n, err := res.Graph.Lookup(id)
	if err != nil {
		t.Fatal(err)
	}
	return Rehash(n, res.Broken(), diskOf(w).Sum)
}

func TestRehashReplacesOnlyTheChecksumLine(t *testing.T) {
	w := heldWorkspace(t, "sha256: \""+strings.Repeat("0", 64)+"\"\n")
	before := w.Read("artifact/art_aaaaaa.md")
	p, err := rehash(t, w, "art_aaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	sum := sumOfText("first")
	if len(p.Actions) != 1 || !strings.Contains(p.Actions[0].What, "set sha256 to "+sum+" (recorded: "+strings.Repeat("0", 64)+")") {
		t.Errorf("actions = %v", p.Actions)
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(before, strings.Repeat("0", 64), sum, 1)
	if got := w.Read("artifact/art_aaaaaa.md"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRehashAddsTheChecksumFieldAndTheFileChecksClean(t *testing.T) {
	w := heldWorkspace(t, "")
	p, err := rehash(t, w, "art_aaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Actions[0].What, "(recorded: none)") {
		t.Errorf("action = %v", p.Actions[0])
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	if got := w.Read("artifact/art_aaaaaa.md"); !strings.Contains(got, "sha256: \""+sumOfText("first")+"\"") {
		t.Errorf("no checksum:\n%s", got)
	}
	res := checked(t, w)
	if ds := check.HeldFilesOnDisk(diskOf(w), res.Graph); len(ds) != 0 {
		t.Errorf("diagnostics: %v", ds)
	}
	if _, err := rehash(t, w, "art_aaaaaa"); !errors.Is(err, ErrSameSum) {
		t.Errorf("second rehash: %v", err)
	}
}

func TestRehashRefusesAFileChangedAfterItWasRead(t *testing.T) {
	w := heldWorkspace(t, "sha256: \""+strings.Repeat("0", 64)+"\"\n")
	p, err := rehash(t, w, "art_aaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	w.Edit("artifact/art_aaaaaa.md", "title: Sheet", "title: Sheets")
	if err := Apply(w.Root, p); err == nil || !strings.Contains(err.Error(), "changed after it was read") {
		t.Errorf("Apply = %v", err)
	}
}

func TestRehashRefusesABrokenFileWithoutReadingTheSum(t *testing.T) {
	w := heldWorkspace(t, "sha256: \"\"\n")
	res := checked(t, w)
	n := res.Graph.Node("art_aaaaaa")
	if !res.Broken()[n.File.Path] {
		t.Fatalf("not broken: %v", res.Diagnostics)
	}
	_, err := Rehash(n, res.Broken(), func(graph.HeldFile) (string, error) {
		t.Fatal("sum was called")
		return "", nil
	})
	var be *BrokenError
	if !errors.As(err, &be) || be.ID != "art_aaaaaa" || be.SumField != "sha256" {
		t.Fatalf("err = %v", err)
	}
	if want := "art_aaaaaa has errors; fix them first (an empty or malformed `sha256` can be removed), then run mason rehash again"; err.Error() != want {
		t.Errorf("err = %q", err)
	}
}

func TestRehashRefusesARecordThatHoldsNoFile(t *testing.T) {
	w := testws.New(t, map[string]string{"artifact/art_aaaaaa.md": "---\nid: art_aaaaaa\ntitle: Sheet\nkind: page\ncreated: 2026-11-22\n---\n"})
	res := checked(t, w)
	_, err := Rehash(res.Graph.Node("art_aaaaaa"), res.Broken(), func(graph.HeldFile) (string, error) {
		t.Fatal("sum was called")
		return "", nil
	})
	if err == nil || err.Error() != "art_aaaaaa holds no file" {
		t.Errorf("err = %v", err)
	}
}

// holding gives the node's type a held file, as a test of a type that
// declares one.
func holding(n *graph.Node, path string) {
	ty := *n.File.Type
	ty.HeldFile = &registry.HeldFileSpec{Path: path, SHA256: "sha256"}
	n.File.Type, n.File.Folder = &ty, &ty
}

func TestRehashRefusesAFixedRecord(t *testing.T) {
	w := testws.New(t, map[string]string{"evidence/ev_m3q8vb.md": "---\nid: ev_m3q8vb\ntitle: Seen\nobserved_at: 2026-11-29\ncreated: 2026-11-29\n---\n\nSeen.\n"})
	n := w.Node("ev_m3q8vb")
	holding(n, "title")
	_, err := Rehash(n, nil, func(graph.HeldFile) (string, error) {
		t.Fatal("sum was called")
		return "", nil
	})
	if err == nil || err.Error() != "ev_m3q8vb is a fixed record, which never changes once written" {
		t.Errorf("err = %v", err)
	}
}

func TestRehashRefusesASealedRevision(t *testing.T) {
	w := testws.New(t, map[string]string{"decision/dec_9w4hzd.md": acceptedDecision})
	sync(t, w)
	n := w.Node("dec_9w4hzd")
	holding(n, "title")
	_, err := Rehash(n, nil, func(graph.HeldFile) (string, error) {
		t.Fatal("sum was called")
		return "", nil
	})
	if err == nil || err.Error() != "revision 1 of dec_9w4hzd is sealed; run mason revise dec_9w4hzd first" {
		t.Errorf("err = %v", err)
	}
}

func TestRehashOfAMatchingSumIsErrSameSum(t *testing.T) {
	w := heldWorkspace(t, "sha256: \""+sumOfText("first")+"\"\n")
	p, err := rehash(t, w, "art_aaaaaa")
	if !errors.Is(err, ErrSameSum) || p != nil {
		t.Errorf("plan %v, err %v", p, err)
	}
}

func TestRehashReturnsTheSumErrorUnchanged(t *testing.T) {
	w := heldWorkspace(t, "sha256: \""+strings.Repeat("0", 64)+"\"\n")
	res := checked(t, w)
	boom := errors.New("boom")
	if _, err := Rehash(res.Graph.Node("art_aaaaaa"), res.Broken(), func(graph.HeldFile) (string, error) { return "", boom }); err != boom {
		t.Errorf("err = %v", err)
	}
}
