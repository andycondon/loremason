package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws/coretypes"
	"github.com/andycondon/loremason/schema"
)

// brokenPack declares a type with no schema file, so Parse refuses it.
var brokenPack = registry.Pack{Name: "broken", FS: fstest.MapFS{"types.yaml": {Data: []byte("types:\n  widget:\n    prefix: wid\n    layer: committing\n    meaning: [title, body]\n")}}}

// useTypes stands in another registry loader for the test.
func useTypes(t *testing.T, load func() (*registry.Registry, error)) {
	t.Helper()
	saved := loadTypes
	loadTypes = load
	t.Cleanup(func() { loadTypes = saved })
}

// useFormerFinding stands in the types with finding once named otherwise
// (coretypes.FormerFinding), for tests of sync's move.
func useFormerFinding(t *testing.T) {
	t.Helper()
	useTypes(t, func() (*registry.Registry, error) { return coretypes.FormerFinding(), nil })
}

func TestABrokenPackStopsBeforeAnyRecordIsRead(t *testing.T) {
	_, err := registry.Parse(schema.FS, brokenPack)
	var se *registry.SchemaError
	if !errors.As(err, &se) || se.Origin.Pack != "broken" || se.Type != "widget" || se.Rule != registry.RuleNoSchema {
		t.Fatalf("the broken pack is not refused as expected: %v", err)
	}

	w := newWorkspace(t, initiativeWorkspace(t))
	useTypes(t, func() (*registry.Registry, error) { return registry.Parse(schema.FS, brokenPack) })

	index := filepath.Join(w.Root, ".loremason", "index.db")
	if _, err := os.Stat(index); err == nil {
		t.Fatal("the index exists before the run")
	}
	code, out, errOut := mason("validate")
	if code != 1 || out != "" {
		t.Errorf("validate: exit %d, stdout %q", code, out)
	}
	for _, want := range []string{"the built-in schemas are broken", "pack broken", "widget", "no widget.json"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("validate stderr lacks %q: %q", want, errOut)
		}
	}
	if _, err := os.Stat(index); err == nil {
		t.Error("validate built the index")
	}

	for _, args := range [][]string{
		{"new", "task", "--title", "x"},
		{"new", "task", "--title", "x", "--part-of", ini},
	} {
		code, _, errOut := mason(args...)
		if code != 1 || !strings.Contains(errOut, "pack broken") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
	tasks, err := filepath.Glob(filepath.Join(w.Root, "graph", "task", "*.md"))
	if err != nil || len(tasks) != 2 {
		t.Errorf("tasks %v, %v", tasks, err)
	}

	if code, _, errOut := mason("--help"); code != 0 {
		t.Errorf("--help: exit %d, stderr %q", code, errOut)
	}
	initEnv(t)
	t.Chdir(t.TempDir())
	if code, _, errOut := mason("init"); code != 0 || errOut != "" {
		t.Errorf("init: exit %d, stderr %q", code, errOut)
	}
}

func TestBuiltInTypesLoad(t *testing.T) {
	reg, err := loadTypes()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packs {
		found := false
		for _, typ := range reg.Types {
			if typ.Origin.Pack == p.Name {
				found = true
			}
		}
		if !found {
			t.Errorf("no type comes from pack %s", p.Name)
		}
	}
}
