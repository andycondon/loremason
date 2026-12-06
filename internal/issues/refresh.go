package issues

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/issuecache"
	"github.com/andycondon/loremason/internal/tracker"
)

// member is one address in the graph that a refresh looks at: the tasks that
// link to it and what the cache held for it.
type member struct {
	url   string
	tasks []index.Tracked // by task ID
	e     issuecache.Entry
	have  bool
}

// ask is one question to the tracker: the issue at ref, for every member that
// resolves to it.
type ask struct {
	ref     tracker.Ref
	content bool
	members []*member
}

// outcome is what a refresh learned about one ask.
type outcome struct {
	issue    *tracker.Issue // set when the issue was read
	updated  time.Time      // the tracker's updatedAt when it answered without content
	notFound bool
	fail     *tracker.Error
}

// refresh is the state of one call to Refresh.
type refresh struct {
	r         *Refresher
	now       time.Time
	snap      *issuecache.Snapshot
	run       *Run
	seen      map[tracker.ErrorKind]bool
	writeWarn bool
}

// Refresh brings the issue cache up to date for ts and returns what a view
// prints for each task, by task ID. It asks the tracker only about tasks whose
// cached copy has expired (or all of them when force is set), reads an issue
// only when it changed or was never fetched, and stops calling after a rate
// limit, a missing login or the deadline. It never fails: what couldn't be
// asked is shown from the cache, and the reason is in Run.Failures.
func (r *Refresher) Refresh(ctx context.Context, ts []index.Tracked, force bool) *Run {
	now := time.Now()
	if r.Settings.Now != nil {
		now = r.Settings.Now()
	}
	f := &refresh{r: r, now: now, run: &Run{Shown: map[string]Shown{}}, seen: map[tracker.ErrorKind]bool{}}
	snap, err := issuecache.Read(r.Root)
	if err != nil {
		snap = &issuecache.Snapshot{}
		f.run.Warnings = append(f.run.Warnings, fmt.Sprintf("the issue cache couldn't be read: %v", err))
	}
	f.snap = snap

	ts = append([]index.Tracked(nil), ts...)
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].Task.ID < ts[j].Task.ID })

	var members []*member
	byURL := map[string]*member{}
	refs := map[string]tracker.Ref{}
	for _, t := range ts {
		ref, err := r.Tracker.Parse(t.URL)
		if err != nil {
			f.run.Shown[t.Task.ID] = Shown{Title: t.Task.Title, URL: t.URL, Notice: Notice{Kind: NotAnAddress}}
			continue
		}
		m := byURL[t.URL]
		if m == nil {
			m = &member{url: t.URL}
			m.e, m.have = snap.Entry(t.URL)
			byURL[t.URL] = m
			refs[t.URL] = ref
			members = append(members, m)
		}
		m.tasks = append(m.tasks, t)
	}

	var asks []*ask
	byAsk := map[string]*ask{}
	for _, m := range members {
		if r.Settings.Off {
			n := Notice{Kind: Off, Why: r.Settings.OffWhy}
			if m.have {
				n.Age = f.age(m.e)
			}
			f.showCached(m, n)
			continue
		}
		if m.have && f.now.Sub(m.e.CheckedAt) < r.Settings.Expiry && !force {
			n := Notice{}
			if m.e.Result == issuecache.NotFound {
				n = Notice{Kind: NotFound, Age: f.age(m.e)}
			}
			f.showCached(m, n)
			continue
		}
		ref := refs[m.url]
		if m.have && m.e.CurrentURL != "" && m.e.CurrentURL != m.url {
			if moved, err := r.Tracker.Parse(m.e.CurrentURL); err == nil {
				ref = moved
			}
		}
		a := byAsk[ref.URL]
		if a == nil {
			a = &ask{ref: ref}
			byAsk[ref.URL] = a
			asks = append(asks, a)
		}
		a.members = append(a.members, m)
		if !m.have || m.e.Result == issuecache.NotFound {
			a.content = true
		}
	}
	if len(asks) == 0 {
		return f.run
	}

	timeout := r.Settings.Timeout
	if timeout <= 0 {
		timeout = Timeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	f.resolve(ctx, asks)
	return f.run
}

// resolve asks the tracker about asks and applies each answer.
func (f *refresh) resolve(ctx context.Context, asks []*ask) {
	qs := make([]tracker.Ask, len(asks))
	for i, a := range asks {
		qs[i] = tracker.Ask{Ref: a.ref, Content: a.content}
	}
	answers, missingList, err := f.r.Tracker.Updated(ctx, qs)
	missing := map[string]bool{}
	for _, u := range missingList {
		missing[u] = true
	}

	errByURL := map[string]*tracker.Error{}
	var other error
	var stop tracker.ErrorKind
	if err != nil {
		errs := []error{err}
		if j, ok := err.(interface{ Unwrap() []error }); ok {
			errs = j.Unwrap()
		}
		for _, e := range errs {
			var te *tracker.Error
			if !errors.As(e, &te) {
				if other == nil {
					other = e
				}
				continue
			}
			if stop == 0 && te.Kind.StopsRun() {
				stop = te.Kind
			}
			for _, u := range te.Refs {
				errByURL[u] = te
			}
		}
	}
	if stop == 0 && ctx.Err() != nil {
		stop = tracker.NotReached
	}

	for _, a := range asks {
		u := a.ref.URL
		var o outcome
		ans, answered := answers[u]
		switch {
		case answered && ans.Issue != nil:
			o.issue = ans.Issue
		case answered:
			o.updated = ans.Updated
			if !f.allUnchanged(a, ans.Updated) {
				o = f.get(ctx, a, &stop)
				o.updated = ans.Updated
			}
		case missing[u]:
			o = f.get(ctx, a, &stop)
		case errByURL[u] != nil:
			o.fail = errByURL[u]
		case other != nil:
			o.fail = &tracker.Error{Kind: tracker.Unreachable, Err: other}
		default:
			o.fail = &tracker.Error{Kind: tracker.Unreachable, Err: errors.New("the tracker gave no answer")}
		}
		f.apply(a, o, answered && o.issue == nil && o.fail == nil && !o.notFound)
	}
}

// allUnchanged reports whether every member's cached copy has the updatedAt the tracker just reported.
func (f *refresh) allUnchanged(a *ask, updated time.Time) bool {
	for _, m := range a.members {
		if !m.have || m.e.Result != issuecache.Found || !m.e.UpdatedAt.Equal(updated) {
			return false
		}
	}
	return true
}

// get reads the issue at a, unless the run has stopped.
func (f *refresh) get(ctx context.Context, a *ask, stop *tracker.ErrorKind) outcome {
	if *stop != 0 || ctx.Err() != nil {
		kind := *stop
		if kind == 0 {
			kind = tracker.NotReached
		}
		return outcome{fail: &tracker.Error{Kind: kind, Refs: []string{a.ref.URL}}}
	}
	issue, err := f.r.Tracker.Get(ctx, a.ref)
	if err == nil {
		return outcome{issue: &issue}
	}
	var te *tracker.Error
	if !errors.As(err, &te) {
		return outcome{fail: &tracker.Error{Kind: tracker.Unreachable, Err: err, Refs: []string{a.ref.URL}}}
	}
	if te.Kind == tracker.NotFound {
		return outcome{notFound: true}
	}
	if te.Kind.StopsRun() {
		*stop = te.Kind
	}
	return outcome{fail: te}
}

// apply writes or shows what o says for every member of a. unchanged is true
// when the tracker said the cached copy is current.
func (f *refresh) apply(a *ask, o outcome, unchanged bool) {
	for _, m := range a.members {
		switch {
		case o.fail != nil:
			f.fail(m, o.fail)
		case o.notFound:
			f.writeNotFound(m)
		case unchanged:
			e := m.e
			e.CheckedAt = f.now
			e.Result = issuecache.Found
			f.writeFound(a, m, e)
		default:
			is := *o.issue
			cur := is.Ref.URL
			if cur == "" {
				cur = a.ref.URL
			}
			f.writeFound(a, m, issuecache.Entry{
				URL: m.url, CurrentURL: cur, Result: issuecache.Found, CheckedAt: f.now,
				UpdatedAt: is.Updated, Title: is.Title, Body: is.Body, State: is.State, FP: is.Fingerprint(),
			})
		}
	}
}

// writeFound applies the acknowledged-copy rule to entry, writes it, and shows it.
func (f *refresh) writeFound(a *ask, m *member, entry issuecache.Entry) {
	ack := m.tasks[0].Acked
	zero := ack.IsZero()
	if zero {
		ack = entry.FP
		for _, t := range m.tasks {
			if t.Acked.IsZero() {
				f.run.FirstAcks = append(f.run.FirstAcks, FirstAck{Task: t.Task.ID, FP: entry.FP})
			}
		}
	}
	switch {
	case entry.FP == ack:
		entry.Acknowledged = &issuecache.Copy{FP: entry.FP, Title: entry.Title, Body: entry.Body, FetchedAt: f.now}
	case m.have && m.e.Acknowledged != nil && m.e.Acknowledged.FP == ack:
		c := *m.e.Acknowledged
		entry.Acknowledged = &c
	default:
		entry.Acknowledged = nil
	}
	if !m.have || m.e.Result != issuecache.Found || m.e.FP != entry.FP {
		f.run.ContentChanged = true
	}
	f.write(entry)
	for _, t := range m.tasks {
		s := Shown{Title: entry.Title, Body: entry.Body, State: entry.State, URL: entry.CurrentURL}
		if s.URL == "" {
			s.URL = m.url
		}
		if s.URL != m.url {
			s.MovedFrom = m.url
		}
		f.run.Shown[t.Task.ID] = s
	}
}

// writeNotFound records that the tracker said the issue isn't there.
func (f *refresh) writeNotFound(m *member) {
	entry := issuecache.Entry{URL: m.url}
	if m.have {
		entry = m.e
		if m.e.Result == issuecache.Found {
			f.run.ContentChanged = true
		}
	}
	entry.Result = issuecache.NotFound
	entry.CheckedAt = f.now
	f.write(entry)
	for _, t := range m.tasks {
		title := entry.Title
		if title == "" {
			title = t.Task.Title
		}
		f.run.Shown[t.Task.ID] = Shown{
			Title: title, Body: entry.Body, State: entry.State, URL: m.url,
			Notice: Notice{Kind: NotFound},
		}
	}
}

// write stores entry, warning once if it can't.
func (f *refresh) write(entry issuecache.Entry) {
	if err := issuecache.Write(f.r.Root, entry); err != nil && !f.writeWarn {
		f.writeWarn = true
		f.run.Warnings = append(f.run.Warnings, fmt.Sprintf("the issue cache couldn't be written, so this run's answers weren't kept: %v", err))
	}
}

// fail shows m from the cache with the reason GitHub couldn't be asked, and notes the failure once per kind.
func (f *refresh) fail(m *member, te *tracker.Error) {
	why := te.Kind.String()
	if te.Kind == tracker.NotReached {
		why = fmt.Sprintf("%s (%s)", why, f.r.Settings.Timeout)
	}
	if !f.seen[te.Kind] {
		f.seen[te.Kind] = true
		f.run.Failures = append(f.run.Failures, *te)
	}
	switch {
	case m.have && m.e.Result == issuecache.Found:
		f.showCached(m, Notice{Kind: Stale, Age: f.age(m.e), Why: why})
	case m.have:
		f.showCached(m, Notice{Kind: NotFound, Age: f.age(m.e)})
	default:
		f.showCached(m, Notice{Kind: NeverFetched, Why: why})
	}
}

// showCached shows every task of m from its cache entry, or from the frozen title when there is none, with notice n.
func (f *refresh) showCached(m *member, n Notice) {
	for _, t := range m.tasks {
		s := Shown{Title: t.Task.Title, URL: m.url, Notice: n}
		if m.have {
			if m.e.Title != "" {
				s.Title = m.e.Title
			}
			s.Body, s.State = m.e.Body, m.e.State
			if m.e.Result == issuecache.Found && m.e.CurrentURL != "" && m.e.CurrentURL != m.url {
				s.URL, s.MovedFrom = m.e.CurrentURL, m.url
			}
		}
		f.run.Shown[t.Task.ID] = s
	}
}

func (f *refresh) age(e issuecache.Entry) time.Duration { return f.now.Sub(e.CheckedAt) }
