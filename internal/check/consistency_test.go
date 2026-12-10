package check

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

// taskSections are the four headings a task must carry, so test tasks pass the intent-first rules.
const taskSections = "\n## Intent\n\n## Value\n\n## Scope\n\n## Acceptance criteria\n"

func rec(id, title string, lines ...string) string {
	s := "---\nid: " + id + "\ntitle: " + title + "\n" + strings.Join(lines, "\n") + "\ncreated: 2026-11-22\n---\n\nBody.\n"
	if strings.HasPrefix(id, "task_") {
		s += taskSections
	}
	return s
}

// warnings returns the diagnostics of a workspace, which must hold no errors.
func warnings(t *testing.T, records map[string]string) string {
	t.Helper()
	res, got := run(t, testws.New(t, records).Root)
	if errs, _ := res.Diagnostics.Count(); errs != 0 {
		t.Fatalf("errors:\n%s", got)
	}
	var keep []string
	for _, l := range strings.Split(got, "\n") {
		if l != "" && !strings.Contains(l, "run `mason sync`") { // unrelated to the rules here
			keep = append(keep, l+"\n")
		}
	}
	return strings.Join(keep, "")
}

func wantWarning(t *testing.T, name, got, sub string) {
	t.Helper()
	if sub == "" && got != "" {
		t.Errorf("%s: unexpected:\n%s", name, got)
	}
	if sub != "" && !strings.Contains(got, sub) {
		t.Errorf("%s: want %q in:\n%s", name, sub, got)
	}
}

// A belief in force with a disputing support link warns; an incorrect one
// doesn't.
func TestHeldBeliefThatIsDisputedWarns(t *testing.T) {
	belief := func(status string) map[string]string {
		return map[string]string{
			"belief/bel_b1b1b1.md":  rec("bel_b1b1b1", "B", "claim: x", "status: "+status, "asserted_by: agent", "support: [{id: s1, evidence: ev_e1e1e1, direction: disputes}]"),
			"evidence/ev_e1e1e1.md": rec("ev_e1e1e1", "E", "observed_at: 2026-11-22T10:00:00Z", "from: []"),
		}
	}
	got := warnings(t, belief("held"))
	wantWarning(t, "held", got, "a rebut means the belief is incorrect")
	wantWarning(t, "incorrect", warnings(t, belief("incorrect")), "")
}

// The within, target_status and one_in_force constraints each warn when broken.
func TestEdgeConstraintsWarn(t *testing.T) {
	q := func(id string) string { return rec(id, "Q", "question: What?", "options: [{id: o1, title: One}]") }
	dec := func(id, status string, lines ...string) string {
		return rec(id, "D", append([]string{"status: " + status}, lines...)...)
	}
	cases := []struct {
		name    string
		records map[string]string
		want    string
	}{
		{"chooses another question's option", map[string]string{
			"question/q_a1a1a1.md": q("q_a1a1a1"), "question/q_b2b2b2.md": q("q_b2b2b2"),
			"decision/dec_d1d1d1.md": dec("dec_d1d1d1", "proposed", "answers: [q_a1a1a1]", "chooses: [q_b2b2b2/o1]"),
		}, "a sub-record of q_b2b2b2"},
		{"chooses its own question's option", map[string]string{
			"question/q_a1a1a1.md":   q("q_a1a1a1"),
			"decision/dec_d1d1d1.md": dec("dec_d1d1d1", "proposed", "answers: [q_a1a1a1]", "chooses: [q_a1a1a1/o1]"),
		}, ""},
		{"two accepted decisions answer one question", map[string]string{
			"question/q_a1a1a1.md":   q("q_a1a1a1"),
			"decision/dec_d1d1d1.md": dec("dec_d1d1d1", "accepted", "answers: [q_a1a1a1]"),
			"decision/dec_d2d2d2.md": dec("dec_d2d2d2", "accepted", "answers: [q_a1a1a1]"),
		}, "only one record in force should"},
		{"one accepted, one proposed", map[string]string{
			"question/q_a1a1a1.md":   q("q_a1a1a1"),
			"decision/dec_d1d1d1.md": dec("dec_d1d1d1", "accepted", "answers: [q_a1a1a1]"),
			"decision/dec_d2d2d2.md": dec("dec_d2d2d2", "proposed", "answers: [q_a1a1a1]"),
		}, ""},
		{"supersedes an accepted decision", map[string]string{
			"decision/dec_d1d1d1.md": dec("dec_d1d1d1", "accepted"),
			"decision/dec_d2d2d2.md": dec("dec_d2d2d2", "accepted", "supersedes: [dec_d1d1d1]"),
		}, "dec_d1d1d1, which is accepted; it should be superseded"},
		{"a proposed decision supersedes an accepted one", map[string]string{
			"decision/dec_d1d1d1.md": dec("dec_d1d1d1", "accepted"),
			"decision/dec_d2d2d2.md": dec("dec_d2d2d2", "proposed", "supersedes: [dec_d1d1d1]"),
		}, ""},
		{"supersedes a superseded decision", map[string]string{
			"decision/dec_d1d1d1.md": dec("dec_d1d1d1", "superseded"),
			"decision/dec_d2d2d2.md": dec("dec_d2d2d2", "accepted", "supersedes: [dec_d1d1d1]"),
		}, ""},
		{"two plans in force from one task", map[string]string{
			"task/task_t1t1t1.md": rec("task_t1t1t1", "T", "status: accepted"),
			"plan/plan_p1p1p1.md": rec("plan_p1p1p1", "P", "status: accepted", "derived_from: [task_t1t1t1]"),
			"plan/plan_p2p2p2.md": rec("plan_p2p2p2", "P", "status: proposed", "derived_from: [task_t1t1t1]"),
		}, "only one record in force should"},
		{"one plan rejected", map[string]string{
			"task/task_t1t1t1.md": rec("task_t1t1t1", "T", "status: accepted"),
			"plan/plan_p1p1p1.md": rec("plan_p1p1p1", "P", "status: accepted", "derived_from: [task_t1t1t1]"),
			"plan/plan_p2p2p2.md": rec("plan_p2p2p2", "P", "status: rejected", "derived_from: [task_t1t1t1]"),
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantWarning(t, c.name, warnings(t, c.records), c.want) })
	}
}

// A question has no status: what will seal it once written down is its
// answer, and the warning says so.
func TestQuestionPendingSealNamesItsAnswer(t *testing.T) {
	_, got := run(t, testws.New(t, map[string]string{
		"question/q_a1a1a1.md":   rec("q_a1a1a1", "Which?", "part_of: []"),
		"decision/dec_d1d1d1.md": rec("dec_d1d1d1", "Pick", "status: accepted", "answers: [q_a1a1a1]"),
	}).Root)
	if !strings.Contains(got, "its answer will seal it once it is") || strings.Contains(got, "its status (settled)") {
		t.Errorf("diagnostics:\n%s", got)
	}
}

// A step has no status: what will seal it once written down is its plan
// being accepted, and the warning says so.
func TestStepPendingSealNamesItsPlan(t *testing.T) {
	_, got := run(t, testws.New(t, map[string]string{
		"plan/plan_a1a1a1.md": rec("plan_a1a1a1", "Plan", "status: accepted"),
		"step/step_s1s1s1.md": rec("step_s1s1s1", "Step", "part_of: plan_a1a1a1"),
	}).Root)
	if !strings.Contains(got, "its plan plan_a1a1a1 being accepted will seal it once it is") {
		t.Errorf("diagnostics:\n%s", got)
	}
}

// An observed_at with a time but no offset warns, since it is read as UTC; a
// date alone, or a time with Z or an offset, doesn't.
func TestTimeWithoutOffsetWarns(t *testing.T) {
	ev := func(observed string) map[string]string {
		return map[string]string{
			"evidence/ev_e1e1e1.md": rec("ev_e1e1e1", "E", "observed_at: "+observed, "from: []"),
		}
	}
	wantWarning(t, "no offset", warnings(t, ev("2026-11-28T13:19")), "has a time but no offset")
	for _, observed := range []string{"2026-11-28", "2026-11-28T13:19Z", "2026-11-28T13:19:00-06:00"} {
		wantWarning(t, observed, warnings(t, ev(observed)), "")
	}
}

// A type that tracks by another edge and keeps its progress in another field
// has the promoted rule read those, not the shipped task's names.
func TestTrackedRuleReadsTheTypesOwnProgressFieldAndTrackingEdge(t *testing.T) {
	task, err := coretypes.Registry().Find("task")
	if err != nil {
		t.Fatal(err)
	}
	oldTracked, oldProgress := task.TrackedBy, task.Progress
	t.Cleanup(func() { task.TrackedBy, task.Progress = oldTracked, oldProgress })
	task.TrackedBy = "blocked_by"
	task.Progress = &registry.ProgressSpec{Field: "status", Done: []string{"done"}}

	_, got := run(t, testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": "---\nid: art_a1a1a1\ntitle: A page\nkind: page\nurl: https://example.com/page\ncreated: 2026-11-22\n---\n",
		"task/task_9w4hzd.md":    "---\nid: task_9w4hzd\ntitle: Tracked\nstatus: accepted\nblocked_by: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nPromoted.\n",
	}).Root)
	for _, want := range []string{"remove `status`, since the issue holds its state", "`blocked_by[0]` must lead to an artifact of kind `issue`, not `page`"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "`progress`") || strings.Contains(got, "tracked_in") {
		t.Errorf("names the shipped type's field or edge:\n%s", got)
	}
}

// The bill-of-materials rules read their names from the registry: with every
// key renamed, two chosen entries still warn, and so does a pick of the wrong type.
func TestShoppingRowWarningsUseTheRegistrysNames(t *testing.T) {
	reg := testws.RenamedRegistry(t)
	w := testws.New(t, map[string]string{
		"widget/part_a1a1a1.md": rec("part_a1a1a1", "Octal buffer", "manufacturer: \"\"", "part_number: \"\"", "supply: active", "datasheets: []"),
		"finding/fnd_f1f1f1.md": rec("fnd_f1f1f1", "A note about fuses"),
		"shopping-row/bom_a1a1a1.md": rec("bom_a1a1a1", "Level shifter", "status: need", "count: 2", "part_of: []", "serves: []",
			"options_list:",
			"  - {id: c1, title: Fits, pick: part_a1a1a1, status: chosen}",
			"  - {id: c2, title: Also fits, pick: part_a1a1a1, status: candidate}",
			"  - {id: c3, title: Fits too, pick: fnd_f1f1f1, status: chosen}"),
	})
	res, err := Run(w.Root, reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if errs, _ := res.Diagnostics.Count(); errs != 0 {
		t.Fatalf("errors:\n%s", lines(res.Diagnostics))
	}
	got := lines(res.Diagnostics)
	wantWarning(t, "two chosen", got, "`options_list` has 2 entries with status chosen (c1, c3); keep at most one")
	wantWarning(t, "wrong pick", got, "`options_list[2].pick` points at `fnd_f1f1f1`, which is of type finding; it should point at widget")
}
