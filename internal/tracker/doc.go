// Package tracker is how loremason talks about work that lives in an issue
// tracker instead of the graph: the types a tracker deals in, and the checks
// that apply before a task's content is copied out. It knows nothing of the
// graph's records. Tracker implementations live in sub-packages, such as
// tracker/github. GitHub is the one tracker, so the wording here names GitHub
// and gh.
package tracker
