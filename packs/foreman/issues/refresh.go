package issues

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/packs/foreman/issuecache"
	"github.com/andycondon/loremason/packs/foreman/tracker"
)

// member is one address in the graph that a refresh looks at: the tasks that
// link to it and what the cache held for it.
type member struct {
	url   string
	tasks []observe.Target // by task ID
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
	issue     *tracker.Issue // set when the issue was read
	unchanged bool           // the tracker said every cached copy is current
	notFound  bool
	fail      *tracker.Error
}

// refresh is the state of one call to Refresh.
type refresh struct {
	r         *Refresher
	now       time.Time
	snap      *issuecache.Snapshot
	run       *Run
	seen      map[tracker.ErrorKind]bool
	cacheWarn bool // a cache problem was already reported, by the command (a read) or by this run (a write)
	dry       bool // Read: write nothing and record no first acknowledgement

	from map[string]observe.From // by task ID: where the content shown came from
	why  map[string]string       // by task ID: why the tracker wasn't asked, gave no answer or gave no content; "" when it answered
}

// held is FromHeld when m's cache entry holds a copy with content (a non-zero FP), else FromNothing: an entry that records only "not there" is no copy.
func (m *member) held() observe.From {
	if m.have && !m.e.FP.IsZero() {
		return observe.FromHeld
	}
	return observe.FromNothing
}

// mark records, for every task of m, where its content came from and why the tracker wasn't asked or gave no answer.
func (f *refresh) mark(m *member, from observe.From, why string) {
	for _, t := range m.tasks {
		f.from[t.ID] = from
		f.why[t.ID] = why
	}
}

// newRefresh starts one run: it panics when Settings.Now is unset, and reads the cache, counting an unreadable one as empty (cacheWarn set: the command has warned).
func (r *Refresher) newRefresh(dry bool) *refresh {
	if r.Settings.Now == nil {
		panic("issues: Settings.Now is not set")
	}
	f := &refresh{
		r: r, now: r.Settings.Now(), run: &Run{Shown: map[string]Shown{}, timeout: r.Settings.timeout()},
		seen: map[tracker.ErrorKind]bool{}, dry: dry,
		from: map[string]observe.From{}, why: map[string]string{},
	}
	snap, err := issuecache.Read(r.Root)
	if err != nil {
		snap = &issuecache.Snapshot{}
		f.cacheWarn = true // the command's index met the same problem and has warned
	}
	f.snap = snap
	return f
}

// Refresh brings the issue cache up to date for ts and returns what a view
// prints for each task, by task ID. It asks the tracker only about tasks whose
// cached copy has expired (or all of them when force is set), reads an issue
// only when it changed or was never fetched, and stops calling after a rate
// limit, a missing login or the deadline. It never fails: what couldn't be
// asked is shown from the cache, and the reason is in Run.Failures.
func (r *Refresher) Refresh(ctx context.Context, ts []observe.Target, force bool) *Run {
	return r.do(ctx, ts, force, false).run
}

// do is Refresh, writing nothing and recording no first acknowledgement when dry. It returns the run's state, so Read can take each task's From and Why.
func (r *Refresher) do(ctx context.Context, ts []observe.Target, force, dry bool) *refresh {
	f := r.newRefresh(dry)

	members, refs := f.gather(ts)

	var asks []*ask
	byAsk := map[string]*ask{}
	for _, m := range members {
		if r.Settings.Off {
			n := Notice{Kind: Off, Why: r.Settings.OffWhy}
			if m.have {
				n.Age = f.age(m.e)
			}
			if m.have && m.e.Result == issuecache.NotFound {
				n = Notice{Kind: NotFound, Age: f.age(m.e)}
			}
			f.mark(m, m.held(), "fetching is off ("+r.Settings.OffWhy+")")
			f.showCached(m, n)
			continue
		}
		if m.have && f.now.Sub(m.e.CheckedAt) < r.Settings.Expiry && !force {
			n := Notice{}
			if m.e.Result == issuecache.NotFound {
				n = Notice{Kind: NotFound, Age: f.age(m.e)}
			}
			f.mark(m, m.held(), "")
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
		return f
	}

	ctx, cancel := context.WithTimeout(ctx, r.Settings.timeout())
	defer cancel()
	f.resolve(ctx, asks)
	return f
}

// gather groups ts by address into members, in task ID order, with what the
// cache held for each and the tracker's parse of its address. A link that
// isn't an address is shown with NotAnAddress and left out.
func (f *refresh) gather(ts []observe.Target) (members []*member, refs map[string]tracker.Ref) {
	ts = append([]observe.Target(nil), ts...)
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].ID < ts[j].ID })

	byURL := map[string]*member{}
	refs = map[string]tracker.Ref{}
	for _, t := range ts {
		ref, err := f.r.Tracker.Parse(t.URL)
		if err != nil {
			f.run.Shown[t.ID] = Shown{Title: t.Title, URL: t.URL, Notice: Notice{Kind: NotAnAddress}}
			f.from[t.ID] = observe.FromNothing
			f.why[t.ID] = "its issue link isn't an issue address"
			continue
		}
		m := byURL[t.URL]
		if m == nil {
			m = &member{url: t.URL}
			m.e, m.have = f.snap.Entry(t.URL)
			byURL[t.URL] = m
			refs[t.URL] = ref
			members = append(members, m)
		}
		m.tasks = append(m.tasks, t)
	}
	return members, refs
}

// Held shows ts from the cache and asks no one: a found entry with a Held
// notice and its age, a not-found entry with NotFound, a link that isn't an
// address with NotAnAddress, and nothing held with no notice. It never calls
// the tracker or writes, and ignores Off, Expiry and force. An unreadable
// cache counts as empty, without a warning.
func (r *Refresher) Held(ts []observe.Target) *Run {
	f := r.newRefresh(false)
	members, _ := f.gather(ts)
	for _, m := range members {
		switch {
		case !m.have:
			f.showCached(m, Notice{})
		case m.e.Result == issuecache.NotFound:
			f.showCached(m, Notice{Kind: NotFound, Age: f.age(m.e)})
		default:
			f.showCached(m, Notice{Kind: Held, Age: f.age(m.e)})
		}
	}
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
			if f.allUnchanged(a, ans.Updated) {
				o.unchanged = true
			} else {
				o = f.get(ctx, a, &stop)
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
		f.apply(a, o)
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

// apply writes or shows what o says for every member of a.
func (f *refresh) apply(a *ask, o outcome) {
	for _, m := range a.members {
		switch {
		case o.fail != nil:
			f.fail(m, o.fail)
		case o.notFound:
			f.writeNotFound(m)
		case o.unchanged:
			e := m.e
			e.CheckedAt = f.now
			e.Result = issuecache.Found
			f.writeFound(m, e)
		default:
			is := *o.issue
			cur := is.Ref.URL
			if cur == "" {
				cur = a.ref.URL
			}
			f.writeFound(m, issuecache.Entry{
				URL: m.url, CurrentURL: cur, Result: issuecache.Found, CheckedAt: f.now,
				UpdatedAt: is.Updated, Title: is.Title, Body: is.Body, State: is.State, FP: is.Fingerprint(),
			})
		}
	}
}

// writeFound applies the acknowledged-copy rule to entry, writes it, and shows it.
// The acknowledged copy is whichever of the new content, the old entry's
// current content and the old acknowledged copy has the acknowledged FP.
func (f *refresh) writeFound(m *member, entry issuecache.Entry) {
	f.mark(m, observe.FromSource, "")
	ack := m.tasks[0].Acknowledged
	if ack.IsZero() {
		ack = entry.FP
		for _, t := range m.tasks {
			if t.Acknowledged.IsZero() && !f.dry {
				f.run.FirstAcks = append(f.run.FirstAcks, observe.FirstAck{ID: t.ID, FP: entry.FP, Gone: t.Gone})
			}
		}
	}
	entry.Acknowledged = nil
	c := entry.CopyFor(ack)
	if c == nil && m.have {
		c = m.e.CopyFor(ack)
	}
	entry.Acknowledged = c
	f.write(entry)
	for _, t := range m.tasks {
		f.run.Shown[t.ID] = f.shownFrom(m, entry, t, Notice{})
	}
}

// writeNotFound records that the tracker said the issue isn't there.
func (f *refresh) writeNotFound(m *member) {
	entry := issuecache.Entry{URL: m.url}
	if m.have {
		entry = m.e
	}
	entry.Result = issuecache.NotFound
	entry.CheckedAt = f.now
	f.mark(m, m.held(), tracker.NotFound.String())
	f.write(entry)
	for _, t := range m.tasks {
		f.run.Shown[t.ID] = f.shownFrom(m, entry, t, Notice{Kind: NotFound})
	}
}

// shownFrom is what a view prints for task t of m from entry e: the entry's
// content (the frozen title when it has none), where the issue is now, and
// notice n. A NotFound entry has no state, and sets NotFound.
func (f *refresh) shownFrom(m *member, e issuecache.Entry, t observe.Target, n Notice) Shown {
	s := Shown{Title: t.Title, Notice: n}
	s.NotFound = e.Result == issuecache.NotFound
	if e.Title != "" {
		s.Title = e.Title
	}
	s.Body = e.Body
	if e.Result == issuecache.Found {
		s.State = e.State
	}
	s.URL, s.MovedFrom = e.Location(m.url, f.canonical)
	return s
}

// canonical returns the tracker's canonical form of url, or url when it isn't an address.
func (f *refresh) canonical(url string) string {
	if ref, err := f.r.Tracker.Parse(url); err == nil {
		return ref.URL
	}
	return url
}

// write stores entry and notes that the run wrote. It warns once if it can't, and not at all when the cache was already unreadable (the command has warned).
func (f *refresh) write(entry issuecache.Entry) {
	if f.dry {
		return
	}
	err := issuecache.Write(f.r.Root, entry)
	if err == nil {
		f.run.Wrote = true
		return
	}
	if !f.cacheWarn {
		f.cacheWarn = true
		f.run.Warnings = append(f.run.Warnings, fmt.Sprintf("the issue cache can't be written, so issues are fetched each time: %v", err))
	}
}

// fail shows m from the cache with the reason GitHub couldn't be asked, and notes the failure once per kind.
func (f *refresh) fail(m *member, te *tracker.Error) {
	why := withTimeout(te.Kind.String(), te.Kind, f.run.timeout)
	if !f.seen[te.Kind] {
		f.seen[te.Kind] = true
		f.run.Failures = append(f.run.Failures, te)
	}
	f.mark(m, m.held(), why)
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
		if m.have {
			f.run.Shown[t.ID] = f.shownFrom(m, m.e, t, n)
		} else {
			f.run.Shown[t.ID] = Shown{Title: t.Title, URL: m.url, Notice: n}
		}
	}
}

func (f *refresh) age(e issuecache.Entry) time.Duration { return f.now.Sub(e.CheckedAt) }
