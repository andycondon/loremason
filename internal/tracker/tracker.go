package tracker

import "context"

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
	Ref   Ref
	Title string
	Body  string
	State State
}

// Tracker is the one thing loremason needs from an issue tracker.
// Implementations live in sub-packages.
type Tracker interface {
	// Create files the draft as a new issue and returns where it lives.
	Create(ctx context.Context, d Draft) (Ref, error)
	// Get reads the issue as it is now.
	Get(ctx context.Context, r Ref) (Issue, error)
}
