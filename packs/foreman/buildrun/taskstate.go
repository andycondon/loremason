package buildrun

import (
	"fmt"
	"slices"
)

// refuse is the error of a transition the task's state doesn't allow: asked
// says what was asked, and why, when not empty, what stands in the way.
func (t *TaskState) refuse(asked, why string) error {
	if why == "" {
		return fmt.Errorf("%s is %s: it can't %s", t.Task, t.Status, asked)
	}
	return fmt.Errorf("%s is %s: it can't %s: %s", t.Task, t.Status, asked, why)
}

// BeginPlanning moves a waiting task to planning, with head the commit the
// planning starts from. It also gives that commit to a planning task that has
// none: one resumed with no plan.
func (t *TaskState) BeginPlanning(head Commit) error {
	if t.Status != Waiting && (t.Status != Planning || t.StartCommit != "") {
		return t.refuse("begin planning", "")
	}
	t.Status, t.StartCommit = Planning, head
	return nil
}

// SavePlan gives a planning task its reviewed plan and moves it to planned.
// A planned task whose check isn't done takes one too, which replaces its plan
// and does the check. It refuses a planning task with no start commit, one
// resumed with no plan that hasn't begun planning again: what has changed since
// would never be found. It refuses a plan with problems (Plan.Check, given the
// task's scenarios), and names each.
func (t *TaskState) SavePlan(p *Plan, scenarios []string) error {
	if t.Status != Planning && (t.Status != Planned || !t.checkDue()) {
		return t.refuse("save a plan", "")
	}
	if t.Status == Planning && t.StartCommit == "" {
		return t.refuse("save a plan", "its planning hasn't begun; run mason run begin-task first")
	}
	if problems := p.Check(scenarios); len(problems) > 0 {
		return t.refuse("save the plan", list(problems))
	}
	t.Status, t.Plan, t.Briefs = Planned, p, nil
	if t.Check != nil {
		t.Check.Done = true
	}
	return nil
}

// NeedCheck records that a planned task waits for a check of its plan before
// it is built: files, which the plan names, differ at head from where the last
// check left off. The task stays planned.
func (t *TaskState) NeedCheck(head Commit, files []Path) error {
	if t.Status != Planned {
		return t.refuse("need a check of its plan", "")
	}
	t.Check = &PlanCheck{From: t.checkFrom(), To: head, Files: files}
	return nil
}

// checkFrom is the commit the plan is current as of: where the last check that
// was done got to, or where planning began.
func (t *TaskState) checkFrom() Commit {
	switch {
	case t.Check == nil:
		return t.StartCommit
	case t.Check.Done:
		return t.Check.To
	}
	return t.Check.From
}

// checkDue reports whether a check of the plan was needed and isn't done.
func (t *TaskState) checkDue() bool { return t.Check != nil && !t.Check.Done }

// BeginBuilding moves a planned task to building, with head the commit its
// own work starts from. A check that isn't done is dropped: the caller has
// found that nothing the plan names differs any more.
func (t *TaskState) BeginBuilding(head Commit) error {
	if t.Status != Planned {
		return t.refuse("begin building", "")
	}
	if t.checkDue() {
		t.Check = nil
	}
	t.Status, t.BuildCommit = Building, head
	return nil
}

// workFrom is the commit the task's own work starts from: where its building
// began, or where its planning did in a state saved without that.
func (t *TaskState) workFrom() Commit {
	if t.BuildCommit != "" {
		return t.BuildCommit
	}
	return t.StartCommit
}

// RecordBrief records how a brief went: one of the plan's while building, or
// one of the code review's fixes while in review. A final result isn't
// replaced. A building task whose plan's briefs all have a final result moves
// to in_review.
func (t *TaskState) RecordBrief(r BriefResult) error {
	asked := fmt.Sprintf("record brief %s", r.Brief)
	var briefs []Brief
	switch {
	case t.Status == Building && t.Plan != nil:
		briefs = t.Plan.Briefs
	case t.Status == InReview && t.Review != nil:
		briefs = t.Review.Fixes
	default:
		return t.refuse(asked, "")
	}
	if !slices.ContainsFunc(briefs, func(b Brief) bool { return b.ID == r.Brief }) {
		return t.refuse(asked, "it has no such brief to build")
	}
	i := slices.IndexFunc(t.Briefs, func(have BriefResult) bool { return have.Brief == r.Brief })
	switch {
	case i < 0:
		t.Briefs = append(t.Briefs, r)
	case t.Briefs[i].Final():
		return t.refuse(asked, "the brief already has its final result")
	default:
		t.Briefs[i] = r
	}
	if !r.Passed && !slices.Contains(t.Retried, r.Brief) {
		t.Retried = append(t.Retried, r.Brief)
	}
	if t.Status == Building && t.allFinal(briefs) {
		t.Status = InReview
	}
	return nil
}

// RecordSuite records the last run of the full test suite on a task that is
// building or in review.
func (t *TaskState) RecordSuite(s SuiteResult) error {
	if t.Status != Building && t.Status != InReview {
		return t.refuse("record a test suite", "")
	}
	t.Suite = &s
	return nil
}

// RecordMutation records the mutation test of a task in review, once, and
// before its code review, which reads it.
func (t *TaskState) RecordMutation(m MutationResult) error {
	const asked = "record a mutation test"
	switch {
	case t.Status != InReview:
		return t.refuse(asked, "")
	case t.Mutation != nil:
		return t.refuse(asked, "it has one already")
	case t.Review != nil:
		return t.refuse(asked, "its code review is over")
	}
	t.Mutation = &m
	return nil
}

// SaveReview records the code review of a task in review, once. Its fix
// briefs are held to the rules of a plan's (Plan.Check), and may not reuse a
// plan brief's ID, since results are kept by ID.
func (t *TaskState) SaveReview(r CodeReview) error {
	if t.Status != InReview {
		return t.refuse("save a code review", "")
	}
	if t.Review != nil {
		return t.refuse("save a code review", "it has one already")
	}
	var taken []Brief
	if t.Plan != nil {
		taken = t.Plan.Briefs
	}
	if problems := append(briefProblems(r.Fixes, taken), itemProblems(r.Open)...); len(problems) > 0 {
		return t.refuse("save the code review", list(problems))
	}
	t.Review = &r
	return nil
}

// Finish moves a task in review to finished, when head, the branch's head
// commit, is where the work stands: the code review is saved, each of its fix
// briefs has a final result, and the last full test suite passed on head.
func (t *TaskState) Finish(head Commit) error {
	const asked = "finish"
	switch {
	case t.Status != InReview:
		return t.refuse(asked, "")
	case t.Review == nil:
		return t.refuse(asked, "its code review isn't saved")
	case !t.allFinal(t.Review.Fixes):
		return t.refuse(asked, "the code review's fixes aren't all built")
	case t.Suite == nil:
		return t.refuse(asked, "the full test suite hasn't run")
	case !t.Suite.Passed:
		why := "the last full test suite failed"
		if t.Suite.Failure != "" {
			why += ": " + t.Suite.Failure
		}
		return t.refuse(asked, why)
	case t.Suite.Commit != head:
		return t.refuse(asked, fmt.Sprintf("the full test suite passed on %s, and the branch is now at %s", t.Suite.Commit, head))
	}
	t.Status = Finished
	return nil
}

// Stop stops a task that is planning, planned, building or in review,
// recording why and the status it stopped in.
func (t *TaskState) Stop(reason StopReason, detail string) error {
	if t.Status != Planned && !t.underWay() {
		return t.refuse("stop", "")
	}
	if !slices.Contains(StopReasons, reason) {
		return t.refuse("stop", fmt.Sprintf("%q isn't a stop reason; give one of %s", reason, joined(StopReasons)))
	}
	t.Stopped, t.Status = &Halt{Reason: reason, During: t.Status, Detail: detail}, Stopped
	t.Stops++
	return nil
}

// Resume takes up a task again when its run is started again, from what it
// has kept. With no plan it goes back to planning with nothing else kept, its
// start commit cleared too: it is planned from the start. A task whose
// building hadn't begun stays planned, with its plan and its check: one that
// was planned, one stopped while it was, and one that was planning and has a
// plan, cut off while its plan was saved. A task that was building keeps the
// results of the briefs that passed, so the others, those that failed for good
// included, are built again; one that was in review keeps every final result
// of its plan's briefs. It goes to building when a plan brief is left and to
// in_review otherwise, with the code review, its fixes' results and the last
// test suite cleared. The mutation test is kept: a task gets one. A brief that
// is built again keeps the report that its plan didn't fit, as a result with
// no try, and the fixes' history goes with the review. A stopped task resumes
// by where it stopped. A waiting task has nothing to resume, and a finished one
// is never reopened.
func (t *TaskState) Resume() error {
	if t.Status == Waiting || t.Status == Finished {
		return t.refuse("resume", "")
	}
	was := t.Status
	if t.Stopped != nil {
		was = t.Stopped.During
	}
	// Open items are added as a task finishes or stops, so those here are of
	// the stop that is being taken up.
	t.Stopped, t.Review, t.Suite, t.OpenItems = nil, nil, nil, nil
	if t.Plan == nil {
		t.Status, t.Briefs, t.Retried = Planning, nil, nil
		t.StartCommit, t.Check = "", nil
		return nil
	}
	if was == Planned || was == Planning {
		t.Status, t.Briefs, t.Retried = Planned, nil, nil
		return nil
	}
	planned := func(id BriefID) bool {
		return slices.ContainsFunc(t.Plan.Briefs, func(b Brief) bool { return b.ID == id })
	}
	var kept []BriefResult
	for _, r := range t.Briefs {
		switch {
		case !planned(r.Brief):
		case r.Final() && (r.Passed || was != Building):
			kept = append(kept, r)
		case r.PlanMisfit != "":
			kept = append(kept, BriefResult{Brief: r.Brief, PlanMisfit: r.PlanMisfit})
		}
	}
	t.Briefs = kept
	t.Retried = slices.DeleteFunc(t.Retried, func(id BriefID) bool { return !planned(id) })
	t.Status = InReview
	if !t.allFinal(t.Plan.Briefs) {
		t.Status = Building
	}
	return nil
}

// underWay reports whether a pass over the task is under way: it is planning,
// building or in review. A planned task isn't: nothing works on it.
func (t *TaskState) underWay() bool {
	return t.Status == Planning || t.Status == Building || t.Status == InReview
}

// Remaining lists the briefs still to build: the plan's while planned or
// building, and
// the code review's fixes while in review, that have no final result.
func (t *TaskState) Remaining() []Brief {
	var briefs []Brief
	switch {
	case (t.Status == Planned || t.Status == Building) && t.Plan != nil:
		briefs = t.Plan.Briefs
	case t.Status == InReview && t.Review != nil:
		briefs = t.Review.Fixes
	}
	var left []Brief
	for _, b := range briefs {
		if !t.final(b.ID) {
			left = append(left, b)
		}
	}
	return left
}

func (t *TaskState) final(id BriefID) bool {
	return slices.ContainsFunc(t.Briefs, func(r BriefResult) bool { return r.Brief == id && r.Final() })
}

func (t *TaskState) allFinal(briefs []Brief) bool {
	return !slices.ContainsFunc(briefs, func(b Brief) bool { return !t.final(b.ID) })
}
