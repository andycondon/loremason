package buildrun

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// records finds the workspace that holds the run's records.
func (r *Run) records() (*workspace.Workspace, error) {
	w, err := workspace.Find(string(r.Workspace), string(r.Workspace))
	var unmarked *workspace.NotMarkedError
	if errors.As(err, &unmarked) {
		return nil, fmt.Errorf("this run's records are in %s, which no longer exists; restore that checkout, or set `workspace` in %s/%s to the checkout that now holds its records, and start the run again", r.Workspace, r.Folder, runFile)
	}
	return w, err
}

// Records loads the records of the run's workspace, read with types.
func (r *Run) Records(types *registry.Registry) (*graph.Graph, error) {
	w, err := r.records()
	if err != nil {
		return nil, err
	}
	g, _, err := graph.Load(w.Root, types, w.Config.Allow)
	return g, err
}

// Toolsets resolves the toolsets the run's workspace lists for its product,
// against the ones shipped.
func (r *Run) Toolsets(shipped toolset.Catalogue) (toolset.Product, error) {
	w, err := r.records()
	if err != nil {
		return toolset.Product{}, err
	}
	return toolset.ForProduct(string(r.Product), w.Config.Toolsets[string(r.Product)], shipped)
}

// BlockersOf reads what each of the run's tasks waits on from its record.
func (r *Run) BlockersOf(records *graph.Graph) Blockers {
	b := Blockers{}
	for _, t := range r.Tasks {
		if n := records.Node(string(t.Task)); n != nil {
			b[t.Task] = blockersOf(n)
		}
	}
	return b
}

func blockersOf(n *graph.Node) []RecordID {
	var ids []RecordID
	for _, e := range n.Links("blocked_by") {
		if e.Target != nil {
			ids = append(ids, RecordID(e.Target.ID))
		}
	}
	return ids
}

// Written is what writing a run's tasks leaves: the tasks, and the commands
// that test the product they change.
type Written struct {
	Tasks     []string `json:"tasks"`
	Suite     Command  `json:"suite"`
	SlowTests Command  `json:"slowTests"`
}

// SaveTasks adds the written tasks to the run, each waiting, and saves them
// with the test commands. It refuses them all when there is no full test
// suite command, or one of the tasks isn't an accepted task, waits on
// something outside the run that isn't done, or is in a circle of blockers. A
// task the run already has keeps its state.
func (r *Run) SaveTasks(records *graph.Graph, w Written) error {
	names := w.Tasks
	if len(names) == 0 {
		return errors.New("no tasks to save")
	}
	if strings.TrimSpace(string(w.Suite)) == "" {
		return errors.New("no `suite`: give the command that runs the product's full test suite")
	}
	in := map[RecordID]bool{}
	for _, t := range r.Tasks {
		in[t.Task] = true
	}
	var added []*graph.Node
	for _, name := range names {
		n, err := records.Lookup(name)
		if err != nil {
			return err
		}
		if in[RecordID(n.ID)] {
			continue
		}
		if n.Type().Name != "task" {
			return fmt.Errorf("%s is a %s, not a task", n.ID, n.Type().Name)
		}
		if n.Status() != "accepted" {
			return fmt.Errorf("%s is %s; a build run builds accepted tasks", n.ID, n.Status())
		}
		in[RecordID(n.ID)] = true
		added = append(added, n)
	}
	for _, n := range added {
		for _, e := range n.Links("blocked_by") {
			switch {
			case e.Target == nil:
				return fmt.Errorf("%s is blocked by %s, which names no record", n.ID, e.To.Name)
			case !in[RecordID(e.Target.ID)] && e.Target.Work() != graph.WorkFinished:
				return fmt.Errorf("%s is blocked by %s, which is outside the run and isn't done", n.ID, e.Target.ID)
			}
		}
	}
	all := r.Tasks
	var fresh []*TaskState
	for _, n := range added {
		fresh = append(fresh, &TaskState{Task: RecordID(n.ID), Status: Waiting})
	}
	r.Tasks = append(all[:len(all):len(all)], fresh...)
	order, err := r.InOrder(r.BlockersOf(records))
	if err != nil {
		r.Tasks = all
		return err
	}
	r.Suite, r.SlowTests = w.Suite, w.SlowTests
	if err := r.store().SaveRun(r); err != nil {
		return err
	}
	// The tasks are written in build order.
	fresh = fresh[:0]
	for _, t := range order {
		if !slices.Contains(all, t) {
			fresh = append(fresh, t)
		}
	}
	slices.SortFunc(r.Tasks, func(a, b *TaskState) int { return strings.Compare(string(a.Task), string(b.Task)) })
	return r.store().SaveNewTasks(fresh)
}
