package buildrun

import (
	"fmt"
	"slices"
)

// Blockers is what each task waits on: the tasks its blocked_by links name.
type Blockers map[RecordID][]RecordID

// Order returns tasks in build order: each after the ones among tasks that
// block it, and otherwise by ID. A blocker outside tasks doesn't count. It
// fails when some of tasks block each other in a circle, naming them.
func Order(tasks []RecordID, blockers Blockers) ([]RecordID, error) {
	ids := slices.Compact(slices.Sorted(slices.Values(tasks)))
	in := map[RecordID]bool{}
	for _, id := range ids {
		in[id] = true
	}
	var order, path []RecordID
	placed := map[RecordID]bool{}
	var place func(RecordID) error
	place = func(id RecordID) error {
		if placed[id] {
			return nil
		}
		if i := slices.Index(path, id); i >= 0 {
			return fmt.Errorf("these tasks block each other in a circle: %s", joined(path[i:]))
		}
		path = append(path, id)
		for _, b := range slices.Sorted(slices.Values(blockers[id])) {
			if in[b] {
				if err := place(b); err != nil {
					return err
				}
			}
		}
		path = path[:len(path)-1]
		placed[id] = true
		order = append(order, id)
		return nil
	}
	for _, id := range ids {
		if err := place(id); err != nil {
			return nil, err
		}
	}
	return order, nil
}

// Task returns the run's task with this ID.
func (r *Run) Task(id RecordID) (*TaskState, error) {
	for _, t := range r.Tasks {
		if t.Task == id {
			return t, nil
		}
	}
	return nil, fmt.Errorf("%s isn't a task of run %s", id, r.ID)
}

// InOrder returns the run's tasks in build order (Order).
func (r *Run) InOrder(blockers Blockers) ([]*TaskState, error) {
	ids := make([]RecordID, len(r.Tasks))
	for i, t := range r.Tasks {
		ids[i] = t.Task
	}
	order, err := Order(ids, blockers)
	if err != nil {
		return nil, err
	}
	tasks := make([]*TaskState, len(order))
	for i, id := range order {
		tasks[i], _ = r.Task(id)
	}
	return tasks, nil
}

// Next returns the next task to build: the first in build order that is
// building or in review and whose blockers in the run are all finished, and
// with none, the first that is neither finished nor stopped and whose blockers
// are. It is nil when there is none. A blocker outside the run was done when
// the tasks were saved.
func (r *Run) Next(blockers Blockers) (*TaskState, error) {
	tasks, err := r.InOrder(blockers)
	if err != nil {
		return nil, err
	}
	var next *TaskState
	for _, t := range tasks {
		if t.Status == Finished || t.Status == Stopped || r.unfinishedBlocker(blockers, t.Task) != nil {
			continue
		}
		// A run started again can hold a half-built task that comes after
		// one still to plan, and only the half-built one can be built.
		if t.beingBuilt() {
			return t, nil
		}
		if next == nil {
			next = t
		}
	}
	return next, nil
}

// Ahead returns the task to plan while the one Next names is built: the task
// Next would name if that one were finished, when it is waiting or planning.
// It is nil when that task has its plan already, or there is none. It changes
// nothing.
func (r *Run) Ahead(blockers Blockers) (*TaskState, error) {
	next, err := r.Next(blockers)
	if err != nil || next == nil {
		return nil, err
	}
	done := *next
	done.Status = Finished
	after := *r
	after.Tasks = slices.Clone(r.Tasks)
	after.Tasks[slices.Index(r.Tasks, next)] = &done
	ahead, err := after.Next(blockers)
	if err != nil || ahead == nil || (ahead.Status != Waiting && ahead.Status != Planning) {
		return nil, err
	}
	return ahead, nil
}

// beingBuilt reports whether the task's code is being written: it is building
// or in review.
func (t *TaskState) beingBuilt() bool {
	return t.Status == Building || t.Status == InReview
}

// unfinishedBlocker returns a task of the run that blocks id and isn't
// finished, or nil.
func (r *Run) unfinishedBlocker(blockers Blockers, id RecordID) *TaskState {
	for _, b := range blockers[id] {
		if t, err := r.Task(b); err == nil && t.Status != Finished {
			return t
		}
	}
	return nil
}

// Held is a task not yet being built that a stopped one holds back.
type Held struct {
	Task RecordID   `json:"task"`
	By   []RecordID `json:"by"` // the stopped tasks it waits on, directly or through others
}

// HeldBack lists the waiting, planning and planned tasks that a stopped task
// holds back, directly or through another, in build order.
func (r *Run) HeldBack(blockers Blockers) ([]Held, error) {
	tasks, err := r.InOrder(blockers)
	if err != nil {
		return nil, err
	}
	by := map[RecordID][]RecordID{} // the stopped tasks behind each task, itself when stopped
	var held []Held
	for _, t := range tasks {
		if t.Status == Stopped {
			by[t.Task] = []RecordID{t.Task}
			continue
		}
		if t.Status != Waiting && t.Status != Planning && t.Status != Planned {
			continue
		}
		var behind []RecordID
		for _, b := range blockers[t.Task] {
			behind = append(behind, by[b]...)
		}
		if len(behind) == 0 {
			continue
		}
		slices.Sort(behind)
		by[t.Task] = slices.Compact(behind)
		held = append(held, Held{Task: t.Task, By: by[t.Task]})
	}
	return held, nil
}
