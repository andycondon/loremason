package check

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws"
)

// A revision that waits to be written down says "run mason sync" for a
// written record, but for the bare template, which sync leaves alone, it says
// to write the record first.
func TestPendingRevisionOfAnUnwrittenRecordSaysToWriteIt(t *testing.T) {
	plan := rec("plan_a1a1a1", "Plan", "status: accepted")
	header := "---\nid: step_s1s1s1\ntitle: Step\npart_of: plan_a1a1a1\ncreated: 2026-11-22\n---\n\n"
	template := registry.Load().ByPrefix("step").Body
	cases := []struct {
		name, body, want string
	}{
		{"template", template, "write step_s1s1s1, which is still the template `mason new` wrote, then run `mason sync`"},
		{"written", "Change the read call; check with one test.\n", "run `mason sync`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, got := run(t, testws.New(t, map[string]string{"plan/plan_a1a1a1.md": plan, "step/step_s1s1s1.md": header + c.body}).Root)
			if !strings.Contains(got, "will seal it once it is; "+c.want) {
				t.Errorf("got:\n%s", got)
			}
		})
	}
}
