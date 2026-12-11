package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/words"
	"github.com/andycondon/loremason/internal/workspace"
)

var gateCmd = &cli.Command{
	Name:    "gate",
	Summary: "say whether a task may be planned or built: print its content and exit 0 when it is an accepted task, else print why not and exit 1",
	Args:    []string{"task ID or issue address"},
	Setup:   func(*flag.FlagSet) cli.Action { return queryIn(runGate) },
}

// refusalKind is why mason gate refuses.
type refusalKind int

const (
	notATask       refusalKind = iota + 1 // "dec_x is a decision, which has no progress, so it isn't planned or built" (the record's own type)
	notAccepted                           // "task_x (Title) is proposed, not accepted"
	noRecordTracks                        // "no task record tracks <address>"
	recordsTrack                          // "2 task records track <address>: task_a (A) is rejected, task_b (B) is superseded"
	unread                                // "task_x is accepted, but its issue <address> couldn't be read: <Why>"
	deleted                               // "task_x is accepted, but its issue <address> was deleted: <Shown.Notice>; the copy held isn't used"
	notAnAddress                          // "<arg> isn't a record ID or an issue address"
)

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
}

func (r *refusal) Error() string {
	switch r.kind {
	case notATask:
		return fmt.Sprintf("%s is %s, which has no progress, so it isn't planned or built", r.task.ID, words.Article(r.task.Type))
	case notAccepted:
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
	default:
		return fmt.Sprintf("refusal(%d)", int(r.kind))
	}
}

// gateTask resolves arg to the one record it names, by x.Show. When
// p.Address(arg) is ok, the record is found through tracking: the one in
// force tracking it; else, when none in force do, a notAccepted refusal for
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
			return nil, &refusal{kind: notAccepted, task: closed[0].Task}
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

// accepted is the status that opens the gate.
const accepted = "accepted"

// judge decides for task, whose registry type is typ: a notATask refusal
// when typ.Progress is nil (the work type is the one with progress in
// types.yaml), notAccepted when its status isn't accepted, asking read
// nothing; for an accepted promoted task, read once: a *refusal when From
// is FromNothing (unread), else when Shown.NotFound is set (deleted);
// otherwise exit 0, with a note when From is FromHeld. It returns the
// reading to print, nil for a task that isn't promoted.
func judge(task index.Summary, typ *registry.Type, tracked *index.Tracked, read func(observe.Target) observe.Reading) (*observe.Reading, error) {
	if typ == nil || typ.Progress == nil {
		return nil, &refusal{kind: notATask, task: task}
	}
	if task.Status != accepted {
		return nil, &refusal{kind: notAccepted, task: task}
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

// runGate is mason gate's action, run inside queryIn: it asks the tracker only through p, and only for an accepted promoted task, and writes nothing.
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
	r, err := judge(d.Summary, types().Types[d.Type], tracked, func(t observe.Target) observe.Reading {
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
