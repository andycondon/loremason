package buildrun

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// Checker is what checking a wave or a task takes from outside the run.
type Checker struct {
	Git   Git
	Shell Shell
}

// ImplementerReport is what the implementer of a brief said when the plan
// didn't fit the code.
type ImplementerReport struct {
	Brief      BriefID `json:"brief"`
	PlanMisfit string  `json:"planMisfit"`
}

// wave returns the lowest wave among the task's remaining briefs, and the
// remaining briefs of it. There are none when nothing is left to build.
func (t *TaskState) wave() (int, []Brief) {
	var wave int
	var briefs []Brief
	for _, b := range t.Remaining() {
		switch {
		case briefs == nil || b.Wave < wave:
			wave, briefs = b.Wave, []Brief{b}
		case b.Wave == wave:
			briefs = append(briefs, b)
		}
	}
	return wave, briefs
}

// planned lists the briefs whose waves are built: a reviewed task's fixes,
// and otherwise its plan's briefs.
func (t *TaskState) planned() []Brief {
	switch {
	case t.Review != nil:
		return t.Review.Fixes
	case t.Plan != nil:
		return t.Plan.Briefs
	}
	return nil
}

// waveFiles lists the files of the briefs of a wave, built or not, but those
// of the brief except.
func (t *TaskState) waveFiles(wave int, except BriefID) []Path {
	var files []Path
	for _, b := range t.planned() {
		if b.Wave == wave && b.ID != except {
			files = append(files, cleaned(b.Files)...)
		}
	}
	return files
}

func (t *TaskState) triesOf(id BriefID) (tries int, planMisfit string) {
	for _, r := range t.Briefs {
		if r.Brief == id {
			return r.Tries, r.PlanMisfit
		}
	}
	return 0, ""
}

func cleaned(files []Path) []Path {
	out := make([]Path, len(files))
	for i, f := range files {
		out[i] = Path(path.Clean(string(f)))
	}
	return out
}

// briefLine is the line of a commit's message that says which brief it
// belongs to.
func briefLine(task RecordID, brief BriefID) string {
	return fmt.Sprintf("Brief: %s/%s", task, brief)
}

// commitsOf lists the commits of log that belong to a brief.
func commitsOf(log []LogEntry, task RecordID, brief BriefID) []Commit {
	want := briefLine(task, brief)
	var commits []Commit
	for _, e := range log {
		if slices.ContainsFunc(strings.Split(e.Message, "\n"), func(l string) bool { return strings.TrimSpace(l) == want }) {
			commits = append(commits, e.Commit)
		}
	}
	return commits
}

// waveCheck is one check of a wave under way.
type waveCheck struct {
	run   *Run
	with  Checker
	tools toolset.Product
	task  *TaskState
	wave  int
	// checkout is made when the first brief that has a commit is checked.
	checkout *checkout
}

// WaveTry names one check of a wave: the wave, and which try of its briefs
// this is, from 1.
type WaveTry struct {
	Wave, Try int
}

// CheckWave checks each remaining brief of the wave at.Wave that has fewer
// than at.Try tries, when that is the task's current wave, the lowest among
// its remaining briefs: a building task's plan briefs, or a reviewed task's
// fixes. It returns the result of every brief of the wave that has one, those
// kept from before included, so running it again changes nothing, also when
// an earlier run was cut off between two briefs. A brief passes when it has a
// commit and, on a checkout of the branch's head outside the run's worktree,
// its toolset's fixers, then format, build and static check (only those the
// toolset has are run), then its own test pass; a static check that only
// warns passes whatever it finds, which the result keeps as its warning. With
// no toolset for its files, only its own test is run. What a fixer changes in
// the brief's own files is committed for the brief. Each result is recorded
// and saved as soon as it is known. reports are the implementers' who said
// the plan doesn't fit.
func (r *Run) CheckWave(ctx context.Context, with Checker, tools toolset.Product, id RecordID, at WaveTry, reports []ImplementerReport) (*TaskState, []BriefResult, error) {
	t, err := r.Task(id)
	if err != nil {
		return nil, nil, err
	}
	if t.Status == Planned {
		return nil, nil, t.refuse("check a wave", "")
	}
	var of []Brief
	for _, b := range t.planned() {
		if b.Wave == at.Wave {
			of = append(of, b)
		}
	}
	if of == nil {
		return nil, nil, t.refuse("check a wave", fmt.Sprintf("it has no wave %d to build", at.Wave))
	}
	misfits := map[BriefID]string{}
	for _, report := range reports {
		if !slices.ContainsFunc(of, func(b Brief) bool { return b.ID == report.Brief }) {
			return nil, nil, t.refuse("check the wave", fmt.Sprintf("there is a report for brief %s, which isn't in wave %d", report.Brief, at.Wave))
		}
		misfits[report.Brief] = report.PlanMisfit
	}
	var due []Brief
	if wave, left := t.wave(); wave == at.Wave {
		for _, b := range left {
			if tries, _ := t.triesOf(b.ID); tries < at.Try {
				due = append(due, b)
			}
		}
	}
	if len(due) > 0 {
		if err := r.checkBriefs(ctx, with, tools, t, at.Wave, due, misfits); err != nil {
			return nil, nil, err
		}
	}
	results := []BriefResult{}
	for _, b := range of {
		if i := slices.IndexFunc(t.Briefs, func(have BriefResult) bool { return have.Brief == b.ID }); i >= 0 {
			results = append(results, t.Briefs[i])
		}
	}
	return t, results, nil
}

// checkBriefs checks briefs of the task's wave, recording and saving each
// result.
func (r *Run) checkBriefs(ctx context.Context, with Checker, tools toolset.Product, t *TaskState, wave int, briefs []Brief, misfits map[BriefID]string) error {
	id := t.Task
	head, err := r.head(with.Git)
	if err != nil {
		return err
	}
	from := t.workFrom()
	log, err := with.Git.Log(r.Worktree, from)
	if err != nil {
		return err
	}
	check := &waveCheck{run: r, with: with, tools: tools, task: t, wave: wave}
	defer func() {
		if check.checkout != nil {
			check.checkout.remove()
		}
	}()
	for _, b := range briefs {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("stopped while checking wave %d: %w", wave, err)
		}
		tries, misfit := t.triesOf(b.ID)
		result := BriefResult{Brief: b.ID, Tries: tries + 1, Commits: commitsOf(log, id, b.ID), PlanMisfit: misfit}
		if said := misfits[b.ID]; said != "" {
			result.PlanMisfit = said
		}
		if len(result.Commits) == 0 {
			result.Failure = fmt.Sprintf("it left no commit: none since %s has the line %q", from, briefLine(id, b.ID))
		} else {
			fixed, failure, warning, err := check.brief(ctx, head, b)
			if err != nil {
				return err
			}
			if fixed != "" {
				result.Commits = append(result.Commits, fixed)
			}
			result.Failure, result.Warning = failure, warning
		}
		result.Passed = result.Failure == ""
		if err := t.RecordBrief(result); err != nil {
			return err
		}
		if err := r.store().SaveTask(t); err != nil {
			return err
		}
	}
	return nil
}

// brief checks one brief. It returns the commit of what the fixers changed,
// "" when they changed nothing of the brief's, why the brief fails, ""
// when it passes, and what a check that only warns found, "" when it found
// nothing of the brief's. start is the branch's head when the wave's check began.
func (c *waveCheck) brief(ctx context.Context, start Commit, b Brief) (fixed Commit, failure, warning string, err error) {
	git := c.with.Git
	files := cleaned(b.Files)
	words := make([]string, len(files))
	for i, f := range files {
		words[i] = string(f)
	}
	use, covered, err := c.tools.Pick(words)
	if err != nil {
		return "", err.Error(), "", nil
	}
	if c.checkout == nil {
		co, err := c.run.newCheckout(git, start)
		if err != nil {
			return "", "", "", err
		}
		c.checkout = &co
	}
	co := *c.checkout
	// The branch's head has what earlier briefs' fixers committed.
	head, err := c.run.head(git)
	if err != nil {
		return "", "", "", err
	}
	if err := git.Detach(co.dir, head); err != nil {
		return "", "", "", err
	}
	var fixers, gates []toolset.Tool
	if covered {
		for _, tl := range use.Tools() {
			switch {
			case tl.Role == toolset.RoleFixer:
				fixers = append(fixers, tl)
			// The brief's own test stands in for the toolset's, and the symbol
			// table of the api step checks nothing.
			case tl.Role == toolset.RoleGate && tl.Name != "test" && tl.Name != "api":
				gates = append(gates, tl)
			}
		}
	}
	tracked, err := git.Files(co.product)
	if err != nil {
		return "", "", "", err
	}
	own := ownership{files: tracked, own: files, others: c.task.waveFiles(c.wave, b.ID)}
	// step runs one command of the toolset, and says how it failed where that
	// counts against the brief.
	step := func(tl toolset.Tool) (string, error) {
		out, err := c.with.Shell.run(ctx, co.product, Command(tl.Command))
		if ctx.Err() != nil {
			return "", fmt.Errorf("stopped while checking brief %s: %w", b.ID, ctx.Err())
		}
		if err != nil && own.blames(out) {
			return failureOf(tl.Name, out, err), nil
		}
		return "", nil
	}
	for _, tl := range fixers {
		if failure, err := step(tl); err != nil || failure != "" {
			return "", failure, "", err
		}
	}
	if len(fixers) > 0 {
		if fixed, err = c.commitFixes(co, b, files); err != nil {
			return "", "", "", err
		}
		// Only what was committed stays.
		if head, err = c.run.head(git); err != nil {
			return "", "", "", err
		}
		if err := git.Detach(co.dir, head); err != nil {
			return "", "", "", err
		}
	}
	for _, tl := range gates {
		found, err := step(tl)
		switch {
		case err != nil:
			return fixed, "", "", err
		case found == "":
		case tl.WarnOnly:
			warning = found
		default:
			return fixed, found, warning, nil
		}
	}
	out, err := c.with.Shell.run(ctx, co.product, b.Test)
	if ctx.Err() != nil {
		return "", "", "", fmt.Errorf("stopped while checking brief %s: %w", b.ID, ctx.Err())
	}
	if err != nil {
		return fixed, failureOf("test", out, err), warning, nil
	}
	if covered && use.Toolset.RanNoTest(out) {
		return fixed, failureOf("test", strings.TrimRight(out, "\n")+"\n"+noTestRan, nil), warning, nil
	}
	return fixed, "", warning, nil
}

// commitFixes commits, for the brief, what the fixers changed in its own
// files.
func (c *waveCheck) commitFixes(co checkout, b Brief, files []Path) (Commit, error) {
	changed, err := c.with.Git.Changed(co.dir)
	if err != nil {
		return "", err
	}
	prefix, err := c.with.Git.Prefix(c.run.ProductFolder)
	if err != nil {
		return "", err
	}
	var own []Path
	for _, f := range files {
		if at := Path(path.Join(string(prefix), string(f))); slices.Contains(changed, at) {
			own = append(own, at)
		}
	}
	if len(own) == 0 {
		return "", nil
	}
	return c.with.Git.CommitFiles(c.run.Worktree, co.dir, own, "Apply fixers\n\n"+briefLine(c.task.Task, b.ID)+"\n")
}
