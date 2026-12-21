package pinning

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
	"github.com/andycondon/loremason/internal/textdiff"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const statusBody = "\n## Intent\n\nSay it.\n\n## Value\n\nWorth it.\n\n## Scope\n\nAll.\n\n## Acceptance criteria\n\n- Done.\n"

func statusTask(id, status, extra string) string {
	return fmt.Sprintf("---\nid: %s\ntitle: Task %s\nstatus: %s\n%screated: 2026-11-22\n---\n%s", id, id, status, extra, statusBody)
}

func statusDecision(id, status, extra, body string) string {
	return fmt.Sprintf("---\nid: %s\ntitle: Decision %s\nstatus: %s\n%screated: 2026-11-22\n---\n\n%s\n", id, id, status, extra, body)
}

// judgeFrom is the judge cmd/mason builds: prepare the plan, then ask what
// writing it would add to what validate reported before.
func judgeFrom(t *testing.T, w *testws.Workspace, before *check.Result) Judge {
	t.Helper()
	return func(p *Plan) (diag.List, []string, error) {
		pr, err := Prepare(w.Root, p)
		if err != nil {
			return nil, nil, err
		}
		d, err := check.Added(w.Root, coretypes.Registry(), nil, before, pr.Overlay())
		if err != nil {
			return nil, nil, err
		}
		return d.Added, d.Changed, nil
	}
}

func setStatus(t *testing.T, w *testws.Workspace, names []string, to string) *StatusPlan {
	t.Helper()
	res := checked(t, w)
	sp, err := SetStatus(res.Graph, names, to, Trail{"s1", "ann"}, coretypes.Registry().StatusSetTypes(), res.Broken(), judgeFrom(t, w, res))
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

func results(sp *StatusPlan) []ResultKind {
	var rs []ResultKind
	for _, o := range sp.Outcomes {
		rs = append(rs, o.Result)
	}
	return rs
}

func wantResults(t *testing.T, sp *StatusPlan, want ...ResultKind) {
	t.Helper()
	got := results(sp)
	if len(got) != len(want) {
		t.Fatalf("results = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("results = %v, want %v (%s)", got, want, sp.Reason(sp.Outcomes[i]))
		}
	}
}

func TestSetStatusOutline(t *testing.T) {
	rows := []struct {
		rec, id, from, to string
	}{
		{"task", "task_aaaaa1", "proposed", "accepted"},
		{"task", "task_aaaaa2", "proposed", "rejected"},
		{"decision", "dec_aaaaa3", "proposed", "leaning"},
		{"task", "task_aaaaa4", "accepted", "proposed"},
	}
	for _, r := range rows {
		t.Run(r.id+" "+r.from+" to "+r.to, func(t *testing.T) {
			text := statusTask(r.id, r.from, "")
			if r.rec == "decision" {
				text = statusDecision(r.id, r.from, "", "Body.")
			}
			w := testws.New(t, map[string]string{r.rec + "/" + r.id + ".md": text})
			sync(t, w)
			sp := setStatus(t, w, []string{r.id}, r.to)
			wantResults(t, sp, Changed)
			if err := Apply(w.Root, sp.Plan); err != nil {
				t.Fatal(err)
			}
			n := w.Node(r.id)
			if n.Status() != r.to {
				t.Errorf("status = %q", n.Status())
			}
			s, ok := n.StatusSet()
			if !ok || s != (graph.StatusSet{Status: r.to, Session: "s1", Actor: "ann"}) {
				t.Errorf("StatusSet = %+v, %v", s, ok)
			}
			if got := problems(t, w); got != "" {
				t.Errorf("problems:\n%s", got)
			}
			if len(sp.Actions) != 1 || !strings.HasSuffix(sp.Actions[0].What, "status "+r.from+" -> "+r.to) {
				t.Errorf("actions = %v", sp.Actions)
			}
		})
	}
}

func TestSetStatusSeveralRecords(t *testing.T) {
	w := testws.New(t, map[string]string{
		"task/task_aaaaa1.md": statusTask("task_aaaaa1", "proposed", ""),
		"task/task_aaaaa2.md": statusTask("task_aaaaa2", "proposed", ""),
		"task/task_aaaaa3.md": statusTask("task_aaaaa3", "proposed", ""),
	})
	sp := setStatus(t, w, []string{"task_aaaaa1", "task_aaaaa2", "task_aaaaa3"}, "accepted")
	wantResults(t, sp, Changed, Changed, Changed)
	if err := Apply(w.Root, sp.Plan); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"task_aaaaa1", "task_aaaaa2", "task_aaaaa3"} {
		if got := w.Node(id).Status(); got != "accepted" {
			t.Errorf("%s status = %q", id, got)
		}
	}
}

// fakeJudge adds an error to one file when keep(plan) says so.
func fakeJudge(path string, when func(*Plan) bool) Judge {
	return func(p *Plan) (diag.List, []string, error) {
		var l diag.List
		if when(p) {
			l.Errorf(diag.Pos{Path: path, Line: 4}, "fake trouble")
		}
		return l, nil, nil
	}
}

func twoTasks(t *testing.T) (*testws.Workspace, *check.Result) {
	w := testws.New(t, map[string]string{
		"task/task_aaaaa1.md":   statusTask("task_aaaaa1", "proposed", ""),
		"task/task_aaaaa2.md":   statusTask("task_aaaaa2", "proposed", ""),
		"finding/fnd_bbbbbb.md": "---\nid: fnd_bbbbbb\ntitle: F\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	return w, checked(t, w)
}

func TestSetStatusJudgesTheBatchTogether(t *testing.T) {
	w, res := twoTasks(t)
	// Trouble only when exactly one of the two is planned.
	j := fakeJudge("finding/fnd_bbbbbb.md", func(p *Plan) bool { return len(p.edits) == 1 })
	sp, err := SetStatus(res.Graph, []string{"task_aaaaa1", "task_aaaaa2"}, "accepted", Trail{"s1", "ann"}, coretypes.Registry().StatusSetTypes(), res.Broken(), j)
	if err != nil {
		t.Fatal(err)
	}
	wantResults(t, sp, Changed, Changed)
	if len(sp.edits) != 2 {
		t.Errorf("edits = %d", len(sp.edits))
	}
	_ = w
}

func TestSetStatusBreaksTogetherWhenNeitherBreaksAlone(t *testing.T) {
	_, res := twoTasks(t)
	j := fakeJudge("finding/fnd_bbbbbb.md", func(p *Plan) bool { return len(p.edits) == 2 })
	sp, err := SetStatus(res.Graph, []string{"task_aaaaa1", "task_aaaaa2"}, "accepted", Trail{"s1", "ann"}, coretypes.Registry().StatusSetTypes(), res.Broken(), j)
	if err != nil {
		t.Fatal(err)
	}
	wantResults(t, sp, WouldBreak, WouldBreak)
	for _, o := range sp.Outcomes {
		if len(o.At) != 1 || o.At[0].Msg != "fake trouble" {
			t.Errorf("At = %v", o.At)
		}
		if r := sp.Reason(o); !strings.Contains(r, "finding/fnd_bbbbbb.md:4: fake trouble; if that record was edited since the last sync, run `mason sync`, then this again") {
			t.Errorf("reason = %q", r)
		}
	}
	if !sp.Empty() || len(sp.edits) != 0 {
		t.Errorf("plan not empty: %v", sp.Actions)
	}
}

func TestSetStatusBreaksOnlyTheRecordThatAddsTheError(t *testing.T) {
	_, res := twoTasks(t)
	x := res.Graph.Node("task_aaaaa1").File
	j := fakeJudge("finding/fnd_bbbbbb.md", func(p *Plan) bool { _, ok := p.edits[x]; return ok })
	sp, err := SetStatus(res.Graph, []string{"task_aaaaa1", "task_aaaaa2"}, "accepted", Trail{"s1", "ann"}, coretypes.Registry().StatusSetTypes(), res.Broken(), j)
	if err != nil {
		t.Fatal(err)
	}
	wantResults(t, sp, WouldBreak, Changed)
	if len(sp.edits) != 1 || sp.edits[x] != nil {
		t.Errorf("plan should hold only the second task: %v", sp.Actions)
	}
}

func TestSetStatusChangedMeanwhile(t *testing.T) {
	_, res := twoTasks(t)
	names := []string{"task_aaaaa1", "task_aaaaa2"}
	x := res.Graph.Node("task_aaaaa1").File
	cases := map[string]Judge{
		"changed paths in a round": func(*Plan) (diag.List, []string, error) { return nil, []string{"finding/fnd_bbbbbb.md"}, nil },
		"ChangedError in a round": func(*Plan) (diag.List, []string, error) {
			return nil, nil, &ChangedError{Paths: []string{"task/task_aaaaa1.md"}}
		},
		"changed paths alone": func(p *Plan) (diag.List, []string, error) {
			if len(p.edits) == 2 {
				var l diag.List
				l.Errorf(diag.Pos{Path: "finding/fnd_bbbbbb.md", Line: 1}, "x")
				return l, nil, nil
			}
			return nil, []string{"finding/fnd_bbbbbb.md"}, nil
		},
		"ChangedError alone": func(p *Plan) (diag.List, []string, error) {
			if len(p.edits) == 2 {
				var l diag.List
				l.Errorf(diag.Pos{Path: "finding/fnd_bbbbbb.md", Line: 1}, "x")
				return l, nil, nil
			}
			return nil, nil, fmt.Errorf("wrapped: %w", &ChangedError{})
		},
	}
	for name, j := range cases {
		t.Run(name, func(t *testing.T) {
			sp, err := SetStatus(res.Graph, names, "accepted", Trail{"s1", "ann"}, coretypes.Registry().StatusSetTypes(), res.Broken(), j)
			if err != nil {
				t.Fatal(err)
			}
			wantResults(t, sp, ChangedMeanwhile, ChangedMeanwhile)
			if !sp.Empty() || sp.edits[x] != nil {
				t.Errorf("plan not empty")
			}
			if sp.Reason(sp.Outcomes[0]) != "changed while the command ran; run it again" {
				t.Errorf("reason = %q", sp.Reason(sp.Outcomes[0]))
			}
		})
	}
	t.Run("other judge error", func(t *testing.T) {
		boom := errors.New("boom")
		_, err := SetStatus(res.Graph, names, "accepted", Trail{"s1", "ann"}, coretypes.Registry().StatusSetTypes(), res.Broken(), func(*Plan) (diag.List, []string, error) { return nil, nil, boom })
		if err != boom {
			t.Errorf("err = %v", err)
		}
	})
}

func TestSetStatusHeldIsRefusedBySchema(t *testing.T) {
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": statusTask("task_aaaaa1", "proposed", "")})
	before := w.Read("task/task_aaaaa1.md")
	sp := setStatus(t, w, []string{"task_aaaaa1"}, "held")
	wantResults(t, sp, WouldBreak)
	if r := sp.Reason(sp.Outcomes[0]); !strings.HasPrefix(r, "setting this task to held would give: `status` is `held`; it must be one of") {
		t.Errorf("reason = %q", r)
	}
	if strings.Contains(sp.Reason(sp.Outcomes[0]), "mason sync") {
		t.Errorf("suffix on an own-file error: %q", sp.Reason(sp.Outcomes[0]))
	}
	if !sp.Empty() || w.Read("task/task_aaaaa1.md") != before {
		t.Error("something would be written")
	}
}

func TestSetStatusNames(t *testing.T) {
	w := testws.New(t, map[string]string{
		"task/task_aaaaa1.md":   statusTask("task_aaaaa1", "proposed", "aliases: [first]\n"),
		"task/task_aaaaa2.md":   statusTask("task_aaaaa2", "proposed", ""),
		"task/task_aaaaa3.md":   statusTask("task_aaaaa3", "accepted", "status_set: {status: accepted, session: old, actor: ann}\n"),
		"finding/fnd_bbbbbb.md": "---\nid: fnd_bbbbbb\ntitle: F\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	sync(t, w)
	before3 := w.Read("task/task_aaaaa3.md")
	sp := setStatus(t, w, []string{"task_aaaaa1", "task_nope11", "task_aaaaa2@r2", "fnd_bbbbbb", "task_aaaaa3", "first", "task_aaaaa1", "task_aaaaa2"}, "accepted")
	wantResults(t, sp, Changed, NotFound, NamesRevision, NotCovered, Already, Changed)
	if !strings.Contains(sp.Reason(sp.Outcomes[1]), "no record is called `task_nope11`") {
		t.Errorf("reason = %q", sp.Reason(sp.Outcomes[1]))
	}
	if got := sp.Reason(sp.Outcomes[2]); got != "`task_aaaaa2@r2` names a revision; name the record, `task_aaaaa2`" {
		t.Errorf("reason = %q", got)
	}
	if got := sp.Reason(sp.Outcomes[3]); got != "`fnd_bbbbbb` is a finding; mason status sets only these types: decision, idea, initiative, plan, prd, requirement, task" {
		t.Errorf("reason = %q", got)
	}
	if sp.Outcomes[4].From != "accepted" || sp.Outcomes[4].To != "accepted" {
		t.Errorf("outcome = %+v", sp.Outcomes[4])
	}
	if len(sp.edits) != 2 {
		t.Errorf("edits = %d, want 2", len(sp.edits))
	}
	if err := Apply(w.Root, sp.Plan); err != nil {
		t.Fatal(err)
	}
	if w.Read("task/task_aaaaa3.md") != before3 {
		t.Error("already-accepted file changed")
	}
}

func TestSetStatusAlreadyWritesNothing(t *testing.T) {
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": statusTask("task_aaaaa1", "accepted", "status_set: {status: accepted, session: old, actor: ann}\n")})
	sp := setStatus(t, w, []string{"task_aaaaa1"}, "accepted")
	wantResults(t, sp, Already)
	if !sp.Empty() || len(sp.edits) != 0 {
		t.Error("plan not empty")
	}
}

func TestSetStatusSetsAgainWhenTheActorDiffers(t *testing.T) {
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": statusTask("task_aaaaa1", "accepted", "status_set: {status: accepted, session: s0, actor: run:r1}\n")})
	setWith := func(trail Trail) *StatusPlan {
		res := checked(t, w)
		sp, err := SetStatus(res.Graph, []string{"task_aaaaa1"}, "accepted", trail, coretypes.Registry().StatusSetTypes(), res.Broken(), judgeFrom(t, w, res))
		if err != nil {
			t.Fatal(err)
		}
		return sp
	}
	same := setWith(Trail{"s2", "run:r1"})
	wantResults(t, same, Already)
	if !same.Empty() {
		t.Error("same actor: plan not empty")
	}
	person := setWith(Trail{"s2", ""})
	wantResults(t, person, Changed)
	if err := Apply(w.Root, person.Plan); err != nil {
		t.Fatal(err)
	}
	res := checked(t, w)
	n, _ := res.Graph.Lookup("task_aaaaa1")
	if s, _ := n.StatusSet(); s.Actor != "" || s.Session != "s2" {
		t.Errorf("trail = %+v, want no actor in s2", s)
	}
	wantResults(t, setWith(Trail{"s2", ""}), Already)
}

func TestSetStatusHasErrors(t *testing.T) {
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": strings.Replace(statusTask("task_aaaaa1", "proposed", ""), "created: 2026-11-22\n", "created: 2026-11-22\nbogus: [\n", 1)})
	res := checked(t, w)
	if !res.Broken()["graph/task/task_aaaaa1.md"] {
		t.Fatalf("not broken:\n%s", problems(t, w))
	}
	sp := setStatus(t, w, []string{"task_aaaaa1"}, "accepted")
	wantResults(t, sp, HasErrors)
	if got := sp.Reason(sp.Outcomes[0]); got != "its file has errors; fix them first (see `mason validate`)" {
		t.Errorf("reason = %q", got)
	}
}

const questionText = "---\nid: q_aaaaa1\ntitle: Which way\nquestion: Which way?\ncreated: 2026-11-22\nrevisions: []\n---\n"

func TestSetStatusAcceptingSettlesAChangedQuestion(t *testing.T) {
	w := testws.New(t, map[string]string{
		"question/q_aaaaa1.md":   questionText,
		"decision/dec_aaaaa1.md": statusDecision("dec_aaaaa1", "proposed", "answers: q_aaaaa1\n", "Left."),
	})
	sync(t, w)
	if got := problems(t, w); got != "" {
		t.Fatal(got)
	}
	w.Edit("question/q_aaaaa1.md", "question: Which way?", "question: Which way now?")
	sp := setStatus(t, w, []string{"dec_aaaaa1"}, "accepted")
	wantResults(t, sp, WouldBreak)
	r := sp.Reason(sp.Outcomes[0])
	if !strings.Contains(r, "question/q_aaaaa1.md:") || !strings.HasSuffix(r, "; if that record was edited since the last sync, run `mason sync`, then this again") {
		t.Errorf("reason = %q", r)
	}
}

func TestSetStatusRefreshesAnEditedProposedDecision(t *testing.T) {
	w := testws.New(t, map[string]string{"decision/dec_aaaaa1.md": statusDecision("dec_aaaaa1", "proposed", "", "Left.")})
	sync(t, w)
	w.Edit("decision/dec_aaaaa1.md", "Left.", "Left, then right.")
	sp := setStatus(t, w, []string{"dec_aaaaa1"}, "accepted")
	wantResults(t, sp, Changed)
	if !sp.Outcomes[0].Refreshed {
		t.Error("not Refreshed")
	}
	if err := Apply(w.Root, sp.Plan); err != nil {
		t.Fatal(err)
	}
	if got := problems(t, w); got != "" {
		t.Errorf("problems:\n%s", got)
	}
}

func TestSetStatusKeepsTheStatusComment(t *testing.T) {
	text := strings.Replace(statusTask("task_aaaaa1", "proposed", ""), "status: proposed", "status: proposed # note", 1)
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": text})
	sp := setStatus(t, w, []string{"task_aaaaa1"}, "accepted")
	if err := Apply(w.Root, sp.Plan); err != nil {
		t.Fatal(err)
	}
	if got := w.Read("task/task_aaaaa1.md"); !strings.Contains(got, "status: accepted # note\n") {
		t.Errorf("comment lost:\n%s", got)
	}
}

func TestSetStatusOnAPromotedTaskChangesOnlyTheStatusLines(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_9w4hzd.md":    strings.Replace(promotedTask, "status: accepted", "status: proposed", 1),
	})
	w.Edit("task/task_9w4hzd.md", "\n## Intent\n\nAdded back.\n", "")
	w.Edit("task/task_9w4hzd.md", "progress: todo\n", "")
	sync(t, w)
	before := w.Read("task/task_9w4hzd.md")
	sp := setStatus(t, w, []string{"task_9w4hzd"}, "rejected")
	wantResults(t, sp, Changed)
	if err := Apply(w.Root, sp.Plan); err != nil {
		t.Fatal(err)
	}
	after := w.Read("task/task_9w4hzd.md")
	var changed []string
	for _, l := range strings.Split(textdiff.Diff(before, after), "\n") {
		if strings.HasPrefix(l, "+") || strings.HasPrefix(l, "-") {
			changed = append(changed, l)
		}
	}
	for _, l := range changed {
		if !strings.Contains(l, "status") {
			t.Errorf("unexpected change %q\n%s", l, strings.Join(changed, "\n"))
		}
	}
	if len(changed) != 3 {
		t.Errorf("changed lines = %v", changed)
	}
}

func TestSetStatusWritesTheTrailInTheTypesField(t *testing.T) {
	reg := coretypes.Registry()
	copied := *reg.Types["task"]
	copied.StatusSetField = "trail"
	_ = copied
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": statusTask("task_aaaaa1", "proposed", "")})
	res := checked(t, w)
	n := res.Graph.Node("task_aaaaa1")
	n.File.Type = &copied
	pass := func(*Plan) (diag.List, []string, error) { return nil, nil, nil }
	sp, err := SetStatus(res.Graph, []string{"task_aaaaa1"}, "accepted", Trail{"s1", "ann"}, coretypes.Registry().StatusSetTypes(), res.Broken(), pass)
	if err != nil {
		t.Fatal(err)
	}
	wantResults(t, sp, Changed)
	if err := Apply(w.Root, sp.Plan); err != nil {
		t.Fatal(err)
	}
	if got := w.Read("task/task_aaaaa1.md"); !strings.Contains(got, "trail: {status: accepted, session: s1, actor: ann}\n") {
		t.Errorf("no trail:\n%s", got)
	}
	copied.StatusSetField = ""
	sp, err = SetStatus(res.Graph, []string{"task_aaaaa1"}, "accepted", Trail{"s1", "ann"}, coretypes.Registry().StatusSetTypes(), res.Broken(), pass)
	if err != nil {
		t.Fatal(err)
	}
	wantResults(t, sp, NotCovered)
}

func TestSetStatusKeepsACommentAboveStatusOnce(t *testing.T) {
	text := strings.Replace(statusTask("task_aaaaa1", "proposed", ""), "status: proposed", "# why this status\nstatus: proposed", 1)
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": text})
	for _, to := range []string{"accepted", "rejected", "proposed", "accepted"} {
		sp := setStatus(t, w, []string{"task_aaaaa1"}, to)
		wantResults(t, sp, Changed)
		if err := Apply(w.Root, sp.Plan); err != nil {
			t.Fatal(err)
		}
	}
	got := w.Read("task/task_aaaaa1.md")
	if n := strings.Count(got, "# why this status\n"); n != 1 {
		t.Errorf("the comment appears %d times:\n%s", n, got)
	}
	if !strings.Contains(got, "# why this status\nstatus: accepted\n") {
		t.Errorf("comment not above the status:\n%s", got)
	}
}

func TestSetStatusNotCoveredReasonUsesTheRightArticle(t *testing.T) {
	w := testws.New(t, map[string]string{"actor/who_aaaaa1.md": "---\nid: who_aaaaa1\ntitle: A\nkind: person\ncreated: 2026-11-22\n---\n"})
	sp := setStatus(t, w, []string{"who_aaaaa1"}, "accepted")
	wantResults(t, sp, NotCovered)
	if got := sp.Reason(sp.Outcomes[0]); !strings.Contains(got, "is an actor;") {
		t.Errorf("reason = %q", got)
	}
}

func TestSetStatusTakesAMissingNameOnce(t *testing.T) {
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": statusTask("task_aaaaa1", "proposed", "")})
	sp := setStatus(t, w, []string{"task_nope11", "task_aaaaa1", "task_nope11"}, "accepted")
	wantResults(t, sp, NotFound, Changed)
}

func TestReasonListsTheTypesTheOutcomeCarries(t *testing.T) {
	w := testws.New(t, map[string]string{"finding/fnd_bbbbbb.md": "---\nid: fnd_bbbbbb\ntitle: F\ncreated: 2026-11-22\n---\n\nBody.\n"})
	sp := setStatus(t, w, []string{"fnd_bbbbbb"}, "accepted")
	sp.Covered = []string{"alpha", "beta"}
	if got := sp.Reason(sp.Outcomes[0]); !strings.HasSuffix(got, "only these types: alpha, beta") {
		t.Errorf("reason = %q", got)
	}
}

func TestSetStatusKeepsACommentBelowStatusOnce(t *testing.T) {
	text := strings.Replace(statusTask("task_aaaaa1", "proposed", ""), "status: proposed\n", "status: proposed\n# why this status\n\n", 1)
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": text})
	for _, to := range []string{"accepted", "rejected", "proposed", "accepted"} {
		sp := setStatus(t, w, []string{"task_aaaaa1"}, to)
		wantResults(t, sp, Changed)
		if err := Apply(w.Root, sp.Plan); err != nil {
			t.Fatal(err)
		}
	}
	got := w.Read("task/task_aaaaa1.md")
	if n := strings.Count(got, "# why this status\n"); n != 1 {
		t.Errorf("the comment appears %d times:\n%s", n, got)
	}
}

// ---- initiatives ----

func statusInitiative(id, status string) string {
	return fmt.Sprintf("---\nid: %s\ntitle: Initiative %s\nslug: search\nstatus: %s\npurpose: Find things.\ngoals: []\ncreated: 2026-11-22\n---\n\nBody.\n", id, id, status)
}

func TestSetStatusSetsAnInitiativesStatusWithATrail(t *testing.T) {
	w := testws.New(t, map[string]string{"initiative/ini_aaaaa1.md": statusInitiative("ini_aaaaa1", "active")})
	for _, to := range []string{"paused", "done", "active"} {
		sp := setStatus(t, w, []string{"ini_aaaaa1"}, to)
		require.Len(t, sp.Outcomes, 1)
		require.Equal(t, Changed, sp.Outcomes[0].Result, sp.Reason(sp.Outcomes[0]))
		require.NoError(t, Apply(w.Root, sp.Plan))

		got := w.Read("initiative/ini_aaaaa1.md")
		assert.Contains(t, got, "\nstatus: "+to+"\n")
		assert.Contains(t, got, "\nstatus_set: {status: "+to+", session: s1, actor: ann}\n")
		assert.Empty(t, problems(t, w))

		n, err := checked(t, w).Graph.Lookup("ini_aaaaa1")
		require.NoError(t, err)
		trail, ok := n.StatusSet()
		require.True(t, ok)
		assert.Equal(t, graph.StatusSet{Status: to, Session: "s1", Actor: "ann"}, trail)
	}
}

func TestSetStatusRefusesAStatusAnInitiativeDoesNotHave(t *testing.T) {
	w := testws.New(t, map[string]string{"initiative/ini_aaaaa1.md": statusInitiative("ini_aaaaa1", "active")})
	before := w.Read("initiative/ini_aaaaa1.md")
	sp := setStatus(t, w, []string{"ini_aaaaa1"}, "accepted")
	require.Len(t, sp.Outcomes, 1)
	assert.Equal(t, WouldBreak, sp.Outcomes[0].Result)
	assert.True(t, sp.Empty())
	assert.Equal(t, before, w.Read("initiative/ini_aaaaa1.md"))
}

// ---- plans ----

func statusPlan(id, status string) string {
	return fmt.Sprintf("---\nid: %s\ntitle: Plan %s\nstatus: %s\ncreated: 2026-11-22\n---\n\nSteps.\n", id, id, status)
}

func TestSetStatusSetsAPlansStatusWithATrail(t *testing.T) {
	w := testws.New(t, map[string]string{"plan/plan_aaaaa1.md": statusPlan("plan_aaaaa1", "proposed")})
	sp := setStatus(t, w, []string{"plan_aaaaa1"}, "accepted")
	require.Len(t, sp.Outcomes, 1)
	require.Equal(t, Changed, sp.Outcomes[0].Result, sp.Reason(sp.Outcomes[0]))
	require.NoError(t, Apply(w.Root, sp.Plan))

	got := w.Read("plan/plan_aaaaa1.md")
	assert.Contains(t, got, "\nstatus: accepted\n")
	assert.Contains(t, got, "\nstatus_set: {status: accepted, session: s1, actor: ann}\n")
	assert.Empty(t, problems(t, w))
}

// ---- progress ----

func setProgress(t *testing.T, w *testws.Workspace, names []string, to string) *StatusPlan {
	t.Helper()
	res := checked(t, w)
	sp, err := SetProgress(res.Graph, names, to, coretypes.Registry().ProgressTypes(), res.Broken(), judgeFrom(t, w, res))
	require.NoError(t, err)
	return sp
}

func TestSetProgressWritesTheFieldAndNothingElse(t *testing.T) {
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": statusTask("task_aaaaa1", "accepted", "progress: todo # keep\n")})
	for _, to := range []string{"in_progress", "blocked", "done", "todo"} {
		sp := setProgress(t, w, []string{"task_aaaaa1"}, to)
		require.Len(t, sp.Outcomes, 1)
		require.Equal(t, Changed, sp.Outcomes[0].Result, sp.Reason(sp.Outcomes[0]))
		require.NoError(t, Apply(w.Root, sp.Plan))

		got := w.Read("task/task_aaaaa1.md")
		assert.Contains(t, got, "\nprogress: "+to+" # keep\n")
		assert.NotContains(t, got, "status_set")
		assert.Empty(t, problems(t, w))
	}
}

func TestSetProgressAddsAMissingFieldAndKnowsTheDefault(t *testing.T) {
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": statusTask("task_aaaaa1", "accepted", "")})
	sp := setProgress(t, w, []string{"task_aaaaa1"}, "todo")
	wantResults(t, sp, Already)
	assert.True(t, sp.Empty())

	sp = setProgress(t, w, []string{"task_aaaaa1"}, "done")
	wantResults(t, sp, Changed)
	assert.Equal(t, "todo", sp.Outcomes[0].From)
	require.NoError(t, Apply(w.Root, sp.Plan))
	assert.Contains(t, w.Read("task/task_aaaaa1.md"), "\nprogress: done\n")
	assert.Empty(t, problems(t, w))
}

func TestSetProgressOpensNoRevision(t *testing.T) {
	w := testws.New(t, map[string]string{"task/task_aaaaa1.md": statusTask("task_aaaaa1", "accepted", "progress: todo\n")})
	before := checked(t, w)
	n, err := before.Graph.Lookup("task_aaaaa1")
	require.NoError(t, err)
	fp := n.Current().Rev

	sp := setProgress(t, w, []string{"task_aaaaa1"}, "done")
	require.NoError(t, Apply(w.Root, sp.Plan))
	n, err = checked(t, w).Graph.Lookup("task_aaaaa1")
	require.NoError(t, err)
	assert.Equal(t, fp, n.Current().Rev)
}

func TestSetProgressRefusesWhatItCannotSet(t *testing.T) {
	w := testws.New(t, map[string]string{
		"task/task_aaaaa1.md":    statusTask("task_aaaaa1", "accepted", "progress: todo\n"),
		"decision/dec_aaaaa1.md": statusDecision("dec_aaaaa1", "proposed", "", "Body."),
	})
	sp := setProgress(t, w, []string{"task_aaaaa1", "dec_aaaaa1", "task_zzzzz9"}, "finished")
	wantResults(t, sp, WouldBreak, NotCovered, NotFound)
	assert.Equal(t, "`dec_aaaaa1` is a decision; mason progress sets only these types: task", sp.Reason(sp.Outcomes[1]))
	assert.Contains(t, sp.Reason(sp.Outcomes[0]), "setting this task's progress to finished would give:")
	assert.True(t, sp.Empty())
}

func TestSetProgressLeavesAPromotedTaskToItsIssue(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_aaaaa1.md":    "---\nid: task_aaaaa1\ntitle: Task\nstatus: accepted\ntracked_in: [art_a1a1a1]\ncreated: 2026-11-22\n---\n\nPromoted to [o/r#1](https://github.com/o/r/issues/1).\n",
	})
	sp := setProgress(t, w, []string{"task_aaaaa1"}, "done")
	wantResults(t, sp, Promoted)
	assert.Equal(t, "it is promoted, so its progress lives in its issue; change it there", sp.Reason(sp.Outcomes[0]))
	assert.True(t, sp.Empty())
}
