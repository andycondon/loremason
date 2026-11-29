package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newWorkspace(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".loremason"), 0o755)
	os.MkdirAll(filepath.Join(root, "a", "b"), 0o755)
	os.WriteFile(filepath.Join(root, ".loremason", "config.yaml"), []byte(config), 0o644)
	return root
}

func TestFindWalksUp(t *testing.T) {
	root := newWorkspace(t, "version: 1.2.3\n")
	w, err := Find(filepath.Join(root, "a", "b"), "")
	if err != nil || w.Root != root || w.Config.Version != "1.2.3" {
		t.Fatalf("got %+v, %v", w, err)
	}
}

func TestOverrideWins(t *testing.T) {
	here, there := newWorkspace(t, "version: 1\n"), newWorkspace(t, "version: 2\n")
	w, err := Find(here, there)
	if err != nil || w.Root != there {
		t.Fatalf("got %+v, %v", w, err)
	}
}

func TestErrors(t *testing.T) {
	plain := t.TempDir()
	for name, c := range map[string]struct{ dir, override, want string }{
		"no workspace":    {plain, "", "no workspace here"},
		"bad override":    {newWorkspace(t, "version: 1\n"), plain, Env},
		"unknown setting": {newWorkspace(t, "version: 1\nversoin: 2\n"), "", "versoin"},
		"empty config":    {newWorkspace(t, ""), "", "`version` is missing"},
	} {
		if _, err := Find(c.dir, c.override); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestNearest(t *testing.T) {
	root := newWorkspace(t, "version: 1\n")
	if got, err := Nearest(filepath.Join(root, "a", "b")); err != nil || got != root {
		t.Errorf("got %q, %v", got, err)
	}
	if got, err := Nearest(t.TempDir()); err != nil || got != "" {
		t.Errorf("plain folder: got %q, %v", got, err)
	}
	empty := newWorkspace(t, "")
	if got, err := Nearest(empty); err != nil || got != empty {
		t.Errorf("empty config: got %q, %v", got, err)
	}
	missing := newWorkspace(t, "")
	os.Remove(filepath.Join(missing, ".loremason", "config.yaml"))
	if got, err := Nearest(missing); err != nil || got != missing {
		t.Errorf("missing config: got %q, %v", got, err)
	}
}

func TestCreateMakesAFolderAWorkspace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "x", "y")
	made, err := Create(dir, "1.2.3", false)
	if err != nil {
		t.Fatal(err)
	}
	found, err := Find(dir, "")
	if err != nil || found.Root != dir || found.Config.Version != "1.2.3" {
		t.Fatalf("got %+v, %v", found, err)
	}
	if made.Root != dir || made.Config.Version != "1.2.3" {
		t.Errorf("returned %+v", made)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".loremason", "config.yaml"))
	if err != nil || string(data) != "version: 1.2.3\n" {
		t.Errorf("config %q, %v", data, err)
	}
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestCreateRefusesAWorkspace(t *testing.T) {
	root := newWorkspace(t, "version: 1\n")
	cfg := filepath.Join(root, ".loremason", "config.yaml")
	before, _ := os.ReadFile(cfg)
	rootNames, markerNames := names(t, root), names(t, filepath.Join(root, ".loremason"))
	for _, nested := range []bool{false, true} {
		_, err := Create(root, "2", nested)
		if !errors.Is(err, ErrExists) || !strings.Contains(err.Error(), root) {
			t.Errorf("nested=%v: got %v", nested, err)
		}
	}
	after, _ := os.ReadFile(cfg)
	if string(after) != string(before) ||
		strings.Join(names(t, root), ",") != strings.Join(rootNames, ",") ||
		strings.Join(names(t, filepath.Join(root, ".loremason")), ",") != strings.Join(markerNames, ",") {
		t.Error("a refused Create changed the workspace")
	}
}

func TestCreateRefusesANestedWorkspace(t *testing.T) {
	outer := newWorkspace(t, "version: 1\n")
	for _, inner := range []string{filepath.Join(outer, "a", "b"), filepath.Join(outer, "new")} {
		_, err := Create(inner, "1", false)
		if !errors.Is(err, ErrNested) || !strings.Contains(err.Error(), outer) {
			t.Errorf("%s: got %v", inner, err)
		}
		if _, err := os.Stat(filepath.Join(inner, ".loremason")); err == nil {
			t.Errorf("%s: marker was created", inner)
		}
	}
	if _, err := os.Stat(filepath.Join(outer, "new")); err == nil {
		t.Error("refused folder was created")
	}
	inner := filepath.Join(outer, "a", "b")
	if _, err := Create(inner, "1", true); err != nil {
		t.Fatal(err)
	}
	if w, err := Find(inner, ""); err != nil || w.Root != inner {
		t.Errorf("got %+v, %v", w, err)
	}
}

func TestLockWaitsForTheHolder(t *testing.T) {
	w, err := Find(newWorkspace(t, "version: 1\n"), "")
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := w.Lock()
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan func())
	go func() {
		u, err := w.Lock() // its own file descriptor, so it contends
		if err != nil {
			t.Error(err)
		}
		got <- u
	}()
	select {
	case <-got:
		t.Fatal("a second Lock returned while the first was held")
	case <-time.After(200 * time.Millisecond):
	}
	unlock()
	unlock() // harmless twice
	select {
	case u := <-got:
		u()
	case <-time.After(5 * time.Second):
		t.Fatal("the second Lock never returned after the first unlocked")
	}
}

func TestLockOnAReadOnlyWorkspaceIsANoOp(t *testing.T) {
	root := newWorkspace(t, "version: 1\n")
	w, err := Find(root, "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".loremason")
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	unlock, err := w.Lock()
	if err != nil {
		t.Fatalf("got %v", err)
	}
	unlock()
	unlock()
}
