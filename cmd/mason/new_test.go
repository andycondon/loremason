package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

func TestNew(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	code, out, errOut := mason("new", "tech-spec", "--title", "Reading files safely", "--part-of", "search")
	path := strings.TrimSuffix(out, "\n")
	if code != 0 || errOut != "" || filepath.Dir(path) != filepath.Join(w.Root, "graph", "tech-spec") {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "title: Reading files safely\n") {
		t.Errorf("%v\n%s", err, data)
	}
}

const sessionIni = "ini_a1b2c3"

func sessionWorkspace(t *testing.T) *testws.Workspace {
	t.Helper()
	w := newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	t.Setenv("LOREMASON_SESSION", "sess-1")
	return w
}

const otherIni = "ini_d4e5f6"

func TestNewGeneratedFlagsNeverCollideWithItsOwn(t *testing.T) {
	own := map[string]bool{"title": true, "initiative": true, "help": true, "h": true}
	reg := types()
	for _, typ := range reg.Types {
		seen := map[string]string{}
		for name := range typ.Edges {
			f := edgeFlag(name)
			if own[f] {
				t.Errorf("%s: edge %s makes --%s, which new uses", typ.Name, name, f)
			}
			if prev, ok := seen[f]; ok {
				t.Errorf("%s: edges %s and %s both make --%s", typ.Name, prev, name, f)
			}
			seen[f] = name
		}
		// And declaring them all must not panic on a repeated name.
		fs := flag.NewFlagSet(typ.Name, flag.ContinueOnError)
		newCmd.SetupFor(fs, typ.Name)
	}
}
