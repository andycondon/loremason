package issues

import (
	"context"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/issuecache"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/tracker"
)

// Provider is the GitHub provider compiled into mason: the issue cache and a
// tracker, reporting in observe's words.
type Provider struct{ r *Refresher }

var _ observe.Provider = (*Provider)(nil)

// NewProvider returns a Provider that keeps its cache under root and asks t as s allows.
func NewProvider(root string, t tracker.Tracker, s Settings) *Provider {
	return &Provider{r: &Refresher{Root: root, Tracker: t, Settings: s}}
}

// Snapshot returns the issues the cache holds as found, by address. It asks no one. When the cache can't be read it returns the zero Snapshot and the error.
func (p *Provider) Snapshot() (observe.Snapshot, error) {
	snap, err := issuecache.Read(p.r.Root)
	if err != nil {
		return observe.Snapshot{}, err
	}
	found := map[string]observe.Copy{}
	for _, e := range snap.Found() {
		found[e.URL] = observe.Copy{FP: e.FP, Title: e.Title, Body: e.Body}
	}
	return observe.NewSnapshot(found), nil
}

// Refresh refreshes the cache for ts (see Refresher.Refresh) and reports what a view shows.
func (p *Provider) Refresh(ctx context.Context, ts []observe.Target, force bool) *observe.Report {
	return p.r.Refresh(ctx, ts, force).Report()
}

// Held shows ts from the cache (see Refresher.Held) and asks no one.
func (p *Provider) Held(ts []observe.Target) *observe.Report { return p.r.Held(ts).Report() }

// Drift returns what a re-check shows of the issue at url against the acknowledged fingerprint. When the cache holds no found copy of it, it returns a *observe.NoCopyError saying why: the issue couldn't be found, or it isn't in this checkout's cache. It asks no one.
func (p *Provider) Drift(url string, acked fingerprint.FP) (*observe.Drift, error) {
	snap, err := issuecache.Read(p.r.Root)
	if err != nil {
		return nil, err
	}
	e, ok := snap.Entry(url)
	if !ok || (e.Result != issuecache.Found && e.Result != issuecache.NotFound) {
		return nil, &observe.NoCopyError{URL: url, Words: "the issue isn't in this checkout's cache"}
	}
	if e.Result == issuecache.NotFound {
		words := Notice{Kind: NotFound, Age: time.Since(e.CheckedAt)}.String()
		return nil, &observe.NoCopyError{URL: url, NotFound: true, Words: words}
	}
	d := &observe.Drift{URL: e.CurrentURL, Age: time.Since(e.CheckedAt), Current: toCopy(e.Current())}
	if d.URL == "" {
		d.URL = url
	}
	if c := e.CopyFor(acked); c != nil {
		ac := toCopy(*c)
		d.Acknowledged = &ac
	}
	return d, nil
}

// toCopy drops the fetch time from c.
func toCopy(c issuecache.Copy) observe.Copy {
	return observe.Copy{FP: c.FP, Title: c.Title, Body: c.Body}
}

// Report words r in observe's terms: each notice as people read it, the
// failures and then the warnings in the order a command prints them.
func (r *Run) Report() *observe.Report {
	rep := &observe.Report{
		Shown:     make(map[string]observe.Shown, len(r.Shown)),
		FirstAcks: r.FirstAcks,
		Changed:   r.Wrote,
	}
	for id, s := range r.Shown {
		rep.Shown[id] = observe.Shown{
			Title: s.Title, Body: s.Body, State: string(s.State), Closed: s.State == tracker.Closed,
			URL: s.URL, MovedFrom: s.MovedFrom, Notice: s.Notice.String(), NotFound: s.NotFound,
		}
	}
	rep.Warnings = append(r.FailureLines(), r.Warnings...)
	return rep
}
