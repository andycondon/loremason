package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/words"
	"github.com/andycondon/loremason/internal/workspace"
)

var gateCmd = &cli.Command{
	Name:    "gate",
	Summary: "say whether a task may be planned or built: print its content and exit 0 when it may go ahead (accepted, and its code model accepted if it has had one), else print why not and exit 1",
	Detail: "A task that has had a code model (a plan derived from it, in any status) passes only when one is accepted " +
		"and its link to the task is pinned by mason sync and needs no re-check (for example, the task hasn't been revised since). " +
		"A task that never had one passes on its status.",
	Args:  []string{"task ID or issue address"},
	Setup: func(*flag.FlagSet) cli.Action { return queryIn(runGate) },
}

// refusalKind is why mason gate refuses.
type refusalKind int

const (
	notATask         refusalKind = iota + 1 // "dec_x is a decision, which has no progress, so it isn't planned or built" (the record's own type)
	notAccepted                             // "task_x (Title) is proposed, not accepted"
	noRecordTracks                          // "no task record tracks <address>"
	recordsTrack                            // "2 task records track <address>: task_a (A) is rejected, task_b (B) is superseded"
	unread                                  // "task_x is accepted, but its issue <address> couldn't be read: <Why>"
	deleted                                 // "task_x is accepted, but its issue <address> was deleted: <Shown.Notice>; the copy held isn't used"
	notAnAddress                            // "<arg> isn't a record ID or an issue address"
	modelNotAccepted                        // "task_x (T) has no accepted code model: plan_a (P) is proposed; accept it to build the task"
	modelsOutOfForce                        // "task_x (T) has no code model in force: plan_a (P) is rejected; draft a new one with foreman:draft-change-contract and accept it"
	modelRecheck                            // "task_x (T)'s code model needs a re-check: plan_a derived_from task_x (stale); run loremason:recheck on that link"
	modelUnpinned                           // "task_x (T)'s code model isn't pinned to it yet: plan_a derived_from task_x; run mason sync, then mason gate again"
	outOfForce                              // the one task tracking an issue address is out of force; worded as notAccepted
)

// The error values of gate's issue-address refusals. A *refusal of one of
// those kinds is its kind's value for errors.Is (refusal.Is); the other kinds
// have none.
var (
	errNoRecordTracks = errors.New("no task record tracks the issue address")
	errOutOfForce     = errors.New("the task record tracking the issue address is out of force")
	errRecordsTrack   = errors.New("more than one task record tracks the issue address")
	errNotAnAddress   = errors.New("the argument isn't a record ID or an issue address")
)

// value is the error value of an issue-address refusal kind, or nil for the
// other kinds.
func (k refusalKind) value() error {
	switch k {
	case noRecordTracks:
		return errNoRecordTracks
	case outOfForce:
		return errOutOfForce
	case recordsTrack:
		return errRecordsTrack
	case notAnAddress:
		return errNotAnAddress
	default:
		return nil
	}
}

// refusal is mason gate's answer when the task may not be planned or
// built. Error is the one line the agents quote.
type refusal struct {
	kind   refusalKind
	task   index.Summary   // the record checked; zero for noRecordTracks and recordsTrack
	url    string          // the issue address, for the kinds about one
	arg    string          // notAnAddress: the argument as given
	why    string          // unread: Reading.Why
	notice string          // deleted: Reading.Shown.Notice
	tasks  []index.Summary // recordsTrack: each record, by ID
	models codeModels      // the code-model kinds: the plans named, by ID
	edge   string          // modelRecheck and modelUnpinned: the code model's edge to the task, for naming each link
}

// Is reports whether target is the error value of r's kind (refusalKind.value).
func (r *refusal) Is(target error) bool {
	v := r.kind.value()
	return v != nil && v == target
}

func (r *refusal) Error() string {
	switch r.kind {
	case notATask:
		return fmt.Sprintf("%s is %s, which has no progress, so it isn't planned or built", r.task.ID, words.Article(r.task.Type))
	case notAccepted, outOfForce:
		return fmt.Sprintf("%s (%s) is %s, not accepted", r.task.ID, r.task.Title, r.task.Status)
	case noRecordTracks:
		return fmt.Sprintf("no task record tracks %s", r.url)
	case recordsTrack:
		parts := make([]string, len(r.tasks))
		for i, t := range r.tasks {
			parts[i] = fmt.Sprintf("%s (%s) is %s", t.ID, t.Title, t.Status)
		}
		return words.Plural(len(r.tasks), "task record") + " track " + r.url + ": " + strings.Join(parts, ", ")
	case unread:
		return fmt.Sprintf("%s is accepted, but its issue %s couldn't be read: %s", r.task.ID, r.url, r.why)
	case deleted:
		return fmt.Sprintf("%s is accepted, but its issue %s was deleted: %s; the copy held isn't used", r.task.ID, r.url, r.notice)
	case notAnAddress:
		return fmt.Sprintf("%s isn't a record ID or an issue address", r.arg)
	case modelNotAccepted:
		it := "it"
		if r.models.inForce() > 1 {
			it = "one"
		}
		return fmt.Sprintf("%s (%s) has no accepted code model: %s; accept %s to build the task", r.task.ID, r.task.Title, r.models.statuses(), it)
	case modelsOutOfForce:
		return fmt.Sprintf("%s (%s) has no code model in force: %s; draft a new one with foreman:draft-change-contract and accept it", r.task.ID, r.task.Title, r.models.statuses())
	case modelRecheck:
		parts := make([]string, len(r.models))
		for i, m := range r.models {
			parts[i] = fmt.Sprintf("%s %s %s (%s)", m.plan.ID, r.edge, r.task.ID, concernReasons(m.concerns, r.task))
		}
		link := "that link"
		if len(parts) > 1 {
			link = "those links"
		}
		return fmt.Sprintf("%s (%s)'s code model needs a re-check: %s; run loremason:recheck on %s", r.task.ID, r.task.Title, strings.Join(parts, ", "), link)
	case modelUnpinned:
		parts := make([]string, len(r.models))
		for i, m := range r.models {
			parts[i] = fmt.Sprintf("%s %s %s", m.plan.ID, r.edge, r.task.ID)
		}
		return fmt.Sprintf("%s (%s)'s code model isn't pinned to it yet: %s; run mason sync, then mason gate again", r.task.ID, r.task.Title, strings.Join(parts, ", "))
	default:
		return fmt.Sprintf("refusal(%d)", int(r.kind))
	}
}

// gateTask resolves arg to the one record it names, by x.Show. When
// p.Address(arg) is ok, the record is found through tracking: the one in
// force tracking it; else, when none in force do, an outOfForce refusal for
// the one out of force, or recordsTrack for more; noRecordTracks only when
// none do at all; and recordsTrack for two or more in force. Otherwise arg
// itself goes to x.Show as a record ID, sub-record ID or alias. When Show
// returns *index.NotFoundError and arg holds "/" or "#", the refusal is
// notAnAddress; otherwise the NotFoundError stands. judge decides whether
// the record is a task.
func gateTask(x *index.Index, p observe.Provider, arg string) (*index.Detail, error) {
	id := arg
	if url, ok := p.Address(arg); ok {
		inForce, closed, err := tracking(x, p, url)
		if err != nil {
			return nil, err
		}
		summaries := func(ts []index.Tracked) []index.Summary {
			out := make([]index.Summary, len(ts))
			for i, t := range ts {
				out[i] = t.Task
			}
			return out
		}
		switch {
		case len(inForce) == 1:
			id = inForce[0].Task.ID
		case len(inForce) > 1:
			return nil, &refusal{kind: recordsTrack, url: url, tasks: summaries(inForce)}
		case len(closed) == 1:
			return nil, &refusal{kind: outOfForce, task: closed[0].Task, url: url}
		case len(closed) > 1:
			return nil, &refusal{kind: recordsTrack, url: url, tasks: summaries(closed)}
		default:
			return nil, &refusal{kind: noRecordTracks, url: url}
		}
	}
	d, err := x.Show(id)
	if err != nil {
		var nf *index.NotFoundError
		if errors.As(err, &nf) && strings.ContainsAny(arg, "/#") {
			return nil, &refusal{kind: notAnAddress, arg: arg}
		}
		return nil, err
	}
	return d, nil
}

// tracking returns the promoted tasks whose issue is at url (already
// canonical from p.Address): each Held Shown.URL, and each link url put
// through p.Address, compared with it ignoring case (strings.EqualFold, as
// issuecache.Entry.Location does). inForce and closed are x.TrackedAll()
// split on Tracked.Gone. It asks no one.
func tracking(x *index.Index, p observe.Provider, url string) (inForce, closed []index.Tracked, err error) {
	all, err := x.TrackedAll()
	if err != nil {
		return nil, nil, err
	}
	if len(all) == 0 {
		return nil, nil, nil
	}
	ts := make([]observe.Target, len(all))
	for i, t := range all {
		ts[i] = t.Target()
	}
	rep := p.Held(ts)
	for _, t := range all {
		tracks := false
		if sh, ok := rep.Shown[t.Task.ID]; ok && sh.URL != "" && strings.EqualFold(sh.URL, url) {
			tracks = true
		} else if u, ok := p.Address(t.URL); ok && strings.EqualFold(u, url) {
			tracks = true
		}
		switch {
		case !tracks:
		case t.Gone:
			closed = append(closed, t)
		default:
			inForce = append(inForce, t)
		}
	}
	return inForce, closed, nil
}

// accepted is the status that opens the gate, for a task and its code model.
const accepted = "accepted"

// codeModel is a record of the task type's CodeModel.Type linking to the
// task by its Edge (a plan derived from it), as the gate weighs it.
type codeModel struct {
	plan     index.Summary
	concerns graph.Concern // the link's; 0 when it holds
	pinned   bool          // the link is pinned to a revision of the task; until sync pins it, nothing seals the task against it
	inForce  bool          // the plan's type lists its status as neither closed nor fallen
}

// codeModels are a task's code models, by plan ID.
type codeModels []codeModel

// codeModelsOf picks in's links by cm.Edge from records of cm.Type, cm being
// the task type's CodeModel, and asks reg's type for each whether it is in
// force. A nil cm gives no code models.
func codeModelsOf(in []index.Link, cm *registry.InboundEdge, reg *registry.Registry) codeModels {
	if cm == nil {
		return nil
	}
	var out codeModels
	for _, l := range in {
		if l.Field != cm.Edge || l.Other.Type != cm.Type {
			continue
		}
		m := codeModel{plan: l.Other, concerns: l.Concerns, pinned: l.Pin != nil, inForce: true}
		if t := reg.Types[l.Other.Type]; t != nil {
			m.inForce = !t.IsClosed(l.Other.Status) && !t.IsFallen(l.Other.Status)
		}
		out = append(out, m)
	}
	slices.SortStableFunc(out, func(a, b codeModel) int { return strings.Compare(a.plan.ID, b.plan.ID) })
	return out
}

// verdict is nil when the task may go on: it has no code model, or an
// accepted one whose link is pinned and holds. Otherwise, in this order:
// modelUnpinned when an accepted one's link holds but isn't pinned yet,
// naming each such link; modelRecheck when an accepted one exists, naming
// each accepted plan's link that needs a re-check and its concerns;
// modelNotAccepted when one is in force; modelsOutOfForce when none is. The
// last two name every plan. edge is the code model's edge to the task, for
// naming links.
func (ms codeModels) verdict(task index.Summary, edge string) *refusal {
	if len(ms) == 0 {
		return nil
	}
	var unpinned, recheck codeModels
	for _, m := range ms {
		switch {
		case m.plan.Status != accepted:
		case m.concerns != 0:
			recheck = append(recheck, m)
		case !m.pinned:
			unpinned = append(unpinned, m)
		default:
			return nil
		}
	}
	switch {
	case len(unpinned) > 0:
		return &refusal{kind: modelUnpinned, task: task, models: unpinned, edge: edge}
	case len(recheck) > 0:
		return &refusal{kind: modelRecheck, task: task, models: recheck, edge: edge}
	case ms.inForce() > 0:
		return &refusal{kind: modelNotAccepted, task: task, models: ms}
	default:
		return &refusal{kind: modelsOutOfForce, task: task, models: ms}
	}
}

// inForce counts the code models in force.
func (ms codeModels) inForce() int {
	n := 0
	for _, m := range ms {
		if m.inForce {
			n++
		}
	}
	return n
}

// statuses names each plan with its title and status: "plan_a (P) is proposed, plan_b (Q) is rejected".
func (ms codeModels) statuses() string {
	parts := make([]string, len(ms))
	for i, m := range ms {
		parts[i] = fmt.Sprintf("%s (%s) is %s", m.plan.ID, m.plan.Title, m.plan.Status)
	}
	return strings.Join(parts, ", ")
}

// judge decides for task, whose registry type is typ: a notATask refusal
// when typ.Progress is nil (the work type is the one with progress in
// types.yaml), notAccepted when its status isn't accepted, then the refusal
// models.verdict gives, asking read nothing; for an accepted promoted task
// whose code models pass, read once: a *refusal when From
// is FromNothing (unread), else when Shown.NotFound is set (deleted);
// otherwise exit 0, with a note when From is FromHeld. It returns the
// reading to print, nil for a task that isn't promoted.
func judge(task index.Summary, typ *registry.Type, models codeModels, tracked *index.Tracked, read func(observe.Target) observe.Reading) (*observe.Reading, error) {
	if typ == nil || typ.Progress == nil {
		return nil, &refusal{kind: notATask, task: task}
	}
	if task.Status != accepted {
		return nil, &refusal{kind: notAccepted, task: task}
	}
	edge := ""
	if typ.CodeModel != nil {
		edge = typ.CodeModel.Edge
	}
	if r := models.verdict(task, edge); r != nil {
		return nil, r
	}
	if tracked == nil {
		return nil, nil
	}
	r := read(tracked.Target())
	addr := r.URL
	if addr == "" {
		addr = tracked.URL
	}
	if r.From == observe.FromNothing {
		return nil, &refusal{kind: unread, task: task, url: addr, why: r.Why}
	}
	if r.NotFound {
		return nil, &refusal{kind: deleted, task: task, url: addr, notice: r.Notice}
	}
	return &r, nil
}

// runGate is mason gate's action, run inside queryIn: it asks the tracker only through p, and only for an accepted promoted task whose code model passes, and writes nothing.
func runGate(_ *workspace.Workspace, x *index.Index, p observe.Provider, args []string, w io.Writer) error {
	d, err := gateTask(x, p, args[0])
	if err != nil {
		return err
	}
	var tracked *index.Tracked
	t, ok, err := x.TrackedTask(d.ID)
	if err != nil {
		return err
	}
	if ok {
		tracked = &t
	}
	reg := types()
	typ := reg.Types[d.Type]
	var models codeModels
	if typ != nil {
		models = codeModelsOf(d.In, typ.CodeModel, reg)
	}
	r, err := judge(d.Summary, typ, models, tracked, func(t observe.Target) observe.Reading {
		return p.Read(context.Background(), t)
	})
	if err != nil {
		return err
	}
	title, body := d.Title, d.Body
	if r != nil {
		title, body = r.Title, r.Body
	}
	fmt.Fprintln(w, words.RecordLine(d.ID, d.Type, d.Status, title))
	if r != nil {
		fmt.Fprintln(w, "issue  "+r.URL)
		if r.MovedFrom != "" {
			fmt.Fprintln(w, "moved from  "+r.MovedFrom)
		}
		fmt.Fprintln(w, "state  "+r.State)
		if r.From == observe.FromHeld {
			fmt.Fprintln(w, "note  "+r.Notice)
		}
	}
	if body = strings.TrimSpace(body); body != "" {
		fmt.Fprintf(w, "\n%s\n", body)
	}
	return nil
}
