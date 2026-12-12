package trackertest

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/andycondon/loremason/packs/foreman/tracker"
)

const (
	a1 = "https://github.com/acme/alpha/issues/1"
	a2 = "https://github.com/acme/alpha/issues/2"
	b1 = "https://github.com/acme/beta/issues/1"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func issue(title string) tracker.Issue {
	return tracker.Issue{Title: title, Body: "body", State: tracker.Open, Updated: t0}
}

func seeded() *Fake {
	f := New()
	f.Issues[a1] = issue("a1")
	f.Issues[a2] = issue("a2")
	f.Issues[b1] = issue("b1")
	return f
}

func asks(content bool, urls ...string) []tracker.Ask {
	var out []tracker.Ask
	for _, u := range urls {
		out = append(out, tracker.Ask{Ref: tracker.Ref{URL: u}, Content: content})
	}
	return out
}

func kindOf(t *testing.T, err error) tracker.ErrorKind {
	t.Helper()
	var te *tracker.Error
	if !errors.As(err, &te) {
		t.Fatalf("err = %v, want a *tracker.Error", err)
	}
	return te.Kind
}

func TestUpdatedRecordsOneCallPerRepoInOrder(t *testing.T) {
	f := seeded()
	a := []tracker.Ask{
		{Ref: tracker.Ref{URL: b1}, Content: true},
		{Ref: tracker.Ref{URL: a2}},
		{Ref: tracker.Ref{URL: a1}},
	}
	answers, missing, err := f.Updated(context.Background(), a)
	if err != nil || len(missing) != 0 {
		t.Fatalf("err = %v, missing = %v", err, missing)
	}
	want := []Call{{"Updated", []string{a2, a1}}, {"Updated", []string{b1}}}
	if !reflect.DeepEqual(f.Calls, want) {
		t.Errorf("Calls = %v, want %v", f.Calls, want)
	}
	if answers[b1].Issue == nil || answers[b1].Issue.Title != "b1" || answers[b1].Issue.Ref.Name != "acme/beta#1" {
		t.Errorf("b1 answer = %+v, want content with ref", answers[b1])
	}
	if answers[a1].Issue != nil || !answers[a1].Updated.Equal(t0) {
		t.Errorf("a1 answer = %+v, want time only", answers[a1])
	}
	f.Reset()
	if len(f.Calls) != 0 {
		t.Errorf("Calls after Reset = %v", f.Calls)
	}
}

func TestTransfer(t *testing.T) {
	f := New()
	moved := "https://github.com/acme/gamma/issues/9"
	f.Issues[moved] = issue("moved")
	f.Transfers[a1] = moved

	_, missing, err := f.Updated(context.Background(), asks(false, a1))
	if err != nil || !reflect.DeepEqual(missing, []string{a1}) {
		t.Errorf("Updated: missing = %v, err = %v; want the old URL missing", missing, err)
	}
	got, err := f.Get(context.Background(), tracker.Ref{URL: a1})
	if err != nil || got.Ref.URL != moved || got.Ref.Name != "acme/gamma#9" || got.Title != "moved" {
		t.Errorf("Get = %+v, %v; want the issue at the new URL", got, err)
	}
}

func TestGetNotFound(t *testing.T) {
	f := New()
	_, err := f.Get(context.Background(), tracker.Ref{URL: a1})
	if kindOf(t, err) != tracker.NotFound {
		t.Errorf("err = %v, want NotFound", err)
	}
}

func TestErrsByURLFailOnlyThatRepo(t *testing.T) {
	f := seeded()
	f.Errs[b1] = errors.New("boom")
	answers, _, err := f.Updated(context.Background(), asks(false, a1, b1))
	if kindOf(t, err) != tracker.Unreachable {
		t.Errorf("err = %v, want Unreachable", err)
	}
	var te *tracker.Error
	errors.As(err, &te)
	if !reflect.DeepEqual(te.Refs, []string{b1}) {
		t.Errorf("Refs = %v, want [b1]", te.Refs)
	}
	if _, ok := answers[a1]; !ok {
		t.Errorf("alpha should answer; answers = %v", answers)
	}
	if _, ok := answers[b1]; ok {
		t.Errorf("beta should not answer")
	}
	if len(f.Calls) != 2 {
		t.Errorf("Calls = %v, want 2", f.Calls)
	}
}

func TestErrsByOp(t *testing.T) {
	f := seeded()
	f.Errs["Get"] = &tracker.Error{Kind: tracker.NotLoggedIn}
	_, err := f.Get(context.Background(), tracker.Ref{URL: a1})
	var te *tracker.Error
	if !errors.As(err, &te) || te.Kind != tracker.NotLoggedIn || !reflect.DeepEqual(te.Refs, []string{a1}) {
		t.Errorf("err = %+v, want NotLoggedIn covering a1", te)
	}
}

func TestRateLimitedStopsLaterGroups(t *testing.T) {
	f := seeded()
	f.Errs[a1] = &tracker.Error{Kind: tracker.RateLimited}
	answers, _, err := f.Updated(context.Background(), asks(false, a1, b1))
	if len(answers) != 0 {
		t.Errorf("answers = %v, want none", answers)
	}
	if want := []Call{{"Updated", []string{a1}}}; !reflect.DeepEqual(f.Calls, want) {
		t.Errorf("Calls = %v, want %v", f.Calls, want)
	}
	var kinds []tracker.ErrorKind
	var refs [][]string
	for _, e := range err.(interface{ Unwrap() []error }).Unwrap() {
		te := e.(*tracker.Error)
		kinds = append(kinds, te.Kind)
		refs = append(refs, te.Refs)
	}
	if !reflect.DeepEqual(kinds, []tracker.ErrorKind{tracker.RateLimited, tracker.RateLimited}) ||
		!reflect.DeepEqual(refs, [][]string{{a1}, {b1}}) {
		t.Errorf("kinds = %v, refs = %v", kinds, refs)
	}
}

func TestCancelledContextReachesNothing(t *testing.T) {
	f := seeded()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := f.Updated(ctx, asks(false, a1, b1))
	if kindOf(t, err) != tracker.NotReached || len(f.Calls) != 0 {
		t.Errorf("err = %v, Calls = %v; want NotReached and no calls", err, f.Calls)
	}
}

func TestBlockWaitsForDeadline(t *testing.T) {
	for _, op := range []string{"Get", "Updated"} {
		f := seeded()
		f.Block = true
		start := time.Now() // before the deadline is set, so a pause between can't make the wait look short
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		var err error
		if op == "Get" {
			_, err = f.Get(ctx, tracker.Ref{URL: a1})
		} else {
			_, _, err = f.Updated(ctx, asks(false, a1))
		}
		cancel()
		if kindOf(t, err) != tracker.NotReached {
			t.Errorf("%s: err = %v, want NotReached", op, err)
		}
		if time.Since(start) < 20*time.Millisecond {
			t.Errorf("%s returned before the deadline", op)
		}
	}
}

// recorder is a testing.TB that records Errorf instead of failing.
type recorder struct {
	testing.TB
	errs []string
}

func (r *recorder) Errorf(format string, args ...any) {
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}
func (r *recorder) Helper() {}

func TestStrict(t *testing.T) {
	r := &recorder{TB: t}
	f := NewStrict(r)
	f.Issues[a1] = issue("a1")
	f.Transfers[a2] = a1
	f.Errs[b1] = errors.New("x")

	f.Get(context.Background(), tracker.Ref{URL: a1})
	f.Get(context.Background(), tracker.Ref{URL: a2})
	f.Updated(context.Background(), asks(false, a1, b1))
	if _, err := f.Parse(a1); err != nil {
		t.Fatal(err)
	}
	f.Parse("not a url")
	if len(r.errs) != 0 {
		t.Fatalf("set-up calls flagged: %v", r.errs)
	}

	f.Get(context.Background(), tracker.Ref{URL: "https://github.com/acme/zed/issues/3"})
	f.Updated(context.Background(), asks(false, a1, "https://github.com/acme/zed/issues/4"))
	f.Create(context.Background(), tracker.Draft{Title: "x"})
	if len(r.errs) != 3 {
		t.Errorf("flagged %d times, want 3: %v", len(r.errs), r.errs)
	}
	for _, c := range f.Calls {
		if c.Op == "Parse" {
			t.Errorf("Parse was recorded: %v", f.Calls)
		}
	}
}

func TestConcurrentUpdated(t *testing.T) {
	f := seeded()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := f.Updated(context.Background(), asks(true, a1, b1)); err != nil {
				t.Error(err)
			}
			f.Get(context.Background(), tracker.Ref{URL: a1})
		}()
	}
	wg.Wait()
	if len(f.Calls) != 24 {
		t.Errorf("Calls = %d, want 24", len(f.Calls))
	}
}
