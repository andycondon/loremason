// Package observetest is a stand-in provider for tests: a Fake that holds
// copies in memory, touching no disk and no network. Only tests import it.
package observetest

import (
	"context"
	"sync"
	"time"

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
	refreshed []string
	dirty     bool

	heldNotices map[string]string
	held        map[string][]observe.Copy // every distinct copy Set held for a url, oldest first
	ages        map[string]time.Duration
	notFound    map[string]bool
}

var _ observe.Provider = (*Fake)(nil)

// New returns a Fake holding nothing.
func New() *Fake {
	return &Fake{copies: map[string]observe.Copy{}, states: map[string]string{}, heldNotices: map[string]string{},
		held: map[string][]observe.Copy{}, ages: map[string]time.Duration{}, notFound: map[string]bool{}}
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
	if h := f.held[url]; len(h) == 0 || h[len(h)-1] != c {
		f.held[url] = append(h, c)
	}
	return c.FP
}

// SetNotFound marks url as looked for and not found: Refresh and Held show it
// with the not-found notice, and Drift returns a *observe.NoCopyError.
func (f *Fake) SetNotFound(url string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notFound[url] = true
	f.dirty = true
}

// SetAge sets how old the copy at url is: Drift's Age, and the age in the
// not-found notice.
func (f *Fake) SetAge(url string, d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ages[url] = d
}

// notFoundWords is the notice for a not-found url, as issues.Notice's NotFound.
func (f *Fake) notFoundWords(url string) string {
	return "the issue couldn't be found or read (checked " + observe.Ago(f.ages[url]) + ")"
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
	shown := map[string]observe.Shown{}
	for _, t := range ts {
		f.refreshed = append(f.refreshed, t.ID)
		if f.notFound[t.URL] {
			shown[t.ID] = observe.Shown{Title: t.Title, URL: t.URL, NotFound: true, Notice: f.notFoundWords(t.URL)}
			continue
		}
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

// Drift returns the copy held at url against acked, and Err. An unheld url
// or a not-found url returns a *observe.NoCopyError (Err wins when set).
// Acknowledged is the held copy, current or earlier, whose fingerprint is
// acked.
func (f *Fake) Drift(url string, acked fingerprint.FP) (*observe.Drift, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.notFound[url] {
		if f.Err != nil {
			return nil, f.Err
		}
		return nil, &observe.NoCopyError{URL: url, NotFound: true, Words: f.notFoundWords(url)}
	}
	c, ok := f.copies[url]
	if !ok {
		if f.Err != nil {
			return nil, f.Err
		}
		return nil, &observe.NoCopyError{URL: url, Words: "the issue isn't in this checkout's cache"}
	}
	d := &observe.Drift{URL: url, Age: f.ages[url], Current: c}
	for _, h := range f.held[url] {
		if h.FP == acked {
			h := h
			d.Acknowledged = &h
			break
		}
	}
	return d, f.Err
}

// Refreshed returns the ID of each target Refresh was given, in order, across calls.
func (f *Fake) Refreshed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.refreshed...)
}

// SetHeldNotice sets the notice Held shows with the copy held for url; by default it is "shown from the held copy".
func (f *Fake) SetHeldNotice(url, notice string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heldNotices[url] = notice
}

// Held shows each target from its held copy, as Refresh does, with the notice
// set for its url (SetHeldNotice), or with its own title and url when none is
// held. It records nothing in Refreshed.
func (f *Fake) Held(ts []observe.Target) *observe.Report {
	f.mu.Lock()
	defer f.mu.Unlock()
	shown := map[string]observe.Shown{}
	for _, t := range ts {
		if f.notFound[t.URL] {
			shown[t.ID] = observe.Shown{Title: t.Title, URL: t.URL, NotFound: true, Notice: f.notFoundWords(t.URL)}
			continue
		}
		c, ok := f.copies[t.URL]
		if !ok {
			shown[t.ID] = observe.Shown{Title: t.Title, URL: t.URL}
			continue
		}
		notice, set := f.heldNotices[t.URL]
		if !set {
			notice = "shown from the held copy"
		}
		st := f.states[t.URL]
		shown[t.ID] = observe.Shown{Title: c.Title, Body: c.Body, State: st, Closed: st == "closed", URL: t.URL, Notice: notice}
	}
	return &observe.Report{Shown: shown}
}
