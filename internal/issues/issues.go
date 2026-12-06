// Package issues says how each promoted task's issue stands: the settings a
// run uses, what a view prints for each task (Shown and its Notice), the
// promoted section of where (Overlay), and what a re-check shows
// (Acknowledgement). Views call it to refresh and show, and re-check calls it
// for Acknowledgement. It imports index, never the reverse.
package issues

import (
	"fmt"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/tracker"
	"github.com/andycondon/loremason/internal/workspace"
)

// Timeout is how long a whole refresh may take; it is fixed, not a config key.
const Timeout = 5 * time.Second

// timeout returns how long the refresh may take: Settings.Timeout, or Timeout when that isn't positive.
func (s Settings) timeout() time.Duration {
	if s.Timeout <= 0 {
		return Timeout
	}
	return s.Timeout
}

// FetchEnv is the environment variable that turns fetching on or off for one run.
const FetchEnv = "LOREMASON_ISSUES_FETCH"

// Settings is how one run treats the issue cache.
type Settings struct {
	Expiry  time.Duration    // how long a fetched issue is used before GitHub is asked again
	Off     bool             // true when GitHub must not be asked
	OffWhy  string           // why Off is true, as a person reads it
	Timeout time.Duration    // how long the whole refresh may take
	Now     func() time.Time // the clock
}

// SettingsFor returns the settings for this run: the workspace's issues config, with FetchEnv (read through getenv) winning when set. A FetchEnv other than on or off is an error.
func SettingsFor(w *workspace.Workspace, getenv func(string) string) (Settings, error) {
	s := Settings{Expiry: w.Config.Issues.ExpiryOrDefault(), Timeout: Timeout, Now: time.Now}
	if env := getenv(FetchEnv); env != "" {
		off, err := workspace.ParseFetch(env)
		if err != nil {
			return Settings{}, fmt.Errorf("%s: %w", FetchEnv, err)
		}
		s.Off = off
		if off {
			s.OffWhy = FetchEnv + "=off"
		}
	} else if w.Config.Issues.FetchOff() {
		s.Off, s.OffWhy = true, "fetch: off in .loremason/config.yaml"
	}
	return s, nil
}

// Refresher refreshes the issue cache for a workspace's promoted tasks: its
// Refresh method asks the Tracker about the tasks whose cached copy has
// expired, writes the answers under Root, and returns what a view prints.
type Refresher struct {
	Root     string          // the workspace root, where the cache lives
	Tracker  tracker.Tracker // what is asked about issues
	Settings Settings
}

// Run is what one refresh found.
type Run struct {
	Shown     map[string]Shown // what a view prints, by task ID
	Failures  []*tracker.Error // one per kind of failure in the run; word them with FailureLines
	FirstAcks []FirstAck       // acknowledged copies this run saw for the first time
	Wrote     bool             // the run wrote to the issue cache
	Warnings  []string         // things the run couldn't do but the views still answered, such as a cache it couldn't write; one line each
	timeout   time.Duration    // the deadline the run used, for wording NotReached
}

// FailureLines words each failure for people. A NotReached failure says the
// deadline the run used, as the per-task notice does.
func (r *Run) FailureLines() []string {
	out := make([]string, len(r.Failures))
	for i, f := range r.Failures {
		out[i] = withTimeout(f.Error(), f.Kind, r.timeout)
	}
	return out
}

// withTimeout appends the deadline d to s when kind is NotReached.
func withTimeout(s string, kind tracker.ErrorKind, d time.Duration) string {
	if kind != tracker.NotReached {
		return s
	}
	return fmt.Sprintf("%s (%s)", s, d)
}

// FirstAck is a task whose acknowledged copy was first seen by this run.
type FirstAck struct {
	Task string
	FP   fingerprint.FP
	Gone bool // the task is no longer in force, so RecordFirstAcks leaves it alone
}

// NoticeKind is what a view says about a task's issue beside its content.
type NoticeKind int

const (
	// NoNotice means the issue is current.
	NoNotice NoticeKind = iota
	// Stale means GitHub couldn't be asked and a cached copy is shown.
	Stale
	// NeverFetched means the issue was never fetched and the frozen title is shown.
	NeverFetched
	// NotFound means GitHub said the issue isn't there.
	NotFound
	// Off means fetching is off.
	Off
	// NotAnAddress means the task's link isn't an issue address.
	NotAnAddress
)

// Notice is a view's remark about a task's issue.
type Notice struct {
	Kind NoticeKind
	Age  time.Duration // how old the cached copy is: Stale, NotFound, Off (zero when never fetched)
	Why  string        // Stale and NeverFetched: why GitHub couldn't be asked (a tracker.ErrorKind's phrase, with the deadline for NotReached, as in "GitHub couldn't be reached in time (5s)"); Off: Settings.OffWhy
}

// String words the notice for people; it is empty for NoNotice.
func (n Notice) String() string {
	switch n.Kind {
	case Stale:
		return "shown from the copy fetched " + Ago(n.Age) + "; " + n.Why
	case NeverFetched:
		return "its content couldn't be fetched (" + n.Why + "); shown with the title it was promoted with"
	case NotFound:
		return "the issue couldn't be found or read (checked " + Ago(n.Age) + ")"
	case Off:
		if n.Age > 0 {
			return "not fetched: fetching is off (" + n.Why + "); shown from the copy fetched " + Ago(n.Age)
		}
		return "not fetched: fetching is off (" + n.Why + "); shown with the title it was promoted with"
	case NotAnAddress:
		return "its issue link isn't an issue address, so it wasn't fetched"
	}
	return ""
}

// Shown is what a view prints for a task.
type Shown struct {
	Title, Body string
	State       tracker.State // "" when there is no fetched content: never fetched, or NotFound
	URL         string        // where the issue is now
	MovedFrom   string        // the graph's url, when the issue has moved; "" otherwise
	Notice      Notice
}

// HasContent reports whether s shows fetched content of an issue that was
// found, as opposed to a frozen title or a NotFound entry; it is true exactly
// when State is set.
func (s Shown) HasContent() bool { return s.State != "" }

// Listed is a promoted task with what to print for its issue.
type Listed struct {
	Task  index.Summary
	Shown Shown
}

// Overlay returns the promoted section of v with each task's issue shown: its
// title, URL, state and notice. Tasks whose issue is closed are dropped. A
// task with nothing in run is shown with the title it was promoted with. run
// may be nil.
func Overlay(v *index.View, run *Run) []Listed {
	var out []Listed
	for _, p := range v.Promoted {
		var s Shown
		ok := false
		if run != nil {
			s, ok = run.Shown[p.Task.ID]
		}
		if !ok {
			s = Shown{Title: p.Task.Title, URL: p.URL}
		}
		if s.State == tracker.Closed {
			continue
		}
		out = append(out, Listed{Task: p.Task, Shown: s})
	}
	return out
}

// Ago words a duration as people read an age: "just now" under a minute, then "12m ago", "3h ago" (under 48h), "2d ago".
func Ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
}
