package pinning

import (
	"errors"
	"fmt"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/words"
)

// ResultKind is what became of one name.
type ResultKind int

const (
	Changed          ResultKind = iota // the status was set
	Already                            // already in the status, set by the same actor: no write, trail unchanged
	NotFound                           // no record by that name
	NamesRevision                      // a reference with a revision, such as task_x@r2
	NotCovered                         // a sub-record, or a type with no status_set_field
	HasErrors                          // its file has errors already (Result.Broken)
	WouldBreak                         // the change would add an error, to its file or another
	ChangedMeanwhile                   // a file changed on disk while the command ran
	TakesItsStatus                     // an in-force status on a record that takes its status from another (a requirement from its PRD)
	Promoted                           // for mason progress, a promoted task: its progress lives in its issue
)

// Outcome is one name given, and what became of it.
type Outcome struct {
	Name      string      // as given
	Node      *graph.Node // nil for NotFound and NamesRevision
	From      string      // the status the record read as (graph.Node.HeldStatus), such as its PRD's
	To        string
	Result    ResultKind
	Err       error     // for NotFound, Lookup's error, with its suggestion
	At        diag.List // for WouldBreak, the added errors
	Refreshed bool      // for Changed, the current revision's fingerprint was refreshed (refreshUnsealed)
	sets      string    // what was set, as the reasons name it: "" for the status, "progress" for the progress
	cmd       string    // the command that set it, as NotCovered names it
}

// Reason is the outcome in words for the command's line, made from Err or At
// (and the plan's Covered for NotCovered).
func (sp *StatusPlan) Reason(o Outcome) string { return o.reason(sp.Covered) }

func (o Outcome) reason(covered []string) string {
	switch o.Result {
	case NotFound:
		return o.Err.Error()
	case NamesRevision:
		ref, _ := graph.ParseRef(o.Name)
		return fmt.Sprintf("`%s` names a revision; name the record, `%s`", o.Name, ref.Name)
	case NotCovered:
		kind := o.Node.Kind.Name
		return fmt.Sprintf("`%s` is %s; %s sets only these types: %s",
			o.Node.ID, words.Article(kind), o.cmd, strings.Join(covered, ", "))
	case Promoted:
		return "it is promoted, so its progress lives in its issue; change it there"
	case HasErrors:
		return "its file has errors; fix them first (see `mason validate`)"
	case TakesItsStatus:
		return takesItsStatus(o.Node)
	case ChangedMeanwhile:
		return "changed while the command ran; run it again"
	case WouldBreak:
		own := o.Node.File.Path
		other := false
		var msgs []string
		for _, d := range o.At {
			if d.Path == own {
				msgs = append(msgs, d.Msg)
				continue
			}
			other = true
			msgs = append(msgs, fmt.Sprintf("%s:%d: %s", d.Path, d.Line, d.Msg))
		}
		what := o.Node.Type().Name
		if o.sets != "" {
			what += "'s " + o.sets
		}
		s := fmt.Sprintf("setting this %s to %s would give: %s", what, o.To, strings.Join(msgs, "; "))
		if other {
			s += "; if that record was edited since the last sync, run `mason sync`, then this again"
		}
		return s
	}
	return ""
}

// takesStatusFrom reports whether n, once in status to, would take its status
// from another record, or from its type's StatusFrom.Otherwise: to is in
// force for its type, and it has a record to take it from or an Otherwise.
// mason status leaves such a status to the record it comes from.
func takesStatusFrom(n *graph.Node, to string) bool {
	t := n.Type()
	from := t.StatusFrom
	if from == nil || t.IsClosed(to) || t.IsFallen(to) {
		return false
	}
	return len(n.StatusSources()) > 0 || from.Otherwise != ""
}

// takesItsStatus is TakesItsStatus's reason, in the words of a seal ("its
// prd prd_y is proposed"). A record whose own status is closed or fallen
// (rejected) holds it, and mason status won't put it back in force: that is
// a hand edit.
func takesItsStatus(n *graph.Node) string {
	t := n.Type()
	if own := n.Status(); t.IsClosed(own) || t.IsFallen(own) {
		return fmt.Sprintf("it is %s, which stands; putting it back in force is a hand edit", own)
	}
	if src := n.StatusSources(); len(src) > 0 {
		h := src[0]
		name := h.Type().Name
		return fmt.Sprintf("its %s %s is %s; set the %s's status instead", name, h.ID, h.HeldStatus().Status, name)
	}
	return fmt.Sprintf("it is %s, so it reads as %s until one takes it in", t.NoStatusHolder(), t.StatusFrom.Otherwise)
}

// StatusPlan is what SetStatus decided: the writes, and an outcome per name
// in the order given.
type StatusPlan struct {
	*Plan
	Outcomes []Outcome
	Covered  []string // the types mason status sets, as a NotCovered outcome's reason lists them
}

// Trail is who set a status: the session key and actor mason status ran
// under ("" when not named).
type Trail struct {
	Session, Actor string
}

// Judge returns what writing a plan would add to what validate reports, and
// the paths of files outside the plan that changed on disk since the graph
// was read. A *ChangedError from Prepare is returned as is.
type Judge func(*Plan) (added diag.List, changed []string, err error)

// SetStatus plans setting one status, to, on the records names give,
// writing the trail beside it. covered is the types that have a status set
// field (registry.StatusSetTypes), for the NotCovered reason. It checks each
// name in this order: a name that carries a revision (task_x@r2) is
// NamesRevision, as Result.About refuses one; a name Lookup can't find is
// NotFound; a sub-record or a type with no status_set_field is NotCovered; a
// status in force on a record that would take its status from another, or
// from its type's StatusFrom.Otherwise, is TakesItsStatus (a requirement
// under a PRD can only be rejected, deprecated or superseded on its own); a
// file in broken is HasErrors; a record already in to whose trail in force
// names the same actor (none, when trail.Actor is empty) is Already; one in
// to whose trail names another actor is Changed, and its trail is rewritten
// with the given session and actor. Names that lead to one node are taken
// once, at the first, and so is a name with no record.
//
// The rest are judged as one batch, in rounds. The plan sets them all, and
// judge says what it adds. Then, in order:
//   - judge names changed files, or returns a *ChangedError, in a round
//     or in a judge-alone run below: every record left is
//     ChangedMeanwhile, and judging stops;
//   - no added error (any severity but Warning): judging stops;
//   - added errors in the batch's own files: each of those records is
//     WouldBreak with its errors, and the next round judges the rest;
//   - added errors only in other files (accepting a decision settles a
//     question whose wording changed since sync, which seals it): each
//     record left is judged alone once; each that adds an error alone is
//     WouldBreak with that error and its path, and the next round judges
//     the rest. If none does alone, the batch does together, and every
//     record left is WouldBreak with those errors.
//
// A status the type doesn't have is refused this way, by the schema's
// error. Only errors refuse; warnings are left for after sync.
func SetStatus(g *graph.Graph, names []string, to string, trail Trail, covered []string, broken Broken, judge Judge) (*StatusPlan, error) {
	return setField(g, names, to, covered, judge, fieldSetter{
		cmd: "mason status",
		classify: func(n *graph.Node) (string, ResultKind) {
			from := n.HeldStatus().Status
			switch {
			case n.IsSubrecord() || n.Type().StatusSetField == "":
				return from, NotCovered
			case takesStatusFrom(n, to):
				return from, TakesItsStatus
			case broken[n.File.Path]:
				return from, HasErrors
			case n.Status() == to && sameActor(n, trail.Actor):
				return from, Already
			}
			return from, Changed
		},
		write: func(p *Plan, n *graph.Node, from string) bool {
			p.setStatus(n, graph.StatusSet{Status: to, Session: trail.Session, Actor: trail.Actor})
			refreshed := p.refreshUnsealed(n.File)
			p.say(n.File, "status %s -> %s", from, to)
			return refreshed
		},
	})
}

// sameActor reports whether the actor of n's trail in force, or "" when it
// has none, is actor.
func sameActor(n *graph.Node, actor string) bool {
	s, _ := n.StatusSet()
	return s.Actor == actor
}

// fieldSetter is what differs between setting a status and setting a
// progress: how a record is classed (Changed means it is to be set), and how
// one is written, which returns whether it refreshed a fingerprint.
type fieldSetter struct {
	cmd      string // the command, for NotCovered's reason
	sets     string // what it sets, for WouldBreak's reason; "" for the status
	classify func(n *graph.Node) (from string, r ResultKind)
	write    func(p *Plan, n *graph.Node, from string) (refreshed bool)
}

// setField is SetStatus's work, shared with SetProgress: the names, the
// batch judged in rounds, and the plan.
func setField(g *graph.Graph, names []string, to string, covered []string, judge Judge, set fieldSetter) (*StatusPlan, error) {
	var outs []Outcome
	taken := map[*graph.Node]bool{}
	missing := map[string]bool{} // names Lookup couldn't find
	var left []int               // indexes into outs of the records still to set
	for _, name := range names {
		o := Outcome{Name: name, To: to, sets: set.sets, cmd: set.cmd}
		ref, err := graph.ParseRef(name)
		switch {
		case err == nil && ref.Rev != 0:
			o.Result = NamesRevision
			outs = append(outs, o)
			continue
		case err != nil:
			o.Result, o.Err = NotFound, err
			outs = append(outs, o)
			continue
		}
		n, err := g.Lookup(name)
		if err != nil {
			if !missing[name] {
				missing[name] = true
				o.Result, o.Err = NotFound, err
				outs = append(outs, o)
			}
			continue
		}
		if taken[n] {
			continue
		}
		taken[n] = true
		o.Node = n
		var r ResultKind
		o.From, r = set.classify(n)
		if r == Changed {
			left = append(left, len(outs))
		} else {
			o.Result = r
		}
		outs = append(outs, o)
	}

	planFor := func(idx []int) (*Plan, []bool) {
		p := newPlan()
		refreshed := make([]bool, len(idx))
		for i, k := range idx {
			n := outs[k].Node
			refreshed[i] = set.write(p, n, outs[k].From)
		}
		return p, refreshed
	}
	// errorsOf leaves out warnings, and errors sync repairs (a list a
	// status change puts out of date), since mason status syncs after.
	errorsOf := func(l diag.List) diag.List {
		var errs diag.List
		for _, d := range l {
			if d.Severity != diag.Warning && d.Severity != diag.Fixable {
				errs = append(errs, d)
			}
		}
		return errs
	}
	// judged runs the judge; stale is true when files changed meanwhile.
	judged := func(idx []int) (errs diag.List, stale bool, err error) {
		p, _ := planFor(idx)
		added, changed, err := judge(p)
		var ce *ChangedError
		switch {
		case errors.As(err, &ce):
			return nil, true, nil
		case err != nil:
			return nil, false, err
		case len(changed) > 0:
			return nil, true, nil
		}
		return errorsOf(added), false, nil
	}
	mark := func(idx []int, r ResultKind, at func(k int) diag.List) {
		for _, k := range idx {
			outs[k].Result = r
			if at != nil {
				outs[k].At = at(k)
			}
		}
	}

	for len(left) > 0 {
		errs, stale, err := judged(left)
		if err != nil {
			return nil, err
		}
		if stale {
			mark(left, ChangedMeanwhile, nil)
			left = nil
			break
		}
		if len(errs) == 0 {
			break
		}
		own := func(k int) diag.List {
			var at diag.List
			for _, d := range errs {
				if d.Path == outs[k].Node.File.Path {
					at = append(at, d)
				}
			}
			return at
		}
		var broke, rest []int
		for _, k := range left {
			if len(own(k)) > 0 {
				broke = append(broke, k)
			} else {
				rest = append(rest, k)
			}
		}
		if len(broke) > 0 {
			mark(broke, WouldBreak, own)
			left = rest
			continue
		}
		// Errors only in other files: judge each record alone.
		alone := map[int]diag.List{}
		for _, k := range left {
			ae, stale, err := judged([]int{k})
			if err != nil {
				return nil, err
			}
			if stale {
				mark(left, ChangedMeanwhile, nil)
				left = nil
				break
			}
			if len(ae) > 0 {
				alone[k] = ae
			}
		}
		if left == nil {
			break
		}
		if len(alone) == 0 {
			mark(left, WouldBreak, func(int) diag.List { return errs })
			left = nil
			break
		}
		rest = nil
		for _, k := range left {
			if ae, ok := alone[k]; ok {
				outs[k].Result, outs[k].At = WouldBreak, ae
			} else {
				rest = append(rest, k)
			}
		}
		left = rest
	}

	// What is left is what the plan sets.
	final := left
	p := newPlan()
	if len(final) > 0 {
		var refreshed []bool
		p, refreshed = planFor(final)
		for i, k := range final {
			outs[k].Refreshed = refreshed[i]
		}
	}
	return &StatusPlan{Plan: p, Outcomes: outs, Covered: covered}, nil
}

// SetProgress plans setting one progress, to, on the records names give,
// as SetStatus does a status, and with the same outcomes. covered is the
// types that declare progress (registry.ProgressTypes). A promoted task is
// Promoted: its progress lives in its issue. Progress is no part of a
// record's meaning, so nothing is revised and no trail is written. A value
// the schema doesn't allow is WouldBreak, by the schema's error.
func SetProgress(g *graph.Graph, names []string, to string, covered []string, broken Broken, judge Judge) (*StatusPlan, error) {
	return setField(g, names, to, covered, judge, fieldSetter{
		cmd:  "mason progress",
		sets: "progress",
		classify: func(n *graph.Node) (string, ResultKind) {
			from := n.Progress()
			switch {
			case n.IsSubrecord() || n.Type().Progress == nil:
				return from, NotCovered
			case n.Tracked():
				return from, Promoted
			case broken[n.File.Path]:
				return from, HasErrors
			case from == to:
				return from, Already
			}
			return from, Changed
		},
		write: func(p *Plan, n *graph.Node, from string) bool {
			p.setProgress(n, to)
			p.say(n.File, "progress %s -> %s", from, to)
			return false
		},
	})
}

// setStatus plans writing s.Status into n's status field, keeping the
// field's comments, and s as the trail in its type's status_set_field.
func (p *Plan) setStatus(n *graph.Node, s graph.StatusSet) {
	e := p.edit(n.File)
	if e.set == nil {
		e.set = map[string]string{}
	}
	field := n.Kind.StatusName()
	if v, ok := n.Fields.Get(field); ok {
		e.set[field] = v.Rewrite(record.Str(s.Status).WithCommentsOf(v))
	} else {
		e.set[field] = record.Render(field, record.Str(s.Status))
	}
	setField := n.Type().StatusSetField
	e.set[setField] = record.Render(setField, s.Out())
}

// setProgress plans writing progress into n's progress field, keeping the
// field's comments.
func (p *Plan) setProgress(n *graph.Node, progress string) {
	e := p.edit(n.File)
	if e.set == nil {
		e.set = map[string]string{}
	}
	field := n.Type().Progress.Field
	if v, ok := n.Fields.Get(field); ok {
		e.set[field] = v.Rewrite(record.Str(progress).WithCommentsOf(v))
	} else {
		e.set[field] = record.Render(field, record.Str(progress))
	}
}

// Reopen plans what changing n does to the record it takes its status from,
// alone: mason new runs it on the record it created. See (*Plan).reopen. A
// holder whose file is in broken is refused. With nothing to reopen, the
// plan is empty.
func Reopen(n *graph.Node, broken Broken, by graph.SetBy, trail Trail) (*Plan, error) {
	p := newPlan()
	if err := p.reopen(n, broken, by, trail); err != nil {
		return nil, err
	}
	return p, nil
}

// LockedError refuses a change that would reopen a locked record
// (graph.Node.Locked), such as an accepted PRD, when the command wasn't told
// to.
type LockedError struct {
	ID, Status, To string // the locked record, its status, and the status reopening sets
}

func (e *LockedError) Error() string {
	return fmt.Sprintf("%s is %s, so it is locked, with the records that take their status from it; when the person asked for this change, run it again with --reopen, which puts %s back to %s", e.ID, e.Status, e.ID, e.To)
}

// CheckLocked returns a *LockedError when changing n would reopen a locked
// record, and nil otherwise.
func CheckLocked(n *graph.Node) error {
	h := n.Reopens()
	if h == nil {
		return nil
	}
	return &LockedError{ID: h.ID, Status: h.Status(), To: h.Type().Locked.To}
}

// reopen plans setting the locked record that changing n reopens
// (graph.Node.Reopens: n itself, or the one it takes its status from) to its
// type's Locked.To, with a trail naming n and the command
// (by), when there is one. It writes no revision of its own, records no fingerprint and
// moves no pin, so only the links to n itself go stale when n's meaning
// changes. A holder whose file is in broken is refused, and so is one whose
// file can't be read (unreadHolder).
func (p *Plan) reopen(n *graph.Node, broken Broken, by graph.SetBy, trail Trail) error {
	if err := unreadHolder(n); err != nil {
		return err
	}
	h := n.Reopens()
	if h == nil {
		return nil
	}
	if broken[h.File.Path] {
		return fmt.Errorf("%s has errors, and changing %s puts its status back to %s; fix them first (see `mason validate`)", h.File.Path, n.ID, h.Type().Locked.To)
	}
	to := h.Type().Locked.To
	p.setStatus(h, graph.StatusSet{Status: to, By: by, Changed: graph.Ref{Name: n.ID}, Session: trail.Session, Actor: trail.Actor})
	why := n.ID + " changed"
	if h == n {
		why = "it was reopened"
	}
	p.say(h.File, "status %s -> %s, since %s; accept it again with `mason status %s %s`", h.Status(), to, why, h.Status(), h.ID)
	return nil
}

// unreadHolder refuses a change to n when its type reopens a holder
// (StatusFrom.Reopens) and the record n takes its status from has a file
// that couldn't be read or parsed: that record's status, and so whether the
// change reopens it, is unknown. It returns nil otherwise.
func unreadHolder(n *graph.Node) error {
	from := n.Type().StatusFrom
	if from == nil || from.Reopens == nil {
		return nil
	}
	h := n.HeldStatus()
	if !h.Inherited() || h.Holder.File.Record != nil {
		return nil
	}
	return fmt.Errorf("%s can't be read, so it isn't known whether changing %s puts %s's status back to %s; fix it first (see `mason validate`)",
		h.Holder.File.Path, n.ID, h.Holder.ID, from.Reopens.To)
}
