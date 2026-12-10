package issues

import (
	"context"

	"github.com/andycondon/loremason/internal/observe"
)

// Reading is what Read found for one task: Shown with its typed notice
// (Shown.NotFound set from the entry's Result), where the content came
// from, and why GitHub wasn't asked or gave no answer.
type Reading struct {
	Shown Shown
	From  observe.From
	Why   string
}

// Read is Refresh for t alone, forced and dry: it asks the tracker now
// whatever the expiry (Tracker.Updated, which also reads an issue never
// fetched; then Tracker.Get when it changed or Updated didn't find it, which
// follows a transfer), under
// Settings.timeout(), and writes nothing. An unreadable cache counts as empty, with no warning.
func (r *Refresher) Read(ctx context.Context, t observe.Target) Reading {
	f := r.do(ctx, []observe.Target{t}, true, true)
	return Reading{Shown: f.run.Shown[t.ID], From: f.from[t.ID], Why: f.why[t.ID]}
}
