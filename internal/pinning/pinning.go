// Package pinning keeps links, and held files' checksums, pinned to what they
// were built against. It works in two steps: Sync, Revise, Recheck and Rehash decide what would change
// and say why, and Apply writes it. The forms of a revision entry and a pinned
// link belong to package graph; this package only decides what they should
// say. The design is in docs/context-graph/03-implementation.md, sections 4
// and 5. Departs from the testing method's disk-row adapter rule, like package
// graph: it reads and writes workspace files directly, without a port, because
// the workspace's files are the domain; its tests use temp folders.
package pinning

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/splice"
)

// Action is one change a plan makes to a file, in plain words.
type Action struct {
	Path string
	What string
}

func (a Action) String() string { return a.Path + ": " + a.What }

// Plan is what Sync, Revise, Recheck or Rehash would change, ready for Apply.
type Plan struct {
	Actions  []Action
	Warnings []Action // things done that a person should know about
	Skipped  []string // files left alone because they have errors
	// Conflicts are artifacts whose tracked records hold different
	// acknowledgements in the old field; nothing was changed for them.
	Conflicts []AckConflict

	edits map[*graph.File]*fileEdit
}

// Warn passes each of the plan's warnings to warnf, one per call, as a
// command shows them before it applies the plan.
func (p *Plan) Warn(warnf func(format string, args ...any)) {
	for _, w := range p.Warnings {
		warnf("%s", w)
	}
}

// Broken is the set of files, by path, that have errors. Tools that write
// leave them alone, since rewriting a file they couldn't fully read could
// lose what's in it.
type Broken map[string]bool

// fileEdit is the new state of one file's tool-owned fields.
type fileEdit struct {
	file      *graph.File
	revisions []graph.Revision                // the whole list, when it changes
	fp        *fingerprint.FP                 // a fixed record's fp field, when sync writes it
	links     map[*graph.Edge]graph.LinkState // links to write with their state, by the edge read from the file
	unlist    []string                        // single-link fields written as a list, to write as one value
	set       map[string]string               // fields to write, rendered, by name
	remove    []string                        // fields to delete
	body      *string                         // the whole new body, when it is replaced
	to        string                          // the path, relative to the workspace, the file moves to; "" when it stays
}

// Empty reports whether the plan changes nothing.
func (p *Plan) Empty() bool { return len(p.Actions) == 0 }

// Moves returns how many files the plan moves to another path, so a caller
// that reads the files again afterwards knows to.
func (p *Plan) Moves() int {
	n := 0
	for _, e := range p.edits {
		if e.to != "" {
			n++
		}
	}
	return n
}

func newPlan() *Plan { return &Plan{edits: map[*graph.File]*fileEdit{}} }

func (p *Plan) edit(f *graph.File) *fileEdit {
	e := p.edits[f]
	if e == nil {
		e = &fileEdit{file: f, links: map[*graph.Edge]graph.LinkState{}}
		p.edits[f] = e
	}
	return e
}

func (p *Plan) say(f *graph.File, format string, args ...any) {
	p.Actions = append(p.Actions, Action{f.Path, fmt.Sprintf(format, args...)})
}

func (p *Plan) warn(f *graph.File, format string, args ...any) {
	p.Warnings = append(p.Warnings, Action{f.Path, fmt.Sprintf(format, args...)})
}

// Sync plans what `mason sync` does, in an order that matters, because a
// propagating link's pin seals the revision it names. Ahead of every step it
// moves each file in its type's former folder (graph.File.InFormerFolder) to
// its type's own (graph.MovedPath), the bare template too. Its ID stays, so
// no link to it changes. Then:
//
//  0. leave alone each file that is still the bare template `mason new`
//     wrote (graph.Node.Unwritten), with one warning: no revision, no
//     fingerprint, no rewrite of its links, and no link to it pinned, until
//     it is first written. After that sync may add lines to its header at
//     any time;
//     then write the list a record's type declares into its body (writeList),
//     for a record in force. The list is outside the fingerprint, so this
//     opens no revision and moves no pin; replacing a hand-kept section of
//     the same heading does change the meaning, and steps 1 and 2 take the
//     fingerprint of the body as planned;
//  1. write revision 1 for each revisable record that has no revisions yet;
//  2. record the fingerprint of each current revision that no propagating
//     link pins, so drafts can change freely;
//  3. pin each bare link that should be pinned, to the revision it names or
//     else the current one;
//  4. move a pin forward when every later revision of its target is
//     non-breaking. A link pinned in step 3 gets this too, so a second sync
//     has nothing left to do. A pin that doesn't seal, such as a quote,
//     stays at the revision it recorded;
//  5. record the fingerprint of each fixed record, such as evidence, that has
//     none;
//  6. move an acknowledgement still held in a tracked record's old field
//     (Type.OldAckField) to the artifact tracking the source (moveOldAcks).
//     Holders that disagree are left alone and reported in Conflicts;
//  7. record acked on each link that watches an outside source whose
//     acknowledgement is set (recordAcked), and drop it from a link that no
//     longer watches one, and its via too when the link has no pin;
//  8. remove the stored status of a record that takes its status from
//     another and stores one in force (dropHeldStatus): a requirement under
//     a PRD that still says accepted. Sync never writes the status of the
//     record it comes from.
//
// Sync also rewrites a single-link field written as a list to the link (see
// unlist). Files with errors are skipped, and so are links to them. A file
// changed since the plan read it, while sync ran,
// makes Apply write nothing and name it (ChangedError); run sync again.
func Sync(g *graph.Graph, broken Broken, today string) *Plan {
	p := newPlan()
	revs := map[*graph.Node][]graph.Revision{} // each record's revisions after steps 1 and 2
	unwritten := map[*graph.File]bool{}        // files left alone: still the bare template
	for _, f := range g.Files {
		if broken[f.Path] {
			p.Skipped = append(p.Skipped, f.Path)
			continue
		}
		if f.InFormerFolder() {
			p.edit(f).to = graph.MovedPath(f)
			p.say(f, "move to %s", graph.MovedPath(f))
		}
		if f.Node.Unwritten() {
			unwritten[f] = true
			p.warn(f, "%s is still the template `mason new` wrote; write it, then run mason sync", f.Node.ID)
			continue
		}
		p.writeList(g, f)
		p.unlist(f)
		if f.Node.Revisable() {
			revs[f.Node] = p.recordRevision(f, today)
		}
		if f.Type.Fixed {
			p.recordFixed(f)
		}
	}
	for _, e := range g.Edges {
		if e.Pinnable() && !broken[e.From.File.Path] && !broken[e.Target.File.Path] && !unwritten[e.From.File] {
			p.pin(e, revs[e.Target])
		}
	}
	p.moveOldAcks(g, broken, unwritten)
	p.recordAcked(g, broken, unwritten)
	p.dropHeldStatus(g, broken, unwritten)
	return p
}

// writeList plans writing the list f's type declares (graph.Node.BodyWithList)
// for a record in force, and says what it did. It leaves the list as it is,
// with a warning, where writing it would change a sealed revision, where a
// marker has lost its pair, and where the body ends inside fenced code; and
// with no word while a record that may belong in it can't be read.
func (p *Plan) writeList(g *graph.Graph, f *graph.File) {
	n := f.Node
	if !n.InForce() || g.MembersUnread(n) {
		return
	}
	lb, ok := n.BodyWithList()
	if !ok {
		return
	}
	m, _ := n.MemberList()
	heading := n.Type().List.Heading
	switch lb.How {
	case graph.ListCurrent:
		return
	case graph.ListLeftSealed:
		if lb.Would == graph.ListReplacedSection {
			p.warn(f, "%s has a hand-kept %s section, and replacing it with the %s would change revision %d, which is sealed; run `mason revise --non-breaking %s`, then mason sync", n.ID, heading, m.What(), n.Current().Rev, n.ID)
		} else {
			p.warn(f, "writing the %s of %s would change revision %d, which is sealed; run `mason revise --non-breaking %s`, then mason sync", m.What(), n.ID, n.Current().Rev, n.ID)
		}
		return
	case graph.ListBroken:
		p.warn(f, "the %s of %s has lost a marker, so it is left as it is; put the marker back, then run mason sync", m.What(), n.ID)
		return
	case graph.ListInOpenFence:
		p.warn(f, "%s's body ends inside fenced code, so the %s is not added; close the fence, then run mason sync", n.ID, m.What())
		return
	case graph.ListRewritten:
		p.say(f, "rewrite the %s", m.What())
	case graph.ListAppended:
		p.say(f, "write the %s", m.What())
	case graph.ListReplacedSection:
		p.say(f, "replace the hand-kept %s section with the %s", heading, m.What())
	}
	body := lb.Body
	p.edit(f).body = &body
}

// fingerprint returns the fingerprint of f's record with the body the plan
// writes, when it writes one, or as it is.
func (p *Plan) fingerprint(f *graph.File) fingerprint.FP {
	if e := p.edits[f]; e != nil && e.body != nil {
		return f.Node.FingerprintOf(*e.body)
	}
	return f.Node.Fingerprint()
}

// dropHeldStatus does step 8: for each record whose held status is another
// record's (graph.HeldStatus.Inherited) and that stores a status in force,
// it removes the stored field. One that reads its type's Otherwise keeps its
// field, and so does a closed or fallen one, which stands.
func (p *Plan) dropHeldStatus(g *graph.Graph, broken Broken, unwritten map[*graph.File]bool) {
	for _, f := range g.Files {
		if broken[f.Path] || unwritten[f] {
			continue
		}
		h := f.Node.HeldStatus()
		if !h.Inherited() || !h.StoredInForce() {
			continue
		}
		e := p.edit(f)
		e.remove = append(e.remove, f.Node.Kind.StatusName())
		p.say(f, "remove status %s: it takes its status from %s, which is %s", h.Own, h.Holder.ID, h.Status)
	}
}

// recordAcked does step 7. A link that watches an outside source records what
// the source's acknowledgement is now, once, so a later change flags it; one
// that has acked and no longer watches loses it. A link in a broken, unwritten
// or fixed file is left alone. It goes through fileEdit.link, so it composes
// with the pins of steps 3 and 4.
func (p *Plan) recordAcked(g *graph.Graph, broken Broken, unwritten map[*graph.File]bool) {
	for _, e := range g.Edges {
		f := e.From.File
		if e.Target == nil || broken[f.Path] || unwritten[f] || f.Type.Fixed {
			continue
		}
		if e.Watches() {
			o, _ := e.Target.Outside()
			if !e.State.Acked.IsZero() || o.Acked.IsZero() {
				continue
			}
			fe := p.edit(f)
			ls := fe.link(e)
			ls.Acked = o.Acked
			fe.links[e] = ls
			p.say(f, "record `%s` as checked against %s's acknowledgement", e.Item.Path, o.Artifact.ID)
			continue
		}
		if e.State.Acked.IsZero() {
			continue
		}
		fe := p.edit(f)
		ls := fe.link(e)
		ls.Acked = fingerprint.FP{}
		if ls.Pin == nil && ls.Via != nil {
			ls.Via = nil
			p.say(f, "drop acked and via from `%s`: it doesn't follow %s's outside source", e.Item.Path, e.Target.ID)
		} else {
			p.say(f, "drop acked from `%s`: it doesn't follow %s's outside source", e.Item.Path, e.Target.ID)
		}
		fe.links[e] = ls
	}
}

// AckConflict is an artifact whose tracked records hold different
// acknowledgements in the old field, so none can be moved to it.
type AckConflict struct {
	Artifact *graph.Node
	Holders  []graph.OldAck
}

// AckConflictError is the Conflicts of a Sync, as one error.
type AckConflictError struct{ Conflicts []AckConflict }

// Error gives one line per conflict.
func (e *AckConflictError) Error() string {
	var lines []string
	for _, c := range e.Conflicts {
		var who []string
		for _, h := range c.Holders {
			who = append(who, fmt.Sprintf("%s (%s)", h.Holder.ID, h.FP))
		}
		lines = append(lines, fmt.Sprintf("%s hold different acknowledgements of %s; remove the wrong %s, then run mason sync",
			joinAnd(who), c.Artifact.ID, c.Holders[0].Holder.Type().OldAckField))
	}
	return strings.Join(lines, "\n")
}

// moveOldAcks is Sync's step 6. For each artifact tracking a source whose
// tracked records hold the old acknowledgement field, it moves the value to
// the artifact's own field when the holders agree, drops it from the holders
// when the artifact already has one, and reports a conflict (touching
// nothing) when they disagree. An artifact or holder that is broken or
// unwritten is left alone.
func (p *Plan) moveOldAcks(g *graph.Graph, broken Broken, unwritten map[*graph.File]bool) {
	for _, f := range g.Files {
		n := f.Node
		o, ok := n.Outside()
		if !ok || o.Kind != graph.TrackedSource || o.Artifact != n || len(o.OldAcks) == 0 {
			continue
		}
		left := func(file *graph.File) bool { return broken[file.Path] || unwritten[file] }
		if left(f) {
			continue
		}
		skip := false
		for _, h := range o.OldAcks {
			skip = skip || left(h.Holder.File)
		}
		if skip {
			continue
		}
		field := n.Type().AckField
		own := o.Own
		if own.IsZero() {
			agreed, ok := o.OldAgreed()
			if !ok {
				p.Conflicts = append(p.Conflicts, AckConflict{Artifact: n, Holders: o.OldAcks})
				continue
			}
			e := p.edit(f)
			if e.set == nil {
				e.set = map[string]string{}
			}
			e.set[field] = record.Render(field, record.Quoted(agreed.String()))
		}
		for _, h := range o.OldAcks {
			old := h.Holder.Type().OldAckField
			p.edit(h.Holder.File).remove = append(p.edit(h.Holder.File).remove, old)
			if own.IsZero() {
				p.say(h.Holder.File, "move %s to %s as %s", old, n.ID, field)
			} else {
				p.say(h.Holder.File, "drop %s %s from %s: %s holds the acknowledgement", old, h.FP, h.Holder.ID, n.ID)
			}
		}
	}
}

// unlist plans the rewrite of a single-link field, such as generated_by,
// that holds a list of one item, to the item, and drops one that holds none.
// Longer lists, and an item that isn't a plain ID, are left for the person
// to resolve.
func (p *Plan) unlist(f *graph.File) {
	for _, name := range f.ListedSingleLinks() {
		v, _ := f.Node.Fields.Get(name)
		p.edit(f).unlist = append(p.edit(f).unlist, name)
		if len(v.Items()) == 0 {
			p.say(f, "drop the empty `%s` list", name)
		} else {
			p.say(f, "rewrite `%s` from a one-item list to a single value", name)
		}
	}
}

// refreshUnsealed plans refreshing the current revision's recorded fingerprint
// when one is recorded (not Implicit, not zero), it no longer matches the
// fingerprint of the body the plan writes (or the record as it is), and
// nothing seals the revision, as sync does. It reports whether it did. A
// record with no revisions (its type isn't revisable) has nothing to refresh.
func (p *Plan) refreshUnsealed(f *graph.File) bool {
	n := f.Node
	cur := n.Current()
	if cur == nil {
		return false
	}
	fp := p.fingerprint(f)
	if cur.Implicit || cur.FP.IsZero() || cur.FP == fp || n.Sealed(cur.Rev) {
		return false
	}
	rs := slices.Clone(n.Revisions)
	rs[len(rs)-1].FP = fp
	p.edit(f).revisions = rs
	p.say(f, "refresh the fingerprint of revision %d, which nothing seals", cur.Rev)
	return true
}

// recordRevision does steps 1 and 2 for one record, and returns its
// revisions as they will be.
func (p *Plan) recordRevision(f *graph.File, today string) []graph.Revision {
	n := f.Node
	rs := slices.Clone(n.Revisions)
	cur := &rs[len(rs)-1]
	fp := p.fingerprint(f)
	switch {
	case cur.Implicit:
		cur.Implicit, cur.Date, cur.FP = false, today, fp
		p.say(f, "write revision 1")
	case cur.FP.IsZero():
		cur.FP = fp
		p.say(f, "record the fingerprint of revision %d", cur.Rev)
	case p.refreshUnsealed(f):
		return p.edit(f).revisions
	default:
		return rs
	}
	p.edit(f).revisions = rs
	return rs
}

// recordFixed writes a fixed record's own fingerprint when it has none. One
// that has gone out of step with its fingerprint is left alone: it can't be
// changed, and validate says so.
func (p *Plan) recordFixed(f *graph.File) {
	n := f.Node
	if f.Record == nil || !n.RecordedFingerprint().IsZero() {
		return
	}
	fp := n.Fingerprint()
	p.edit(f).fp = &fp
	p.say(f, "record the fingerprint of %s", n.ID)
}

// link is the state to write for a link: the plan's entry when it has one,
// else what the link records now.
func (e *fileEdit) link(edge *graph.Edge) graph.LinkState {
	if ls, ok := e.links[edge]; ok {
		return ls
	}
	return edge.State
}

// pin does steps 3 and 4 for one link.
func (p *Plan) pin(e *graph.Edge, target []graph.Revision) {
	if len(target) == 0 {
		return
	}
	f, at, cur := e.From.File, e.Item.Path, target[len(target)-1]
	if e.State.Pin == nil {
		// A bare link pins what it names: a revision written as @rN, or
		// else the current one.
		r := cur
		if e.To.Rev > 0 {
			i := slices.IndexFunc(target, func(r graph.Revision) bool { return r.Rev == e.To.Rev })
			if i < 0 {
				return // check reports a revision that doesn't exist
			}
			r = target[i]
		}
		why := ""
		if e.Def.Propagates && r.Rev < cur.Rev && allNonBreaking(target, r.Rev) {
			why = fmt.Sprintf(", since every revision after r%d is non-breaking", r.Rev)
			r = cur
		}
		fe := p.edit(f)
		ls := fe.link(e)
		ls.Pin = &graph.Pin{Rev: r.Rev, FP: r.FP}
		fe.links[e] = ls
		p.say(f, "pin `%s` to %s@r%d%s", at, e.Target.ID, r.Rev, why)
		return
	}
	if e.Seals() && e.State.Pin.Rev < cur.Rev && allNonBreaking(target, e.State.Pin.Rev) {
		// A via is kept: it is the evidence for an earlier re-check, and a
		// non-breaking change says nothing against it. The revisions' own
		// change values say why the pin moved.
		fe := p.edit(f)
		ls := fe.link(e)
		ls.Pin = &graph.Pin{Rev: cur.Rev, FP: cur.FP}
		fe.links[e] = ls
		p.say(f, "re-pin `%s` to %s@r%d: every revision since r%d is non-breaking", at, e.Target.ID, cur.Rev, e.State.Pin.Rev)
	}
}

func allNonBreaking(revs []graph.Revision, after int) bool {
	for _, r := range revs {
		if r.Rev > after && r.Breaking {
			return false
		}
	}
	return true
}

// Revise plans `mason revise`. It keeps the current revision's wording (or,
// for long records, the commit holding it) and opens a new revision with no
// fingerprint, so nothing seals it yet. The edit comes after, and the next
// sync records the new revision's fingerprint. A revision that is only
// quoted can be revised too: the quote keeps naming it, and its fingerprint
// is kept, which clears the drift warning. commit holds the file as it is
// now, or is empty when there's no such commit.
//
// When the record takes its status from one its type reopens on a change (a
// requirement under an accepted PRD), the plan also puts that record's status
// back, with a trail naming n and trail's session and actor (see reopen).
// A locked record that nothing seals yet (an accepted PRD no link pins) needs
// no new revision, so the plan only puts its status back.
// A holder whose file can't be read is refused before anything else
// (unreadHolder), since whether its status seals n is unknown.
func Revise(n *graph.Node, breaking bool, broken Broken, today, commit string, trail Trail) (*Plan, error) {
	if err := unreadHolder(n); err != nil {
		return nil, err
	}
	p, rev, err := openRevision(n, breaking, broken, today, commit)
	var inPlace *noRevisionNeeded
	switch {
	case errors.As(err, &inPlace) && n.Reopens() != nil:
		p = newPlan()
		p.say(n.File, "nothing seals revision %d yet, so no new revision is needed; make the edit now, then run `mason sync`", inPlace.rev)
	case err != nil:
		return nil, err
	default:
		p.say(n.File, "open revision %d (%s); make the edit now, then run `mason sync`", rev, revisionKind(breaking))
	}
	if err := p.reopen(n, broken, graph.SetByRevise, trail); err != nil {
		return nil, err
	}
	return p, nil
}

func revisionKind(breaking bool) string {
	if breaking {
		return "breaking"
	}
	return "non-breaking"
}

// openRevision is Revise without its closing message: it plans the new
// revision and returns the plan and the new revision's number.
func openRevision(n *graph.Node, breaking bool, broken Broken, today, commit string) (*Plan, int, error) {
	f := n.File
	switch {
	case !n.Revisable():
		return nil, 0, fmt.Errorf("%s is of type %s, which has no revisions", n.ID, n.Kind.Name)
	case broken[f.Path]:
		return nil, 0, fmt.Errorf("%s has errors; fix them first (see `mason validate`)", f.Path)
	}
	rs := slices.Clone(n.Revisions)
	cur := &rs[len(rs)-1]
	fp := n.Fingerprint()
	switch {
	case !n.Sealed(cur.Rev) && !n.Quoted(cur.Rev):
		return nil, 0, &noRevisionNeeded{rev: cur.Rev, breaking: cur.Breaking && cur.Rev > 1, msg: fmt.Sprintf("nothing seals revision %d of %s yet (no propagating link pins it and its status doesn't), so it can be edited as it is; no new revision is needed", cur.Rev, n.ID)}
	case !cur.FP.IsZero() && cur.FP != fp:
		return nil, 0, fmt.Errorf("the meaning of %s already changed after revision %d was pinned; undo the change first, so the old wording can be kept", n.ID, cur.Rev)
	}
	p := newPlan()
	if cur.Implicit || cur.FP.IsZero() {
		cur.Implicit, cur.FP = false, fp
		if cur.Date == "" {
			cur.Date = today
		}
	}
	switch {
	case n.KeepsWordingInline():
		cur.Kept = n.Wording()
	case commit != "":
		cur.Commit = commit
	default:
		p.warn(f, "no commit holds revision %d's text, since the file has changes not yet committed (or isn't in git), so its old wording won't be recoverable; commit before revising to keep it", cur.Rev)
	}
	rs = append(rs, graph.Revision{Rev: cur.Rev + 1, Date: today, Breaking: breaking})
	p.edit(f).revisions = rs
	return p, cur.Rev + 1, nil
}

// noRevisionNeeded is Revise's refusal for a record nothing seals, which Hollow
// takes as leave to edit in place.
type noRevisionNeeded struct {
	rev      int  // the current revision
	breaking bool // whether the current revision is a breaking one
	msg      string
}

func (e *noRevisionNeeded) Error() string { return e.msg }

// CheckHollow returns why task can't be promoted to an issue now, or nil when
// Hollow would go ahead (given an artifact that is an issue). It writes
// nothing. It is the one gate for promoting: the record's type must declare a
// tracking edge (Type.TrackedBy), its file must be free of errors, it mustn't
// be promoted already, the sections its type declares ready
// (Type.ReadySections) must be written (Unready), and Revise's refusals
// apply, such as a meaning that changed under a pin without `mason revise`. A
// breaking revision still being edited is refused too: hollowing would wipe
// the content the revision is changing, and leave what pins the task flagged
// for a change that is gone.
func CheckHollow(task *graph.Node, broken Broken, today string) error {
	_, _, err := planHollowRevision(task, broken, today, "")
	return err
}

// planHollowRevision runs the gate and returns the plan that opens the
// non-breaking revision hollowing needs, or an empty plan when nothing seals
// the task and it can be edited in place.
func planHollowRevision(task *graph.Node, broken Broken, today, commit string) (p *Plan, opened int, err error) {
	switch {
	case task.IsSubrecord():
		return nil, 0, fmt.Errorf("%s is part of %s, not a task", task.ID, task.Record().ID)
	case task.Type().TrackedBy == "":
		return nil, 0, fmt.Errorf("%s is of type %s, which can't be tracked in an issue", task.ID, task.Kind.Name)
	case task.File.Record == nil || broken[task.File.Path]:
		return nil, 0, fmt.Errorf("%s has errors; fix them first (see `mason validate`)", task.File.Path)
	case task.Tracked():
		return nil, 0, fmt.Errorf("%s is already promoted", task.ID)
	}
	if un := task.Unready(); len(un) > 0 {
		return nil, 0, fmt.Errorf("%s isn't ready to promote: write %s first", task.ID, strings.Join(un, " and "))
	}
	p, opened, err = openRevision(task, false, broken, today, commit)
	var inPlace *noRevisionNeeded
	switch {
	case errors.As(err, &inPlace):
		if inPlace.breaking {
			return nil, 0, fmt.Errorf("%s has revision %d open (breaking); finish or undo revision %d first", task.ID, inPlace.rev, inPlace.rev)
		}
		return newPlan(), 0, nil
	case err != nil:
		return nil, 0, err
	}
	return p, opened, nil
}

// Hollow plans the local half of promoting a task to an issue: the task
// links to the artifact that holds the issue, loses its progress, and keeps
// one line pointing at the issue in place of its body. It opens a non-breaking
// revision only when Revise would, so what pins the task is re-pinned by the
// next sync rather than flagged; a task nothing seals is edited in place, and
// the sync refreshes its fingerprint. It refuses what CheckHollow refuses,
// including a pending breaking revision, which it never edits in place, and
// an artifact that isn't an issue with a URL. commit is as for Revise.
func Hollow(task, artifact *graph.Node, broken Broken, today, commit string) (*Plan, error) {
	p, opened, err := planHollowRevision(task, broken, today, commit)
	if err != nil {
		return nil, err
	}
	url := artifact.Fields.Text("url")
	if artifact.IsSubrecord() || artifact.Kind.Name != "artifact" || artifact.Fields.Text("kind") != "issue" || url == "" {
		return nil, fmt.Errorf("%s isn't an issue with a url", artifact.ID)
	}
	f := task.File
	if opened > 0 {
		p.say(f, "open revision %d (non-breaking) for the hollowed content", opened)
	}
	var link record.Out = record.Str(artifact.ID)
	tracked := f.Type.TrackedBy
	if !f.Type.SingleLink(tracked) {
		link = record.List(link)
	}
	body := fmt.Sprintf("\nPromoted to [%s](%s).\n", artifact.Fields.Text("title"), url)
	e := p.edit(f)
	e.set = map[string]string{tracked: record.Render(tracked, link)}
	if f.Type.Progress != nil {
		e.remove = []string{f.Type.Progress.Field}
	}
	e.body = &body
	if f.Type.Progress != nil {
		p.say(f, "link to %s, drop %s, and replace the body with a line pointing at the issue", artifact.ID, f.Type.Progress.Field)
	} else {
		p.say(f, "link to %s and replace the body with a line pointing at the issue", artifact.ID)
	}
	return p, nil
}

// ErrAlreadyAcknowledged is returned by Acknowledge for an artifact whose
// tracked source is already acknowledged.
var ErrAlreadyAcknowledged = errors.New("the issue is already acknowledged")

// OldAckError is returned by Acknowledge when tracked records still hold the
// acknowledgement in the field older workspaces used: mason sync moves it to
// the artifact first.
type OldAckError struct {
	Artifact *graph.Node
	Holders  []graph.OldAck
}

func (e *OldAckError) Error() string {
	var ids []string
	for _, h := range e.Holders {
		ids = append(ids, h.Holder.ID)
	}
	field := e.Holders[0].Holder.Type().OldAckField
	return fmt.Sprintf("%s still hold%s %s; run mason sync to move it to %s",
		joinAnd(ids), map[bool]string{true: "s", false: ""}[len(ids) == 1], field, e.Artifact.ID)
}

// joinAnd joins ids as "a", "a and b" or "a, b and c".
func joinAnd(ids []string) string {
	if len(ids) < 2 {
		return strings.Join(ids, "")
	}
	return strings.Join(ids[:len(ids)-1], ", ") + " and " + ids[len(ids)-1]
}

// Acknowledge plans recording fp as the issue an artifact's tracked source was
// first fetched as, in the field its type declares for it (Type.AckField). A
// fetch never overwrites a recorded acknowledgement: for an artifact that has
// one it returns ErrAlreadyAcknowledged and plans nothing. It also refuses, in
// order: a file with errors; an artifact that doesn't track an outside source,
// or an fp that is zero; and an artifact whose tracked records still hold the
// old field (*OldAckError). Each link that watches the source and records no
// acked gets fp, so nothing is flagged; a watcher whose file has errors is
// skipped, since sync stamps the same value later.
func Acknowledge(art *graph.Node, fp fingerprint.FP, broken Broken) (*Plan, error) {
	o, err := trackedSource(art, fp, broken)
	if err != nil {
		return nil, err
	}
	if !o.Acked.IsZero() {
		return nil, ErrAlreadyAcknowledged
	}
	field := art.Type().AckField
	p := newPlan()
	p.edit(art.File).set = map[string]string{field: record.Render(field, record.Quoted(fp.String()))}
	p.say(art.File, "set %s to %s: the issue as first fetched is acknowledged", field, fp)
	if err := p.stamp(o, fp, broken, true); err != nil {
		return nil, err
	}
	return p, nil
}

// trackedSource is the refusals Acknowledge and AcknowledgeChange share: a
// file with errors; an artifact that doesn't track an outside source, or a
// zero fp; and an artifact whose tracked records still hold the old field.
func trackedSource(art *graph.Node, fp fingerprint.FP, broken Broken) (graph.Outside, error) {
	if broken[art.File.Path] {
		return graph.Outside{}, fmt.Errorf("%s has errors; fix them first (see `mason validate`)", art.File.Path)
	}
	o, ok := art.Outside()
	if !ok || o.Kind != graph.TrackedSource || o.Artifact != art || fp.IsZero() {
		return graph.Outside{}, fmt.Errorf("%s isn't an artifact tracking an outside source", art.ID)
	}
	if len(o.OldAcks) > 0 {
		return graph.Outside{}, &OldAckError{Artifact: art, Holders: o.OldAcks}
	}
	return o, nil
}

// ErrSameAck says the source already matches its acknowledged fingerprint.
var ErrSameAck = errors.New("already matches its acknowledged fingerprint")

// AcknowledgeChange plans rehash -m for a tracked source: fp, the copy this
// checkout holds, replaces the recorded acknowledgement. It refuses what
// Acknowledge does, except an acknowledgement already recorded, and returns
// ErrSameAck when fp equals it. A non-zero via is written as the artifact's
// AckViaField. Each watching link that records no acked gets the replaced
// value, so the change flags it; a watcher whose file has errors refuses the
// plan, since it would miss the change. With nothing replaced, they get fp.
func AcknowledgeChange(art *graph.Node, fp fingerprint.FP, broken Broken, via graph.Ref) (*Plan, error) {
	o, err := trackedSource(art, fp, broken)
	if err != nil {
		return nil, err
	}
	if fp == o.Acked {
		return nil, ErrSameAck
	}
	t := art.Type()
	p := newPlan()
	fe := p.edit(art.File)
	fe.set = map[string]string{t.AckField: record.Render(t.AckField, record.Quoted(fp.String()))}
	if t.AckViaField != "" && via.Name != "" {
		fe.set[t.AckViaField] = record.Render(t.AckViaField, record.Quoted(via.String()))
	}
	old := "none"
	if !o.Acked.IsZero() {
		old = o.Acked.String()
	}
	p.say(art.File, "set %s to %s (recorded: %s)", t.AckField, fp, old)
	if o.Acked.IsZero() {
		err = p.stamp(o, fp, broken, true)
	} else {
		err = p.stamp(o, o.Acked, broken, false)
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

// stamp writes acked: value on each link that watches o and records none, in
// this plan. A link in a file still the bare template is left alone. A link
// in a file with errors is skipped when skipBroken (sync stamps it later), and
// otherwise refuses the plan: it would miss the change.
func (p *Plan) stamp(o graph.Outside, value fingerprint.FP, broken Broken, skipBroken bool) error {
	for _, w := range o.Watchers() {
		f := w.From.File
		if !w.State.Acked.IsZero() || f.Node.Unwritten() {
			continue
		}
		if broken[f.Path] {
			if skipBroken {
				continue
			}
			return fmt.Errorf("%s has errors; fix them first (see mason validate): it follows %s and would miss this change", f.Path, o.Artifact.ID)
		}
		fe := p.edit(f)
		ls := fe.link(w)
		ls.Acked = value
		fe.links[w] = ls
		p.say(f, "record `%s` as checked against %s's acknowledgement %s", w.Item.Path, o.Artifact.ID, value)
	}
	return nil
}

// ErrSameSum says the file already matches its recorded checksum.
var ErrSameSum = errors.New("already matches its recorded checksum")

// Rehash plans recording a held file's current checksum. Before reading
// anything it refuses, in order: a node that holds no file; a file in broken;
// a fixed record, which never changes once written; and a
// record whose current revision is sealed, since the checksum is part of its
// meaning (revise it first). Then it calls sum, returns sum's error
// unchanged, and returns ErrSameSum when the recorded checksum equals the
// result. The plan's first action sets the type's checksum field, saying the
// recorded and current checksums; a non-zero via is also written as the type's
// AckViaField. When a well-formed checksum was recorded, each link that
// watches the file and records no acked gets the replaced one, so the change
// flags it; a watcher whose file has errors refuses the plan. A first
// checksum stamps nothing: sync records it on the links later. Apply writes
// it. pinning doesn't import check; sum is check.Disk's Sum.
func Rehash(n *graph.Node, broken Broken, sum func(graph.HeldFile) (string, error), via graph.Ref) (*Plan, error) {
	h, ok := n.HeldFile()
	switch {
	case !ok:
		return nil, fmt.Errorf("%s holds no file", n.ID)
	case broken[n.File.Path]:
		return nil, fmt.Errorf("%s has errors; fix them first (see `mason validate`)", n.File.Path)
	case n.File.Type.Fixed:
		return nil, fmt.Errorf("%s is a fixed record, which never changes once written", n.ID)
	case n.Revisable() && n.Sealed(n.Current().Rev):
		return nil, fmt.Errorf("revision %d of %s is sealed; run mason revise %s first", n.Current().Rev, n.ID, n.ID)
	}
	now, err := sum(h)
	if err != nil {
		return nil, err
	}
	if h.SHA256 == now {
		return nil, ErrSameSum
	}
	p := newPlan()
	set := map[string]string{h.SumField: record.Render(h.SumField, record.Quoted(now))}
	if field := n.Type().AckViaField; field != "" && via.Name != "" {
		set[field] = record.Render(field, record.Quoted(via.String()))
	}
	p.edit(n.File).set = set
	old := h.SHA256
	if old == "" {
		old = "none"
	}
	p.say(n.File, "set %s to %s (recorded: %s)", h.SumField, now, old)
	if h.SumWellFormed() {
		o, _ := n.Outside()
		if err := p.stamp(o, o.Acked, broken, false); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// ErrNoConcern is returned by NewRecheck for a link that needs no re-check.
var ErrNoConcern = errors.New("the link needs no re-check")

// ClosedTargetError is returned by NewRecheck when a link's target has fallen or
// is no longer in force, so there is nothing to re-pin the link to: the link
// has to be dropped, or pointed at what replaced the target.
type ClosedTargetError struct {
	Target *graph.Node
	Status string
}

func (e *ClosedTargetError) Error() string {
	return fmt.Sprintf("%s is %s, so it can't still hold; drop the link, or point it at what replaced it", e.Target.ID, e.Status)
}

// NotClearedError is returned by NewRecheck when re-pinning a link wouldn't
// leave it free of concerns, so a re-check recorded now would not settle it.
type NotClearedError struct {
	Link *graph.Edge
	Why  string
}

func (e *NotClearedError) Error() string {
	return fmt.Sprintf("a re-check wouldn't clear `%s` in %s: %s", e.Link.Item.Path, e.Link.From.File.Path, e.Why)
}

// UnacknowledgedError is returned by NewRecheck when the target's outside
// source changed and the change isn't acknowledged yet: a re-check judges the
// source as acknowledged, so the change is acknowledged first, with mason
// rehash.
type UnacknowledgedError struct{ Outside graph.Outside }

func (e *UnacknowledgedError) Error() string {
	art := e.Outside.Artifact
	if e.Outside.Kind == graph.FileSource {
		return fmt.Sprintf("%s's file changed since its checksum was recorded; acknowledge it with mason rehash %s", art.ID, art.ID)
	}
	var ids []string
	for _, r := range art.TrackedIn() {
		ids = append(ids, r.ID)
	}
	return fmt.Sprintf("the issue %s names (tracked by %s) changed since it was last acknowledged; acknowledge it with mason rehash %s", art.ID, joinAnd(ids), art.ID)
}

// Recheck is a re-check that can be recorded: the links from one record to
// one target that have a concern, each known to be cleared by recording the
// re-check on the link.
type Recheck struct {
	Links []*graph.Edge // the links with a concern, in the order given

	links map[*graph.Edge]graph.LinkState
}

// NewRecheck checks that the links from one record to one target, as
// (*graph.Node).LinksTo returns them, can be re-checked together, with
// evidence observed at at. Only links with a concern are re-checked: a
// pinned link's pin moves to the target's current revision (a doubted link
// whose pin is current is re-pinned to the same revision and fingerprint),
// and a link that follows an outside source and was acknowledged again
// records the source's current acknowledgement as its acked. A watching link
// with no pin, such as a part's datasheets, is accepted when its only concern
// is that. Nothing outside the links is written. sum reads a held file's
// current checksum, as check.Disk's Sum does. The errors are:
//
//   - a *UnacknowledgedError, when the target's outside source changed and
//     the change isn't acknowledged: an issue's change (Outside.Changed), or a
//     held file whose checksum, as sum reads it, differs from the recorded
//     one. This comes before any link's concern. An error from sum doesn't
//     refuse: validate reports it;
//   - ErrNoConcern, when no link has a concern;
//   - a *ClosedTargetError, when a target has fallen or is no longer in force;
//   - a *NotClearedError, when re-pinning wouldn't clear a link, for instance
//     because the target changed without a new revision;
//   - others, for links from different records or to different targets, a
//     file with errors, an unpinned link that has another concern, or a
//     target with no recorded revision.
//
// The record holding the links gets no new revision, so nothing built on it
// is touched (early cutoff).
func NewRecheck(edges []*graph.Edge, broken Broken, at time.Time, sum func(graph.HeldFile) (string, error)) (*Recheck, error) {
	if len(edges) == 0 {
		return nil, ErrNoConcern
	}
	for _, e := range edges {
		if e.From != edges[0].From || e.Target != edges[0].Target {
			return nil, errors.New("a re-check covers the links from one record to one target")
		}
	}
	for _, f := range []*graph.File{edges[0].From.File, edges[0].Target.File} {
		if broken[f.Path] {
			return nil, fmt.Errorf("%s has errors; fix them first (see `mason validate`)", f.Path)
		}
	}
	if o, ok := edges[0].Target.Outside(); ok {
		changed := o.Changed()
		if h, held := o.Artifact.HeldFile(); o.Kind == graph.FileSource && held && h.SHA256 != "" && sum != nil {
			if now, err := sum(h); err == nil && now != h.SHA256 {
				changed = true
			}
		}
		if changed {
			return nil, &UnacknowledgedError{Outside: o}
		}
	}
	r := &Recheck{links: map[*graph.Edge]graph.LinkState{}}
	for _, e := range edges {
		if e.Concerns() != 0 {
			r.Links = append(r.Links, e)
		}
	}
	if len(r.Links) == 0 {
		return nil, ErrNoConcern
	}
	for _, e := range r.Links {
		if c := e.Concerns(); c.Has(graph.Reopens) || c.Has(graph.Orphaned) {
			return nil, &ClosedTargetError{Target: e.Target, Status: e.Target.HeldStatus().Status}
		}
	}
	for _, e := range r.Links {
		ls := e.State
		reack := e.Concerns().Has(graph.Reacknowledged)
		var acked fingerprint.FP
		if reack {
			o, _ := e.Target.Outside()
			acked = o.Acked
		}
		if e.State.Pin == nil {
			if e.Concerns() != graph.Reacknowledged || !e.Watches() {
				return nil, fmt.Errorf("`%s` in %s isn't a pinned link", e.Item.Path, e.From.File.Path)
			}
			ls.Acked = acked
			r.links[e] = ls
			continue
		}
		cur := e.Target.Current()
		if cur == nil || cur.FP.IsZero() {
			return nil, fmt.Errorf("%s has no recorded revision to pin yet; run `mason sync`", e.Target.ID)
		}
		pin := graph.Pin{Rev: cur.Rev, FP: cur.FP}
		if why := e.NotClearedBy(pin, at); why != "" {
			return nil, &NotClearedError{Link: e, Why: why}
		}
		ls.Pin = &pin
		if reack {
			ls.Acked = acked
		}
		r.links[e] = ls
	}
	return r, nil
}

// Plan records the re-check on each link, with via naming the evidence that
// says it still holds. It writes nothing outside the links.
func (r *Recheck) Plan(via graph.Ref) *Plan {
	p := newPlan()
	for _, e := range r.Links {
		ls := r.links[e]
		ls.Via = &via
		p.edit(e.From.File).links[e] = ls
		if e.State.Pin == nil {
			p.say(e.From.File, "record `%s` as checked against %s's acknowledgement %s: it still holds, as %s says", e.Item.Path, e.Target.ID, ls.Acked, via.Name)
			continue
		}
		p.say(e.From.File, "re-pin `%s` to %s@r%d: it still holds, as %s says", e.Item.Path, e.Target.ID, ls.Pin.Rev, via.Name)
	}
	return p
}

// ChangedError lists files that changed after the plan read them. Nothing was
// written: a plan's pins name revision entries in other files, so a part of
// it written alone could pin a fingerprint that never matches. Run the
// command again.
type ChangedError struct{ Paths []string }

func (e *ChangedError) Error() string {
	var lines []string
	for _, p := range e.Paths {
		lines = append(lines, p+": changed while the command ran; nothing written, run it again")
	}
	return strings.Join(lines, "\n")
}

type output struct {
	file *graph.File
	path string // under the root, as given
	to   string // under the root, the path the file moves to; "" when it stays
	data []byte
	// The files beside it that move with it, those named after it, by what
	// follows its name: ".comments.json" for a review thread
	// <id>.md.comments.json.
	companions []string
}

// Prepared is a plan's files, edited in memory and not yet written.
type Prepared struct{ outs []output }

// Overlay is the prepared files' new contents, by path, for checking before
// they are written.
func (pr *Prepared) Overlay() graph.Overlay {
	o := graph.Overlay{}
	for _, out := range pr.outs {
		o[out.file.Path] = out.data
	}
	return o
}

// Apply writes a plan's changes under root, all or none: Prepare, then
// Commit. A file that changed since the plan read it, at either step, makes
// it write nothing and return a *ChangedError naming the file. The window
// between the last check and the renames is narrowed, not closed.
// cmd/mason's sync calls Prepare and Commit itself, so a step added here
// must be added there too.
func Apply(root string, p *Plan) error {
	pr, err := Prepare(root, p)
	if err != nil {
		return err
	}
	return pr.Commit()
}

// Prepare makes every edit in memory, and returns a *ChangedError naming the
// files that no longer have the checksum the plan read. It refuses to move a
// file to a path where something already is, naming both, and writes
// nothing.
func Prepare(root string, p *Plan) (*Prepared, error) {
	pr := &Prepared{}
	var changed ChangedError
	var taken []error
	for _, f := range slices.SortedFunc(maps.Keys(p.edits), func(a, b *graph.File) int { return strings.Compare(a.Path, b.Path) }) {
		e := p.edits[f]
		path := filepath.Join(root, filepath.FromSlash(f.Path))
		to := ""
		if e.to != "" {
			to = filepath.Join(root, filepath.FromSlash(e.to))
			if err := movedTo(f.Path, e.to, to); err != nil {
				taken = append(taken, err)
				continue
			}
		}
		var companions []string
		if to != "" {
			c, err := companionsOf(path)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", f.Path, err)
			}
			companions = c
			for _, c := range companions {
				if err := movedTo(f.Path+c, e.to+c, to+c); err != nil {
					taken = append(taken, err)
				}
			}
		}
		data, err := e.apply(path)
		if errors.Is(err, errChanged) {
			changed.Paths = append(changed.Paths, f.Path)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Path, err)
		}
		pr.outs = append(pr.outs, output{f, path, to, data, companions})
	}
	if len(taken) > 0 {
		return nil, errors.Join(taken...)
	}
	if len(changed.Paths) > 0 {
		return nil, &changed
	}
	return pr, nil
}

// companionsOf returns the files beside the file at path that are named after
// it, <name>.<more>, by what follows its name. They move with it.
func companionsOf(path string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	prefix := filepath.Base(path) + "."
	var out []string
	for _, d := range entries {
		if name := d.Name(); strings.HasPrefix(name, prefix) {
			out = append(out, strings.TrimPrefix(name, filepath.Base(path)))
		}
	}
	return out, nil
}

// movedTo returns an error naming both paths when something is already at
// to, the path (rel, relative to the workspace) the file at from moves to.
func movedTo(from, rel, to string) error {
	_, err := os.Lstat(to)
	switch {
	case err == nil:
		return fmt.Errorf("%s: can't move it to %s, which already exists; nothing written. Compare the two, keep one, and run mason sync again", from, rel)
	case errors.Is(err, fs.ErrNotExist):
		return nil
	default:
		return fmt.Errorf("%s: can't move it to %s: %w", from, rel, err)
	}
}

// Commit writes every prepared file, each through a temporary file. It reads
// every file again first, and if any has changed since the plan read it
// removes the temporary files and returns a *ChangedError, leaving every
// file as it was. It checks again that nothing has appeared where a file, or
// one named after it, moves. A file that moves is written at its new path,
// creating its folder, and then removed from its old one; the files named
// after it follow, and the old folder is removed once it is empty.
func (pr *Prepared) Commit() (err error) {
	type staged struct {
		output
		real, tmp string
	}
	var st []staged
	defer func() {
		if err != nil {
			for _, s := range st {
				os.Remove(s.tmp)
			}
		}
	}()
	for _, o := range pr.outs {
		real, tmp, err := stage(o.path, o.to, o.data)
		if tmp != "" {
			st = append(st, staged{o, real, tmp})
		}
		if err != nil {
			return err
		}
	}
	var changed ChangedError
	for _, s := range st {
		now, err := os.ReadFile(s.real)
		if err != nil {
			return err
		}
		if sha256.Sum256(now) != s.file.Sum {
			changed.Paths = append(changed.Paths, s.file.Path)
		}
	}
	if len(changed.Paths) > 0 {
		return &changed
	}
	for _, s := range st {
		if s.to != "" {
			rel := graph.MovedPath(s.file)
			if err := movedTo(s.file.Path, rel, s.to); err != nil {
				return err
			}
			for _, c := range s.companions {
				if err := movedTo(s.file.Path+c, rel+c, s.to+c); err != nil {
					return err
				}
			}
		}
	}
	for _, s := range st {
		if s.to == "" {
			if err := os.Rename(s.tmp, s.real); err != nil {
				return err
			}
			continue
		}
		if err := move(s.path, s.to, s.real, s.tmp); err != nil {
			return err
		}
		for _, c := range s.companions {
			if err := os.Rename(s.path+c, s.to+c); err != nil {
				return err
			}
		}
		os.Remove(filepath.Dir(s.path)) // only once it is empty; a folder still holding files stays
	}
	return nil
}

// move puts the record file at path, whose new content is staged in tmp, at
// to. A symlink stays a symlink: the file it points at (real) gets the new
// content, and a link to it, relative when the old one was, replaces the old
// link.
func move(path, to, real, tmp string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		if err := os.Rename(tmp, to); err != nil {
			return err
		}
		return os.Remove(path)
	}
	link, err := os.Readlink(path)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(link) {
		if link, err = filepath.Rel(filepath.Dir(to), filepath.Join(filepath.Dir(path), link)); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, real); err != nil {
		return err
	}
	if err := os.Symlink(link, to); err != nil {
		return err
	}
	return os.Remove(path)
}

var errChanged = errors.New("it changed after it was read; run the command again")

// apply returns the file with the edit made.
func (e *fileEdit) apply(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if sha256.Sum256(data) != e.file.Sum {
		return nil, errChanged
	}
	if e.onlyMoves() {
		return data, nil
	}
	h, err := splice.Edit(data)
	if err != nil {
		return nil, err
	}
	n := e.file.Node
	if e.revisions != nil {
		var entries []record.Out
		for _, r := range e.revisions {
			entries = append(entries, r.Out(n))
		}
		if v, ok := n.Fields.Get("revisions"); ok {
			h.Set("revisions", v.Rewrite(record.List(entries...)))
		} else {
			h.Set("revisions", record.Render("revisions", record.List(entries...)))
		}
	}
	if e.fp != nil {
		h.Set(registry.FixedFPField, record.Render(registry.FixedFPField, record.Quoted(e.fp.String())))
	}
	for _, field := range e.unlist {
		v, _ := n.Fields.Get(field)
		if items := v.Items(); len(items) == 0 {
			h.Remove(field)
		} else {
			h.Set(field, v.Rewrite(items[0].Out()))
		}
	}
	for _, field := range e.linkFields() {
		v, _ := n.Fields.Get(field)
		h.Set(field, v.Rewrite(e.linkField(field, v)))
	}
	for _, field := range slices.Sorted(maps.Keys(e.set)) {
		h.Set(field, e.set[field])
	}
	for _, field := range e.remove {
		h.Remove(field)
	}
	if e.body != nil {
		h.SetBody(*e.body)
	}
	return h.Bytes(), nil
}

// onlyMoves reports whether the edit moves the file and changes nothing in
// it, so the file moves byte for byte.
func (e *fileEdit) onlyMoves() bool {
	return e.to != "" && e.revisions == nil && e.fp == nil && len(e.links) == 0 && len(e.unlist) == 0 &&
		len(e.set) == 0 && len(e.remove) == 0 && e.body == nil
}

// linkFields lists the fields that hold a link being written.
func (e *fileEdit) linkFields() []string {
	var fields []string
	for edge := range e.links {
		if !slices.Contains(fields, edge.Name) {
			fields = append(fields, edge.Name)
		}
	}
	slices.Sort(fields)
	return fields
}

// linkField writes a link field as a list, or as one value when the field takes
// one link, writing the links in the plan with their state and leaving the rest as they were.
func (e *fileEdit) linkField(name string, field record.Value) record.Out {
	byPath := map[string]*graph.Edge{}
	for edge := range e.links {
		byPath[edge.Item.Path.String()] = edge
	}
	var items []record.Out
	for _, item := range field.Items() {
		edge, ok := byPath[item.Path.String()]
		if !ok {
			items = append(items, item.Out())
			continue
		}
		items = append(items, e.links[edge].Out(edge.To.Name).WithCommentsOf(item))
	}
	if len(items) == 1 && e.file.Type.SingleLink(name) {
		return items[0]
	}
	return record.List(items...)
}

// stage writes data to a temporary file beside the file at path, or beside to
// when the file moves there, with its permissions, and returns the real path
// (a symlink is followed, so the file it points at is the one changed, and
// the temporary file is beside it even when the link moves) and the
// temporary file's name. It creates to's folder. The name is returned with an
// error too, so the caller can remove it.
func stage(path, to string, data []byte) (real, tmp string, err error) {
	if real, err = filepath.EvalSymlinks(path); err != nil {
		return "", "", err
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", "", err
	}
	link, err := os.Lstat(path)
	if err != nil {
		return "", "", err
	}
	// A hidden name, so a crash can't leave a stray record, and a unique one,
	// so two processes never rename each other's file.
	dir := filepath.Dir(real)
	if to != "" {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return "", "", err
		}
		if link.Mode()&fs.ModeSymlink == 0 {
			dir = filepath.Dir(to)
		}
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(real)+".*.tmp")
	if err != nil {
		return "", "", err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = f.Chmod(info.Mode().Perm())
	}
	return real, f.Name(), errors.Join(err, f.Close())
}
