// Package trackertest is a stand-in tracker for tests: a Fake that answers
// from memory, records each call as the GitHub adapter would make it, and
// fails on demand, so no test needs the network. Only tests import it.
package trackertest

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/andycondon/loremason/internal/tracker"
	"github.com/andycondon/loremason/internal/tracker/github"
)

// Call is one call the Fake answered, as the GitHub adapter would make it.
type Call struct {
	Op   string   // "Create", "Get" or "Updated"
	Refs []string // the URLs asked about, in the order asked; for Updated, one repo's
}

// Fake is a tracker.Tracker that answers from memory and records each call.
// Set its fields before the calls; read Calls after they return.
type Fake struct {
	Issues    map[string]tracker.Issue // by the URL where the issue is now; Ref.URL is that URL, Updated its updatedAt
	Transfers map[string]string        // an old URL -> the URL the issue moved to; Get follows it, Updated reports the old one missing
	Errs      map[string]error         // by op ("Get", "Updated") for every call of it, or by URL for every call asking about it
	Block     bool                     // each Get and Updated call waits for the context to end, then fails NotReached
	Calls     []Call

	mu     sync.Mutex
	strict testing.TB
}

var _ tracker.Tracker = (*Fake)(nil)

// New returns a Fake with empty maps.
func New() *Fake {
	return &Fake{
		Issues:    map[string]tracker.Issue{},
		Transfers: map[string]string{},
		Errs:      map[string]error{},
	}
}

// NewStrict returns a Fake that fails t on Create and on any Get or Updated
// asking about a URL that is in none of Issues, Transfers or Errs.
func NewStrict(t testing.TB) *Fake {
	t.Helper()
	f := New()
	f.strict = t
	return f
}

// Reset clears Calls.
func (f *Fake) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = nil
}

// Parse applies GitHub's address rule. It isn't recorded in Calls and never
// fails a strict test.
func (f *Fake) Parse(url string) (tracker.Ref, error) { return github.ParseURL(url) }

// Create records the call and fails: the fake files no issues.
func (f *Fake) Create(ctx context.Context, d tracker.Draft) (tracker.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, Call{Op: "Create"})
	if f.strict != nil {
		f.strict.Errorf("unexpected tracker call: Create")
	}
	return tracker.Ref{}, errors.New("the fake files no issues")
}

// Get reads the issue at r.URL, following one transfer.
func (f *Fake) Get(ctx context.Context, r tracker.Ref) (tracker.Issue, error) {
	f.mu.Lock()
	urls := []string{r.URL}
	f.Calls = append(f.Calls, Call{Op: "Get", Refs: urls})
	f.checkStrict("Get", urls)
	block := f.Block
	f.mu.Unlock()
	if block {
		<-ctx.Done()
		return tracker.Issue{}, &tracker.Error{Kind: tracker.NotReached, Err: ctx.Err(), Refs: urls}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failure("Get", urls); err != nil {
		return tracker.Issue{}, err
	}
	url := r.URL
	if to, ok := f.Transfers[url]; ok {
		url = to
	}
	if issue, ok := f.Issues[url]; ok {
		return f.withRef(issue, url), nil
	}
	return tracker.Issue{}, &tracker.Error{Kind: tracker.NotFound, Refs: urls}
}

// Updated answers by URL, one recorded call per repo.
func (f *Fake) Updated(ctx context.Context, asks []tracker.Ask) (map[string]tracker.Answer, []string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var all []string
	for _, a := range asks {
		all = append(all, a.Ref.URL)
	}
	f.checkStrict("Updated", all)

	groups := map[string][]tracker.Ask{}
	for _, a := range asks {
		repo := repoOf(a.Ref.URL)
		groups[repo] = append(groups[repo], a)
	}
	repos := make([]string, 0, len(groups))
	for repo := range groups {
		repos = append(repos, repo)
	}
	sort.Strings(repos)

	answers := map[string]tracker.Answer{}
	var missing []string
	var errs []error
	var stop tracker.ErrorKind // the first failure that stops the run
	for _, repo := range repos {
		group := groups[repo]
		urls := make([]string, len(group))
		for i, a := range group {
			urls[i] = a.Ref.URL
		}
		if ctx.Err() != nil {
			errs = append(errs, &tracker.Error{Kind: tracker.NotReached, Err: ctx.Err(), Refs: urls})
			continue
		}
		if stop != 0 {
			errs = append(errs, &tracker.Error{Kind: stop, Refs: urls})
			continue
		}
		f.Calls = append(f.Calls, Call{Op: "Updated", Refs: urls})
		var err error
		if f.Block {
			f.mu.Unlock()
			<-ctx.Done()
			f.mu.Lock()
			err = &tracker.Error{Kind: tracker.NotReached, Err: ctx.Err(), Refs: urls}
		} else {
			err = f.failure("Updated", urls)
		}
		if err != nil {
			var te *tracker.Error
			if errors.As(err, &te) && te.Kind.StopsRun() {
				stop = te.Kind
			}
			errs = append(errs, err)
			continue
		}
		for _, a := range group {
			issue, ok := f.Issues[a.Ref.URL]
			if !ok {
				missing = append(missing, a.Ref.URL)
				continue
			}
			ans := tracker.Answer{Updated: issue.Updated}
			if a.Content {
				c := f.withRef(issue, a.Ref.URL)
				ans.Issue = &c
			}
			answers[a.Ref.URL] = ans
		}
	}
	return answers, missing, errors.Join(errs...)
}

// checkStrict fails the strict test for each URL the fake wasn't set up for.
// The caller holds f.mu.
func (f *Fake) checkStrict(op string, urls []string) {
	if f.strict == nil {
		return
	}
	for _, u := range urls {
		_, inIssues := f.Issues[u]
		_, inTransfers := f.Transfers[u]
		_, inErrs := f.Errs[u]
		if !inIssues && !inTransfers && !inErrs {
			f.strict.Errorf("unexpected tracker call: %s %v", op, urls)
			return
		}
	}
}

// failure returns the error set for the op, or for any of the URLs, as a
// *tracker.Error covering urls; nil when none is set. The caller holds f.mu.
func (f *Fake) failure(op string, urls []string) error {
	err, ok := f.Errs[op]
	for _, u := range urls {
		if e, found := f.Errs[u]; found && !ok {
			err, ok = e, true
		}
	}
	if !ok || err == nil {
		return nil
	}
	var te *tracker.Error
	if errors.As(err, &te) {
		c := *te
		c.Refs = urls
		return &c
	}
	return &tracker.Error{Kind: tracker.Unreachable, Err: err, Refs: urls}
}

// withRef returns the issue with its Ref set to url and the name that url parses to.
func (f *Fake) withRef(issue tracker.Issue, url string) tracker.Issue {
	ref := tracker.Ref{URL: url}
	if parsed, err := github.ParseURL(url); err == nil {
		ref.Name = parsed.Name
	}
	issue.Ref = ref
	return issue
}

// repoOf returns the owner/repo part of an issue address, or "" when it
// isn't one.
func repoOf(url string) string {
	ref, err := github.ParseURL(url)
	if err != nil {
		return ""
	}
	repo, _, _ := strings.Cut(ref.Name, "#")
	return repo
}
