package pinning

import (
	"errors"
	"fmt"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/record"
)

// ResultKind is what became of one name.
type ResultKind int

const (
	Changed          ResultKind = iota // the status was set
	Already                            // already in the status: no write, trail unchanged
	NotFound                           // no record by that name
	NamesRevision                      // a reference with a revision, such as task_x@r2
	NotCovered                         // a sub-record, or a type with no status_set_field
	HasErrors                          // its file has errors already (Result.Broken)
	WouldBreak                         // the change would add an error, to its file or another
	ChangedMeanwhile                   // a file changed on disk while the command ran
)

// Outcome is one name given, and what became of it.
type Outcome struct {
	Name      string      // as given
	Node      *graph.Node // nil for NotFound and NamesRevision
	From, To  string
	Result    ResultKind
	Err       error     // for NotFound, Lookup's error, with its suggestion
	At        diag.List // for WouldBreak, the added errors
	Refreshed bool      // for Changed, the current revision's fingerprint was refreshed (refreshUnsealed)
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
		return fmt.Sprintf("`%s` is %s %s; mason status sets only these types: %s",
			o.Node.ID, article(kind), kind, strings.Join(covered, ", "))
	case HasErrors:
		return "its file has errors; fix them first (see `mason validate`)"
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
		s := fmt.Sprintf("setting this %s to %s would give: %s", o.Node.Type().Name, o.To, strings.Join(msgs, "; "))
		if other {
			s += "; if that record was edited since the last sync, run `mason sync`, then this again"
		}
		return s
	}
	return ""
}

// article is "an" before a vowel, else "a", for a name in a sentence.
func article(name string) string {
	if name != "" && strings.ContainsRune("aeiou", rune(name[0])) {
		return "an"
	}
	return "a"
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
// field (registry.StatusSetTypes), for the NotCovered reason. It checks each name in this order: a name that
// carries a revision (task_x@r2) is NamesRevision, as Result.About refuses
// one; a name Lookup can't find is NotFound; a
// sub-record or a type with no status_set_field is NotCovered; a file in
// broken is HasErrors; a record already in to is Already. Names that lead
// to one node are taken once, at the first, and so is a name with no record.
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
	var outs []Outcome
	taken := map[*graph.Node]bool{}
	missing := map[string]bool{} // names Lookup couldn't find
	var left []int               // indexes into outs of the records still to set
	for _, name := range names {
		o := Outcome{Name: name, To: to}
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
		o.Node, o.From = n, n.Status()
		switch {
		case n.IsSubrecord() || n.Type().StatusSetField == "":
			o.Result = NotCovered
		case broken[n.File.Path]:
			o.Result = HasErrors
		case o.From == to:
			o.Result = Already
		default:
			left = append(left, len(outs))
		}
		outs = append(outs, o)
	}

	planFor := func(idx []int) (*Plan, []bool) {
		p := newPlan()
		refreshed := make([]bool, len(idx))
		for i, k := range idx {
			n := outs[k].Node
			f := n.File
			e := p.edit(f)
			if e.set == nil {
				e.set = map[string]string{}
			}
			field := n.Kind.StatusName()
			if v, ok := n.Fields.Get(field); ok {
				e.set[field] = v.Rewrite(record.Str(to).WithCommentsOf(v))
			} else {
				e.set[field] = record.Render(field, record.Str(to))
			}
			setField := n.Type().StatusSetField
			e.set[setField] = record.Render(setField, graph.StatusSet{Status: to, Session: trail.Session, Actor: trail.Actor}.Out())
			refreshed[i] = p.refreshUnsealed(f)
			p.say(f, "status %s -> %s", outs[k].From, to)
		}
		return p, refreshed
	}
	errorsOf := func(l diag.List) diag.List {
		var errs diag.List
		for _, d := range l {
			if d.Severity != diag.Warning {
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
