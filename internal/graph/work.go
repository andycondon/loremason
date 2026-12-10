package graph

import (
	"fmt"
	"slices"
)

// Work is how a record stands as something a task can wait on through
// blocked_by. It is judged from the graph alone; a tracked record's state
// lives with its provider. The index stores its value, so reordering or
// renumbering the constants needs an index SchemaVersion bump.
type Work uint8

const (
	WorkNone       Work = iota + 1 // in force, its type declares no progress, and it isn't tracked: it never finishes (a decision, a question)
	WorkGone                       // not in force (InForce false): closed or fallen
	WorkTracked                    // in force and tracked elsewhere (Tracked): its provider says whether it is closed
	WorkUnfinished                 // in force, its Progress not one of its type's done values
	WorkFinished                   // in force, its Progress one of its type's done values
)

// Work returns how n stands, testing in this order: not in force, then
// tracked, then whether its type declares progress, then its progress
// against the type's done values (Type.Progress.Done).
func (n *Node) Work() Work {
	if !n.InForce() {
		return WorkGone
	}
	if n.Tracked() {
		return WorkTracked
	}
	spec := n.Type().Progress
	if spec == nil {
		return WorkNone
	}
	if slices.Contains(spec.Done, n.Progress()) {
		return WorkFinished
	}
	return WorkUnfinished
}

// Valid reports whether w is one of the constants above.
func (w Work) Valid() bool { return w >= WorkNone && w <= WorkFinished }

// Done reports whether work that stands as w is finished: WorkFinished, or
// WorkTracked and closed (its provider holds it as closed). It is the one
// home for finished work; index's judge calls it, for blockers and the
// spec's works.
func (w Work) Done(closed bool) bool {
	return w == WorkFinished || (w == WorkTracked && closed)
}

// String is the constant's name without Work, lower case ("none", "gone",
// ...), for test failures.
func (w Work) String() string {
	switch w {
	case WorkNone:
		return "none"
	case WorkGone:
		return "gone"
	case WorkTracked:
		return "tracked"
	case WorkUnfinished:
		return "unfinished"
	case WorkFinished:
		return "finished"
	}
	return fmt.Sprintf("Work(%d)", uint8(w))
}
