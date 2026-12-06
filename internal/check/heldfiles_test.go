package check

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
)

func sumHex(s string) string {
	b := sha256.Sum256([]byte(s))
	return hex.EncodeToString(b[:])
}

// heldRecord is an artifact record that holds the file at rel. sum is
// written as is; "-" leaves the checksum field out.
func heldRecord(id, rel, sum string) string {
	text := "---\nid: " + id + "\ntitle: A sheet\nkind: file\npath: " + rel + "\n"
	if sum != "-" {
		text += "sha256: \"" + sum + "\"\n"
	}
	return text + "created: 2026-11-22\n---\n"
}

func heldEvidenceFrom(id, from string) string {
	return "---\nid: " + id + "\ntitle: Reading\nfrom: " + from + "\ncreated: 2026-11-22\n---\n"
}

func loadRecords(t *testing.T, records map[string]string) *graph.Graph {
	t.Helper()
	return testws.New(t, records).Load()
}

func TestHeldFilesOnDisk(t *testing.T) {
	good := sumHex("good")
	other := sumHex("other")
	fsys := fstest.MapFS{
		"datasheets/ok.pdf":      {Data: []byte("good")},
		"datasheets/changed.pdf": {Data: []byte("good")},
		"datasheets/nosum.pdf":   {Data: []byte("good")},
		"datasheets/empty.pdf":   {Data: []byte("good")},
		"datasheets/bad.pdf":     {Data: []byte("good")},
		"datasheets/dir":         {Mode: fs.ModeDir},
		"datasheets/lonely.pdf":  {Data: []byte("good")},
	}
	cases := []struct {
		name    string
		records map[string]string
		want    []string // substrings, one per diagnostic
	}{
		{"missing", map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/gone.pdf", good)},
			[]string{"graph/artifact/art_a1a1a1.md:5: warning: no file at datasheets/gone.pdf; restore it, or correct `path`"}},
		{"a folder", map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/dir", good)},
			[]string{"warning: can't read datasheets/dir as a file inside the workspace (not a regular file); a held file must be a regular file, and a link to it must be relative and stay inside the workspace"}},
		{"no checksum", map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/nosum.pdf", "-")},
			[]string{"graph/artifact/art_a1a1a1.md:5: warning: no checksum recorded for datasheets/nosum.pdf; add `sha256: <the file's SHA-256>` (sha256sum, or shasum -a 256 on macOS)"}},
		{"changed, linked twice", map[string]string{
			"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/changed.pdf", other),
			"evidence/ev_b2b2b2.md":  heldEvidenceFrom("ev_b2b2b2", "art_a1a1a1"),
			"evidence/ev_c3c3c3.md":  heldEvidenceFrom("ev_c3c3c3", "art_a1a1a1"),
		}, []string{"graph/artifact/art_a1a1a1.md:6: warning: datasheets/changed.pdf has changed since its checksum was recorded (recorded " + other[:12] + "…, now " + good[:12] + "…); re-read ev_b2b2b2, ev_c3c3c3, then update `sha256`"}},
		{"changed, no links", map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/lonely.pdf", other)},
			[]string{"re-read what cites it, then update `sha256`"}},
		{"matches", map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/ok.pdf", good)}, nil},
		{"empty sum", map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/empty.pdf", "")}, nil},
		{"malformed sum", map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/bad.pdf", "ABC")}, nil},
		{"missing and no checksum is one", map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/gone.pdf", "-")},
			[]string{"no file at datasheets/gone.pdf"}},
		{"nothing held", map[string]string{"artifact/art_a1a1a1.md": "---\nid: art_a1a1a1\ntitle: A page\nkind: page\nurl: https://example.com/p\ncreated: 2026-11-22\n---\n"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := lines(HeldFilesOnDisk(fsys, loadRecords(t, c.records)))
			gotLines := strings.Split(strings.TrimSpace(got), "\n")
			if got == "" {
				gotLines = nil
			}
			if len(gotLines) != len(c.want) {
				t.Fatalf("got:\n%s\nwant %d diagnostics", got, len(c.want))
			}
			for i, want := range c.want {
				if !strings.Contains(gotLines[i], want) {
					t.Errorf("got %q, want it to contain %q", gotLines[i], want)
				}
			}
		})
	}
}

// recordingFS notes every name it is asked for, and fails as told.
type recordingFS struct {
	asked    []string
	statErr  error
	readFail bool
	mode     fs.FileMode // the mode Stat reports, when set
}

func (r *recordingFS) Open(name string) (fs.File, error) {
	r.asked = append(r.asked, "open "+name)
	return failingFile{name: name, fail: r.readFail}, nil
}

func (r *recordingFS) Stat(name string) (fs.FileInfo, error) {
	r.asked = append(r.asked, "stat "+name)
	if r.statErr != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: r.statErr}
	}
	return fstest.MapFS{name: {Data: []byte("x"), Mode: r.mode}}.Stat(name)
}

type failingFile struct {
	name string
	fail bool
}

func (f failingFile) Stat() (fs.FileInfo, error) { return fstest.MapFS{f.name: {}}.Stat(f.name) }
func (f failingFile) Close() error               { return nil }
func (f failingFile) Read([]byte) (int, error) {
	if f.fail {
		return 0, &fs.PathError{Op: "read", Path: f.name, Err: errors.New("input/output error")}
	}
	return 0, io.EOF
}

func TestHeldFilesOnDiskReportsWhatItCantRead(t *testing.T) {
	g := loadRecords(t, map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/x.pdf", sumHex("x"))})
	for _, c := range []struct {
		name   string
		fsys   *recordingFS
		reason string
	}{
		{"stat", &recordingFS{statErr: fs.ErrPermission}, "(permission denied)"},
		{"read", &recordingFS{readFail: true}, "(input/output error)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := lines(HeldFilesOnDisk(c.fsys, g))
			if !strings.Contains(got, "warning: can't read datasheets/x.pdf as a file inside the workspace "+c.reason) || strings.Count(got, "\n") != 1 {
				t.Errorf("got:\n%s", got)
			}
		})
	}
}

func TestHeldFilesOnDiskNeverAsksForABadPath(t *testing.T) {
	g := loadRecords(t, map[string]string{
		"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "../out.pdf", sumHex("x")),
		"artifact/art_b2b2b2.md": heldRecord("art_b2b2b2", "/abs.pdf", sumHex("y")),
	})
	r := &recordingFS{}
	if got := lines(HeldFilesOnDisk(r, g)); got != "" || len(r.asked) != 0 {
		t.Errorf("got %q, asked %v", got, r.asked)
	}
}

func TestHeldFilesOnDiskUsesTheTypesFieldNames(t *testing.T) {
	good := sumHex("good")
	g := loadRecords(t, map[string]string{
		"artifact/art_a1a1a1.md": "---\nid: art_a1a1a1\ntitle: A\nkind: page\nurl: datasheets/gone.pdf\ncommit: \"" + good + "\"\ncreated: 2026-11-22\n---\n",
		"artifact/art_b2b2b2.md": "---\nid: art_b2b2b2\ntitle: B\nkind: page\nurl: datasheets/b.pdf\ncommit: \"" + sumHex("old") + "\"\ncreated: 2026-11-22\n---\n",
		"artifact/art_c3c3c3.md": "---\nid: art_c3c3c3\ntitle: C\nkind: page\nurl: datasheets/b.pdf\ncreated: 2026-11-22\n---\n",
	})
	for _, f := range g.Files {
		ty := *f.Type
		spec := *ty.HeldFile
		spec.Path, spec.SHA256 = "url", "commit"
		ty.HeldFile = &spec
		f.Type = &ty
		f.Folder = f.Type // not misplaced
	}
	got := lines(HeldFilesOnDisk(fstest.MapFS{"datasheets/b.pdf": {Data: []byte("good")}}, g))
	for _, want := range []string{"restore it, or correct `url`", "then update `commit`", "add `commit: <the file's SHA-256>`"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "`path`") || strings.Contains(got, "`sha256`") {
		t.Errorf("names the shipped fields:\n%s", got)
	}
}

func TestHeldFilesOnDiskThroughRootRefusesALinkOut(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	target := filepath.Join(elsewhere, "secret.pdf")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "datasheets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "datasheets", "out.pdf")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	g := loadRecords(t, map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/out.pdf", sumHex("x"))})
	got := lines(HeldFilesOnDisk(root.FS(), g))
	if !strings.Contains(got, "warning: can't read datasheets/out.pdf as a file inside the workspace (") || strings.Count(got, "\n") != 1 {
		t.Errorf("got:\n%s", got)
	}
}

// An unreadable file with a malformed checksum gets the one warning about
// the read, not a second from the checksum.
func TestHeldFilesOnDiskOneDiagnosticForAnUnreadableFile(t *testing.T) {
	g := loadRecords(t, map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/x.pdf", "ABC")})
	got := lines(HeldFilesOnDisk(&recordingFS{statErr: fs.ErrPermission}, g))
	if !strings.Contains(got, "warning: can't read datasheets/x.pdf") || strings.Count(got, "\n") != 1 {
		t.Errorf("got:\n%s", got)
	}
}

// A FIFO or a device is reported and never opened: opening a FIFO can block.
func TestHeldFilesOnDiskNeverOpensAFifoOrDevice(t *testing.T) {
	g := loadRecords(t, map[string]string{"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/x.pdf", sumHex("x"))})
	for _, c := range []struct {
		name string
		mode fs.FileMode
	}{
		{"fifo", fs.ModeNamedPipe},
		{"device", fs.ModeDevice},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := &recordingFS{mode: c.mode}
			got := lines(HeldFilesOnDisk(r, g))
			if strings.Count(got, "\n") != 1 || strings.Count(got, "not a regular file") != 1 {
				t.Errorf("got:\n%s", got)
			}
			for _, a := range r.asked {
				if strings.HasPrefix(a, "open ") {
					t.Errorf("asked %v, which opens the file", r.asked)
				}
			}
		})
	}
}

// A misplaced record is checked against neither type, so its file isn't
// looked for either.
func TestHeldFilesOnDiskSkipsAMisplacedRecord(t *testing.T) {
	g := loadRecords(t, map[string]string{"task/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/gone.pdf", sumHex("x"))})
	r := &recordingFS{}
	if got := lines(HeldFilesOnDisk(r, g)); got != "" || len(r.asked) != 0 {
		t.Errorf("got %q, asked %v", got, r.asked)
	}
}

// A path with spaces around it, or only spaces, gets the path diagnostic or
// the schema's, never a disk warning too.
func TestHeldFilesOnDiskNeverAsksForASpacedPath(t *testing.T) {
	g := loadRecords(t, map[string]string{
		"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "'datasheets/a.pdf '", sumHex("x")),
		"artifact/art_b2b2b2.md": heldRecord("art_b2b2b2", "' '", sumHex("y")),
	})
	r := &recordingFS{}
	if got := lines(HeldFilesOnDisk(r, g)); got != "" || len(r.asked) != 0 {
		t.Errorf("got %q, asked %v", got, r.asked)
	}
}
