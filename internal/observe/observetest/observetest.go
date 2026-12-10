// Package observetest is a stand-in provider for tests: a Fake that holds
// copies in memory, touching no disk and no network. Only tests import it.
package observetest

import (
	"context"
	"sync"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/observe"
)

// Fake is a stand-in observe.Provider held in memory. It touches no disk
// and no network. Safe for concurrent use.
type Fake struct {
	Err       error              // returned by Snapshot and Drift, with what is held
	FirstAcks []observe.FirstAck // returned by every Refresh

	mu        sync.Mutex
	copies    map[string]observe.Copy
	states    map[string]string
	refreshes int
	dirty     bool
}

var _ observe.Provider = (*Fake)(nil)

// New returns a Fake holding nothing.
func New() *Fake {
	return &Fake{copies: map[string]observe.Copy{}, states: map[string]string{}}
}

// FP returns the fingerprint Set gives title and body; a test writes it as
// the acknowledged field.
func FP(title, body string) fingerprint.FP {
	return fingerprint.Of(map[string]any{"title": title}, body, true)
}

// Set holds a found copy of the record at url with title, body and state,
// and returns its fingerprint (FP).
func (f *Fake) Set(url, title, body, state string) fingerprint.FP {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := observe.Copy{FP: FP(title, body), Title: title, Body: body}
	if old, ok := f.copies[url]; !ok || old != c || f.states[url] != state {
		f.dirty = true
	}
	f.copies[url] = c
	f.states[url] = state
	return c.FP
}

// Snapshot returns the copies held, and Err.
func (f *Fake) Snapshot() (observe.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dirty = false
	return observe.NewSnapshot(f.copies), f.Err
}

// Refresh shows each target from its held copy (title, body, state, url;
// Closed when the state is "closed"; no notice), or with its own title and
// url when none is held. Its Report's Changed is true when Set changed
// anything since the last Snapshot.
func (f *Fake) Refresh(ctx context.Context, ts []observe.Target, force bool) *observe.Report {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refreshes++
	shown := map[string]observe.Shown{}
	for _, t := range ts {
		c, ok := f.copies[t.URL]
		if !ok {
			shown[t.ID] = observe.Shown{Title: t.Title, URL: t.URL}
			continue
		}
		st := f.states[t.URL]
		shown[t.ID] = observe.Shown{Title: c.Title, Body: c.Body, State: st, Closed: st == "closed", URL: t.URL}
	}
	return &observe.Report{Shown: shown, FirstAcks: f.FirstAcks, Changed: f.dirty}
}

// Drift returns the copy held at url against acked, and Err; nil when
// nothing is held there.
func (f *Fake) Drift(url string, acked fingerprint.FP) (*observe.Drift, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.copies[url]
	if !ok {
		return nil, f.Err
	}
	d := &observe.Drift{URL: url, Current: c}
	if c.FP == acked {
		d.Acknowledged = &c
	}
	return d, f.Err
}

// Refreshes returns how many times Refresh ran.
func (f *Fake) Refreshes() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refreshes
}
