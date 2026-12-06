package tracker

import (
	"context"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
)

// Ref names one issue in a tracker.
type Ref struct {
	URL  string // where the issue lives, e.g. https://github.com/acme/widgets/issues/12
	Name string // a short human name, e.g. acme/widgets#12
}

// State is whether an issue still needs work.
type State string

const (
	// Open means the issue still needs work.
	Open State = "open"
	// Closed means the issue is finished or dropped.
	Closed State = "closed"
)

// Draft is what is filed as a new issue.
type Draft struct {
	Title string
	Body  string
}

// Issue is an issue as the tracker holds it now.
type Issue struct {
	Ref     Ref
	Title   string
	Body    string
	State   State
	Updated time.Time // the tracker's own last-updated time
}

// Fingerprint fingerprints the issue's title and body. Only the body is
// normalised first (see fingerprint.NormalizeBody), so the same body read two
// ways gives one FP; the title is taken as it is. It is the one home of "the
// issue's content".
func (i Issue) Fingerprint() fingerprint.FP {
	return fingerprint.Of(map[string]any{"title": i.Title}, i.Body, true)
}

// Ask is a question to Tracker.Updated about one issue.
type Ask struct {
	Ref     Ref
	Content bool // also bring title, body, state and url
}

// Answer is what a tracker says about one issue it was asked about.
type Answer struct {
	Updated time.Time // the tracker's own last-updated time
	Issue   *Issue    // set when Content was asked
}

// ErrorKind is why a tracker call failed.
type ErrorKind int

const (
	// Unreachable means the tracker, or the program that talks to it, could not be used.
	Unreachable ErrorKind = iota + 1
	// RateLimited means the tracker refused the call because of its rate limit.
	RateLimited
	// NotLoggedIn means the program that talks to the tracker has no login.
	NotLoggedIn
	// NotFound means the issue couldn't be found or read at its address.
	NotFound
	// NotReached means the call's deadline passed before the tracker answered.
	NotReached
)

// String returns the short phrase used in per-task notices.
func (k ErrorKind) String() string {
	switch k {
	case Unreachable:
		return "GitHub couldn't be reached"
	case RateLimited:
		return "GitHub's rate limit was reached"
	case NotLoggedIn:
		return "gh isn't logged in"
	case NotFound:
		return "the issue couldn't be found or read"
	case NotReached:
		return "GitHub couldn't be reached in time"
	}
	return "the tracker failed"
}

// StopsRun reports whether a caller should stop making calls after this kind
// of failure: more calls would fail the same way.
func (k ErrorKind) StopsRun() bool {
	return k == RateLimited || k == NotLoggedIn || k == NotReached
}

// Error is a tracker call that failed, and the issues the failure covers.
type Error struct {
	Kind ErrorKind
	Err  error    // the cause, when there is one
	Refs []string // addresses of the issues the failure covers
}

// Error says what happened.
func (e *Error) Error() string {
	switch e.Kind {
	case NotLoggedIn:
		return "gh isn't logged in; run `gh auth login`"
	case Unreachable, RateLimited:
		if e.Err != nil {
			return e.Kind.String() + ": " + e.Err.Error()
		}
	}
	return e.Kind.String()
}

// Unwrap returns the cause.
func (e *Error) Unwrap() error { return e.Err }

// Tracker is the one thing loremason needs from an issue tracker.
// Implementations live in sub-packages.
type Tracker interface {
	// Create files the draft as a new issue and returns where it lives.
	Create(ctx context.Context, d Draft) (Ref, error)
	// Get reads the issue as it is now. It follows a transfer: Issue.Ref is
	// where the issue is now.
	Get(ctx context.Context, r Ref) (Issue, error)
	// Updated answers by URL. missing lists the refs not found at their
	// address in a repo whose call worked. err is non-nil when any repo's call
	// failed: errors.Join of one *Error per failed repo, whose Refs are the
	// refs it covers.
	Updated(ctx context.Context, asks []Ask) (answers map[string]Answer, missing []string, err error)
	// Parse turns an address into a Ref, or says why it isn't one.
	Parse(url string) (Ref, error)
}
