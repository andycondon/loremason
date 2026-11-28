package publish

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func names(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func TestFileWritesOnceAndLeavesNoTemp(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "a.md")
	if err := File(p, "one\n"); err != nil {
		t.Fatal(err)
	}
	if err := File(p, "two\n"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("second File: %v, want fs.ErrExist", err)
	}
	if data, _ := os.ReadFile(p); string(data) != "one\n" {
		t.Errorf("content %q", data)
	}
	if got := names(t, filepath.Dir(p)); len(got) != 1 {
		t.Errorf("files: %v", got)
	}
}

func TestFailedWriteLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.md")
	boom := errors.New("disk full")
	err := publish(p, func(f *os.File) error {
		f.WriteString("part")
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
	if got := names(t, dir); len(got) != 0 {
		t.Errorf("left behind: %v", got)
	}
}
