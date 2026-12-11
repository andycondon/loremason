// Package issues says how each promoted task's issue stands: the settings a
// run uses, what a view prints for each task (Shown and its Notice), and the
// GitHub provider (Provider) that reports in observe's words. It imports
// observe; the core reaches it only through observe.Provider.
package issues

import (
	"fmt"
	"time"

	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/tracker"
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

// Settings is how one run treats the issue cache.
type Settings struct {
	Expiry  time.Duration    // how long a fetched issue is used before GitHub is asked again
	Off     bool             // true when GitHub must not be asked
	OffWhy  string           // why Off is true, as a person reads it
	Timeout time.Duration    // how long the whole refresh may take
	Now     func() time.Time // the clock; the caller sets it
}

// SettingsFrom returns the settings a run starts from: the workspace's issues config, with fetching off when the config says so.
func SettingsFrom(cfg workspace.IssuesConfig) Settings {
	s := Settings{Expiry: cfg.ExpiryOrDefault(), Timeout: Timeout}
	if cfg.FetchOff() {
		s.Off, s.OffWhy = true, "fetch: off in .loremason/config.yaml"
	}
	return s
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
	Shown     map[string]Shown   // what a view prints, by task ID
	Failures  []*tracker.Error   // one per kind of failure in the run; word them with FailureLines
	FirstAcks []observe.FirstAck // acknowledged copies this run saw for the first time
	Wrote     bool               // the run wrote to the issue cache
	Warnings  []string           // things the run couldn't do but the views still answered, such as a cache it couldn't write; one line each
	timeout   time.Duration      // the deadline the run used, for wording NotReached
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
	// Held means a held copy is shown without asking anyone (Provider.Held).
	Held
)

// Notice is a view's remark about a task's issue.
type Notice struct {
	Kind NoticeKind
	Age  time.Duration // how old the cached copy is: Stale, NotFound, Off, Held (zero when never fetched)
	Why  string        // Stale and NeverFetched: why GitHub couldn't be asked (a tracker.ErrorKind's phrase, with the deadline for NotReached, as in "GitHub couldn't be reached in time (5s)"); Off: Settings.OffWhy
}

// String words the notice for people; it is empty for NoNotice.
func (n Notice) String() string {
	switch n.Kind {
	case Stale:
		return "shown from the copy fetched " + observe.Ago(n.Age) + "; " + n.Why
	case NeverFetched:
		return "its content couldn't be fetched (" + n.Why + "); shown with the title it was promoted with"
	case NotFound:
		return "the issue couldn't be found or read (checked " + observe.Ago(n.Age) + ")"
	case Off:
		if n.Age > 0 {
			return "not fetched: fetching is off (" + n.Why + "); shown from the copy fetched " + observe.Ago(n.Age)
		}
		return "not fetched: fetching is off (" + n.Why + "); shown with the title it was promoted with"
	case NotAnAddress:
		return "its issue link isn't an issue address, so it wasn't fetched"
	case Held:
		return "shown from the copy fetched " + observe.Ago(n.Age)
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
	NotFound    bool // the cache entry's Result is issuecache.NotFound: GitHub said the issue isn't there; State is ""
}

// HasContent reports whether s shows fetched content of an issue that was
// found, as opposed to a frozen title or a NotFound entry; it is true exactly
// when State is set.
func (s Shown) HasContent() bool { return s.State != "" }
