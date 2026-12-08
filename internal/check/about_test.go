package check

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws"
)

func TestAboutNamesOneRecordsDiagnostics(t *testing.T) {
	w := testws.New(t, map[string]string{
		"plan/plan_a1a1a1.md": rec("plan_a1a1a1", "One", "status: accepted"),
		"plan/plan_b2b2b2.md": rec("plan_b2b2b2", "Two", "status: nonsense"),
	})
	res, _ := run(t, w.Root)
	reg := registry.Load()
	path, ds, err := res.About(reg, "plan_a1a1a1")
	if err != nil || path != "graph/plan/plan_a1a1a1.md" || len(ds) != 0 {
		t.Errorf("clean record: %q, %v, %v", path, ds, err)
	}
	path, ds, err = res.About(reg, "plan_b2b2b2")
	if err != nil || path != "graph/plan/plan_b2b2b2.md" || len(ds) == 0 {
		t.Fatalf("bad record: %q, %v, %v", path, ds, err)
	}
	for _, d := range ds {
		if d.Path != path {
			t.Errorf("diagnostic at another file: %s", d)
		}
	}
	if errs, _ := ds.Count(); errs == 0 {
		t.Errorf("no errors in %v", ds)
	}
}

// A header that never loaded is found by its ID, through the diagnostics
// that name its file.
func TestAboutFindsARecordWithABrokenHeader(t *testing.T) {
	w := testws.New(t, map[string]string{
		"plan/plan_a1a1a1.md": rec("plan_a1a1a1", "One", "status: accepted"),
		"plan/plan_b2b2b2.md": "---\nid: plan_b2b2b2\ntitle: Two\nstatus: accepted\ncreated: 2026-11-22\n\nBody with no closing line.\n",
	})
	res, _ := run(t, w.Root)
	path, ds, err := res.About(registry.Load(), "plan_b2b2b2")
	if err != nil || path != "graph/plan/plan_b2b2b2.md" || len(ds) == 0 {
		t.Errorf("%q, %v, %v", path, ds, err)
	}
}

func TestAboutUnknownName(t *testing.T) {
	w := testws.New(t, map[string]string{"plan/plan_a1a1a1.md": rec("plan_a1a1a1", "One", "status: accepted")})
	res, _ := run(t, w.Root)
	for _, name := range []string{"plan_a1a1a2", "plan_zzzzzz", "nothing"} {
		if _, _, err := res.About(registry.Load(), name); err == nil || !strings.Contains(err.Error(), "no record is called") {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, _, err := res.About(registry.Load(), "plan_a1a1a2")
	if !strings.Contains(err.Error(), "did you mean") {
		t.Errorf("no suggestion: %v", err)
	}
}
