package check

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

// A revision that waits to be written down says "run mason sync" for a
// written record, but for the bare template, which sync leaves alone, it says
// to write the record first.
func TestPendingRevisionOfAnUnwrittenRecordSaysToWriteIt(t *testing.T) {
	plan := rec("plan_a1a1a1", "Plan", "status: accepted")
	header := "---\nid: step_s1s1s1\ntitle: Step\npart_of: plan_a1a1a1\ncreated: 2026-11-22\n---\n\n"
	template := coretypes.Registry().ByPrefix("step").Body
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

// Evidence with no recorded fingerprint says "run `mason sync`" once it is
// written, but while it is still the template, which sync leaves alone, it
// says to write it first.
func TestUnrecordedFingerprintOfUnwrittenEvidenceSaysToWriteIt(t *testing.T) {
	header := "---\nid: ev_p4n2xa\ntitle: Seen\nobserved_at: 2026-11-22T10:00:00Z\ncreated: 2026-11-22\n---\n\n"
	cases := []struct {
		name, body, want string
	}{
		{"template", coretypes.Registry().ByPrefix("ev").Body, "isn't written down yet; write ev_p4n2xa, which is still the template `mason new` wrote, then run `mason sync`"},
		{"written", "The words.\n", "isn't written down yet; run `mason sync`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, got := run(t, testws.New(t, map[string]string{"evidence/ev_p4n2xa.md": header + c.body}).Root)
			if !strings.Contains(got, "the fingerprint of ev_p4n2xa "+c.want) {
				t.Errorf("got:\n%s", got)
			}
		})
	}
}
