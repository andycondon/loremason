package github

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/packs/foreman/tracker"
)

// fakeRunner records what it was asked to run and returns canned output and
// error together. When outs is set, call k (from 0) answers with outs[k] and
// errs[k] (errs may be shorter), instead of out and err.
type fakeRunner struct {
	out   string
	err   error
	outs  []string
	errs  []error
	calls int
	stdin string
	args  []string
	all   [][]string
}

func (f *fakeRunner) Run(_ context.Context, stdin string, args ...string) (string, error) {
	k := f.calls
	f.calls++
	f.stdin = stdin
	f.args = args
	f.all = append(f.all, args)
	if f.outs != nil {
		var err error
		if k < len(f.errs) {
			err = f.errs[k]
		}
		return f.outs[k], err
	}
	return f.out, f.err
}

const issueURL = "https://github.com/acme/widgets/issues/12"

func TestParseURL(t *testing.T) {
	good := []struct{ in, url, name string }{
		{issueURL, issueURL, "acme/widgets#12"},
		{issueURL + "/", issueURL, "acme/widgets#12"},
		{issueURL + "#issuecomment-5", issueURL, "acme/widgets#12"},
		{issueURL + "?foo=bar", issueURL, "acme/widgets#12"},
	}
	for _, c := range good {
		got, err := ParseURL(c.in)
		if err != nil {
			t.Errorf("ParseURL(%q): %v", c.in, err)
			continue
		}
		if got.URL != c.url || got.Name != c.name {
			t.Errorf("ParseURL(%q) = %+v, want %s / %s", c.in, got, c.url, c.name)
		}
	}
	bad := []string{
		"",
		"https://github.com/acme/widgets/pull/12",
		"https://gitlab.com/acme/widgets/issues/12",
		"http://github.com/acme/widgets/issues/12",
		"https://github.com/acme/widgets/issues",
		"https://github.com/acme/widgets/issues/abc",
		"https://github.com/acme/widgets/issues/0",
		"https://github.com/acme/widgets/issues/12/extra",
		"https://github.com/acme/issues/12",
		"acme/widgets#12",
		"https://user@github.com/acme/widgets/issues/12",
		"https://user:pw@github.com/acme/widgets/issues/12",
		"https://github.com/../widgets/issues/12",
		"https://github.com/acme/../issues/12",
		"https://github.com/./widgets/issues/12",
		"https://github.com/ac%20me/widgets/issues/12",
		"https://github.com/acme/wid$gets/issues/12",
	}
	for _, in := range bad {
		_, err := ParseURL(in)
		if err == nil {
			t.Errorf("ParseURL(%q) succeeded, want an error", in)
		} else if !strings.Contains(err.Error(), "expected https://github.com/") {
			t.Errorf("ParseURL(%q) error %q doesn't say what was expected", in, err)
		}
	}
}

func TestCreateArgsAndStdin(t *testing.T) {
	cases := []struct {
		repo string
		want []string
	}{
		{"", []string{"issue", "create", "--title", "Fix it", "--body-file", "-"}},
		{"acme/widgets", []string{"issue", "create", "--title", "Fix it", "--body-file", "-", "--repo", "acme/widgets"}},
	}
	for _, c := range cases {
		f := &fakeRunner{out: issueURL + "\n"}
		g := &GitHub{Repo: c.repo, Run: f}
		ref, err := g.Create(context.Background(), tracker.Draft{Title: "Fix it", Body: "the body\n"})
		if err != nil {
			t.Fatalf("repo %q: %v", c.repo, err)
		}
		if !reflect.DeepEqual(f.args, c.want) {
			t.Errorf("repo %q: args = %q, want %q", c.repo, f.args, c.want)
		}
		if f.stdin != "the body\n" {
			t.Errorf("repo %q: stdin = %q", c.repo, f.stdin)
		}
		if ref.URL != issueURL || ref.Name != "acme/widgets#12" {
			t.Errorf("repo %q: ref = %+v", c.repo, ref)
		}
	}
}

func TestCreateTakesLastLine(t *testing.T) {
	f := &fakeRunner{out: "Creating issue in acme/widgets\n\n" + issueURL + "\n\n"}
	ref, err := (&GitHub{Run: f}).Create(context.Background(), tracker.Draft{Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	if ref.URL != issueURL {
		t.Errorf("ref = %+v", ref)
	}
}

func TestCreateRefusals(t *testing.T) {
	t.Run("empty title", func(t *testing.T) {
		f := &fakeRunner{out: issueURL}
		_, err := (&GitHub{Run: f}).Create(context.Background(), tracker.Draft{Title: "  ", Body: "b"})
		if err == nil {
			t.Fatal("want an error")
		}
		if f.calls != 0 {
			t.Errorf("runner was called %d times", f.calls)
		}
	})
	t.Run("runner error", func(t *testing.T) {
		boom := errors.New("gh said no")
		_, err := (&GitHub{Run: &fakeRunner{err: boom}}).Create(context.Background(), tracker.Draft{Title: "t"})
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want the runner's error", err)
		}
	})
	t.Run("unparseable URL", func(t *testing.T) {
		_, err := (&GitHub{Run: &fakeRunner{out: "not a url\n"}}).Create(context.Background(), tracker.Draft{Title: "t"})
		if err == nil {
			t.Error("want an error")
		}
	})
}

// restReply is gh api's answer for an issue.
func restReply(state, htmlURL string) string {
	return `{"title":"Fix it","body":"details","state":"` + state + `","html_url":"` + htmlURL + `","updated_at":"2026-03-04T05:06:07Z"}`
}

func TestGet(t *testing.T) {
	for state, want := range map[string]tracker.State{"open": tracker.Open, "closed": tracker.Closed} {
		f := &fakeRunner{out: restReply(state, issueURL)}
		got, err := (&GitHub{Repo: "acme/other", Run: f}).Get(context.Background(), tracker.Ref{URL: issueURL})
		if err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		wantArgs := []string{"api", "repos/acme/widgets/issues/12"}
		if !reflect.DeepEqual(f.args, wantArgs) {
			t.Errorf("args = %q, want %q", f.args, wantArgs)
		}
		if f.stdin != "" {
			t.Errorf("stdin = %q, want none", f.stdin)
		}
		want := tracker.Issue{
			Ref:   tracker.Ref{URL: issueURL, Name: "acme/widgets#12"},
			Title: "Fix it", Body: "details", State: want,
			Updated: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC),
		}
		if got != want {
			t.Errorf("%s: got %+v, want %+v", state, got, want)
		}
	}
}

func TestGetNullBodyIsEmpty(t *testing.T) {
	f := &fakeRunner{out: `{"title":"t","body":null,"state":"open","html_url":"` + issueURL + `"}`}
	got, err := (&GitHub{Run: f}).Get(context.Background(), tracker.Ref{URL: issueURL})
	if err != nil || got.Body != "" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestGetFollowsATransfer(t *testing.T) {
	moved := "https://github.com/acme/gadgets/issues/3"
	f := &fakeRunner{out: restReply("open", moved)}
	got, err := (&GitHub{Run: f}).Get(context.Background(), tracker.Ref{URL: issueURL})
	if err != nil {
		t.Fatal(err)
	}
	if got.Ref.URL != moved || got.Ref.Name != "acme/gadgets#3" {
		t.Errorf("ref = %+v", got.Ref)
	}
}

func TestGetRefusals(t *testing.T) {
	ref := tracker.Ref{URL: issueURL}
	kindOf := func(t *testing.T, err error) tracker.ErrorKind {
		t.Helper()
		var e *tracker.Error
		if !errors.As(err, &e) {
			t.Fatalf("err = %v, want a *tracker.Error", err)
		}
		return e.Kind
	}
	t.Run("unknown state", func(t *testing.T) {
		out := `{"title":"t","body":"b","state":"MERGED","html_url":"` + issueURL + `"}`
		_, err := (&GitHub{Run: &fakeRunner{out: out}}).Get(context.Background(), ref)
		if err == nil || !strings.Contains(err.Error(), "MERGED") {
			t.Errorf("err = %v, want one naming MERGED", err)
		}
	})
	t.Run("invalid JSON", func(t *testing.T) {
		_, err := (&GitHub{Run: &fakeRunner{out: "{nope"}}).Get(context.Background(), ref)
		if kindOf(t, err) != tracker.Unreachable {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("pull_request key", func(t *testing.T) {
		out := `{"title":"t","body":"b","state":"open","html_url":"` + issueURL + `","pull_request":{"url":"x"}}`
		_, err := (&GitHub{Run: &fakeRunner{out: out}}).Get(context.Background(), ref)
		if kindOf(t, err) != tracker.NotFound {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("pull html_url", func(t *testing.T) {
		out := `{"title":"t","body":"b","state":"open","html_url":"https://github.com/acme/widgets/pull/12"}`
		_, err := (&GitHub{Run: &fakeRunner{out: out}}).Get(context.Background(), ref)
		if kindOf(t, err) != tracker.NotFound {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("bad address never reaches gh", func(t *testing.T) {
		f := &fakeRunner{out: "{}"}
		_, err := (&GitHub{Run: f}).Get(context.Background(), tracker.Ref{URL: "--web"})
		if err == nil || !strings.Contains(err.Error(), "expected https://github.com/") {
			t.Errorf("err = %v, want the address error", err)
		}
		if f.calls != 0 {
			t.Errorf("runner was called %d times", f.calls)
		}
	})
	t.Run("runner error", func(t *testing.T) {
		boom := errors.New("gh said no")
		_, err := (&GitHub{Run: &fakeRunner{err: boom}}).Get(context.Background(), ref)
		var e *tracker.Error
		if !errors.Is(err, boom) || !errors.As(err, &e) || e.Kind != tracker.Unreachable || !reflect.DeepEqual(e.Refs, []string{issueURL}) {
			t.Errorf("err = %v, want the runner's error as Unreachable covering the issue", err)
		}
	})
}

func TestClassify(t *testing.T) {
	exit4 := func() error {
		fakeGh(t, "exit 4")
		_, err := ExecRunner{}.Run(context.Background(), "", "api")
		return err
	}()
	cases := []struct {
		name string
		err  error
		want tracker.ErrorKind
	}{
		{"exit 4", exit4, tracker.NotLoggedIn},
		{"auth login text", errors.New("To get started with GitHub CLI, please run:  gh auth login"), tracker.NotLoggedIn},
		{"429", errors.New("gh api: HTTP 429 (HTTP 429)"), tracker.RateLimited},
		{"403 rate limit", errors.New("API rate limit exceeded for user (HTTP 403)"), tracker.RateLimited},
		{"403 sso", errors.New("Resource protected by organization SAML enforcement (HTTP 403)"), tracker.NotFound},
		{"404", errors.New("Not Found (HTTP 404)"), tracker.NotFound},
		{"410", errors.New("Gone (HTTP 410)"), tracker.NotFound},
		{"deadline", fmt.Errorf("gh api: %w", context.DeadlineExceeded), tracker.NotReached},
		{"not installed", fmt.Errorf("gh isn't installed: %w", exec.ErrNotFound), tracker.Unreachable},
		{"500", errors.New("Server Error (HTTP 500)"), tracker.Unreachable},
		{"other", errors.New("something odd"), tracker.Unreachable},
	}
	for _, c := range cases {
		got := classify(c.err)
		if got.Kind != c.want {
			t.Errorf("%s: kind %d, want %d", c.name, got.Kind, c.want)
		}
		if got.Err != c.err {
			t.Errorf("%s: Err = %v, want the original", c.name, got.Err)
		}
	}
}

func TestExecRunnerWithoutGh(t *testing.T) {
	t.Setenv("PATH", "")
	_, err := ExecRunner{}.Run(context.Background(), "", "version")
	if err == nil || !strings.Contains(err.Error(), "isn't installed") {
		t.Errorf("err = %v, want the not-installed error", err)
	}
	if !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("err = %v, want it to wrap exec.ErrNotFound", err)
	}
}

func TestExecRunnerPassesEnvToGh(t *testing.T) {
	dir := t.TempDir()
	fakeGh(t, `printf '%s' "$FROM_ENV" > `+dir+`/env`)
	if _, err := (ExecRunner{Env: []string{"FROM_ENV=hello"}}).Run(context.Background(), "", "api", "x"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "env")); string(got) != "hello" {
		t.Errorf("FROM_ENV = %q, want hello", got)
	}
}

func TestExecRunnerNeverPrompts(t *testing.T) {
	dir := t.TempDir()
	fakeGh(t, `printf '%s' "$GH_PROMPT_DISABLED" > `+dir+`/env; cat > `+dir+`/stdin; echo partial; exit 4`)
	out, err := ExecRunner{Env: []string{"GH_PROMPT_DISABLED=0"}}.Run(context.Background(), "", "api", "x")
	if err == nil {
		t.Fatal("want an error")
	}
	if out != "partial\n" {
		t.Errorf("out = %q, want gh's stdout returned with the error", out)
	}
	if env, _ := os.ReadFile(filepath.Join(dir, "env")); string(env) != "1" {
		t.Errorf("GH_PROMPT_DISABLED = %q, want 1", env)
	}
	if in, _ := os.ReadFile(filepath.Join(dir, "stdin")); string(in) != "" {
		t.Errorf("stdin = %q, want none", in)
	}
	e := classify(err)
	if e.Kind != tracker.NotLoggedIn || !strings.Contains(e.Error(), "gh auth login") {
		t.Errorf("classify = %v (kind %d)", e, e.Kind)
	}
}

// fakeGh puts a gh script with the given body first on PATH.
func fakeGh(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func TestExecRunnerStderrWrapsTheCause(t *testing.T) {
	fakeGh(t, "echo 'no such issue' >&2; exit 3")
	_, err := ExecRunner{}.Run(context.Background(), "", "issue", "view")
	if err == nil || !strings.HasPrefix(err.Error(), "gh issue view: no such issue") {
		t.Fatalf("err = %v, want gh's stderr after the first two args", err)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Errorf("err = %v, want it to wrap the ExitError", err)
	}
}

func TestExecRunnerErrorOmitsTheCommandLine(t *testing.T) {
	fakeGh(t, "echo 'error connecting to api.github.com' >&2; exit 1")
	_, err := ExecRunner{}.Run(context.Background(), "", "api", "graphql", "-f", "query=SECRETQUERY")
	if err == nil || err.Error() != "gh api graphql: error connecting to api.github.com: exit status 1" {
		t.Fatalf("err = %v", err)
	}
}

func TestExecRunnerContextEndWrapsContextError(t *testing.T) {
	fakeGh(t, "exec sleep 5")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := ExecRunner{}.Run(ctx, "", "issue", "view")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want it to wrap context.DeadlineExceeded", err)
	}
}

func TestExecRunnerDoesNotHangOnLeftoverChild(t *testing.T) {
	old := waitDelay
	waitDelay = 100 * time.Millisecond
	t.Cleanup(func() { waitDelay = old })
	// gh leaves a child holding stdout open after it is killed. Cancel only
	// once the child exists, so the test doesn't race gh's start-up.
	ready := filepath.Join(t.TempDir(), "ready")
	fakeGh(t, "sleep 3 &\ntouch "+ready+"\nexec sleep 3")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for {
			if _, err := os.Stat(ready); err == nil {
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	start := time.Now()
	_, err := ExecRunner{}.Run(ctx, "", "issue", "view")
	if err == nil {
		t.Fatal("want an error")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Run took %v; WaitDelay should have cut it short", d)
	}
}

func TestNewRunsGhWithTheGivenEnvironment(t *testing.T) {
	env := []string{"PATH=/x", "GH_TOKEN=t"}
	g := New("acme/widgets", env)
	r, ok := g.Run.(ExecRunner)
	if !ok {
		t.Fatalf("New set Run to %T, want ExecRunner", g.Run)
	}
	if !slices.Equal(r.Env, env) {
		t.Errorf("ExecRunner.Env = %v, want %v", r.Env, env)
	}
}

func TestExecRunnerLeftoverChildAfterSuccessStillSucceeds(t *testing.T) {
	old := waitDelay
	waitDelay = 100 * time.Millisecond
	t.Cleanup(func() { waitDelay = old })
	fakeGh(t, "sleep 2 &\necho "+issueURL+"\nexit 0")
	f := &GitHub{}
	ref, err := f.Create(context.Background(), tracker.Draft{Title: "t", Body: "b"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if ref.URL != "https://github.com/acme/widgets/issues/12" {
		t.Errorf("ref = %+v", ref)
	}
}

// This is a behaviour check: a failing gh returns *exec.ExitError, not
// exec.ErrWaitDelay, so the ProcessState.Success() guard does not decide it.
func TestExecRunnerFailingGhWithLeftoverChildStillErrors(t *testing.T) {
	old := waitDelay
	waitDelay = 100 * time.Millisecond
	t.Cleanup(func() { waitDelay = old })
	fakeGh(t, "sleep 2 &\necho boom >&2\nexit 3")
	if _, err := (ExecRunner{}).Run(context.Background(), "", "issue", "view"); err == nil {
		t.Fatal("want an error from a failing gh")
	}
}

func TestGetPassesTheCanonicalURL(t *testing.T) {
	f := &fakeRunner{out: restReply("open", issueURL)}
	_, err := (&GitHub{Run: f}).Get(context.Background(), tracker.Ref{URL: "https://github.com//acme/widgets/issues/12/"})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.args[len(f.args)-1]; got != "repos/acme/widgets/issues/12" {
		t.Errorf("gh got %q, want the api path", got)
	}
}

func TestParse(t *testing.T) {
	ref, err := (&GitHub{}).Parse(issueURL + "/")
	if err != nil || ref.URL != issueURL {
		t.Errorf("Parse = %+v, %v", ref, err)
	}
}

// ---- Updated ----

const (
	widgets12 = "https://github.com/acme/widgets/issues/12"
	widgets13 = "https://github.com/acme/widgets/issues/13"
	gadgets5  = "https://github.com/acme/gadgets/issues/5"
)

func ask(url string, content bool) tracker.Ask {
	return tracker.Ask{Ref: tracker.Ref{URL: url}, Content: content}
}

func TestUpdatedOneCallPerRepo(t *testing.T) {
	f := &fakeRunner{outs: []string{
		`{"data":{"repository":{"i0":{"updatedAt":"2026-01-02T03:04:05Z"}}}}`,
		`{"data":{"repository":{"i0":{"updatedAt":"2026-02-02T03:04:05Z"},"i1":{"updatedAt":"2026-03-02T03:04:05Z","title":"T","body":null,"state":"CLOSED","url":"` + widgets13 + `"}}}}`,
	}}
	g := &GitHub{Run: f}
	answers, missing, err := g.Updated(context.Background(), []tracker.Ask{ask(widgets12, false), ask(gadgets5, false), ask(widgets13, true)})
	if err != nil || len(missing) != 0 {
		t.Fatalf("err = %v, missing = %v", err, missing)
	}
	if f.calls != 2 {
		t.Fatalf("calls = %d, want 2", f.calls)
	}
	// Repos in sorted order: gadgets first, then widgets.
	wantQ0 := "query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) { i0: issue(number: 5) { updatedAt } } }"
	want0 := []string{"api", "graphql", "-f", "owner=acme", "-f", "name=gadgets", "-f", "query=" + wantQ0}
	if !reflect.DeepEqual(f.all[0], want0) {
		t.Errorf("call 0 = %q, want %q", f.all[0], want0)
	}
	wantQ1 := "query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) { i0: issue(number: 12) { updatedAt } i1: issue(number: 13) { updatedAt title body state url } } }"
	if got := f.all[1][len(f.all[1])-1]; got != "query="+wantQ1 {
		t.Errorf("call 1 query = %q, want %q", got, wantQ1)
	}
	if a := answers[gadgets5]; !a.Updated.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) || a.Issue != nil {
		t.Errorf("gadgets answer = %+v", a)
	}
	if a := answers[widgets12]; a.Issue != nil || a.Updated.IsZero() {
		t.Errorf("widgets12 answer = %+v", a)
	}
	a := answers[widgets13]
	if a.Issue == nil || a.Issue.Title != "T" || a.Issue.Body != "" || a.Issue.State != tracker.Closed || a.Issue.Ref.Name != "acme/widgets#13" {
		t.Errorf("widgets13 answer = %+v", a)
	}
}

func TestUpdatedNotFound(t *testing.T) {
	t.Run("one issue", func(t *testing.T) {
		f := &fakeRunner{outs: []string{`{"data":{"repository":{"i0":null,"i1":{"updatedAt":"2026-01-02T03:04:05Z"}}},"errors":[{"type":"NOT_FOUND","path":["repository","i0"],"message":"Could not resolve"}]}`},
			errs: []error{errors.New("exit status 1")}}
		answers, missing, err := (&GitHub{Run: f}).Updated(context.Background(), []tracker.Ask{ask(widgets12, false), ask(widgets13, false)})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(missing, []string{widgets12}) {
			t.Errorf("missing = %v", missing)
		}
		if _, ok := answers[widgets13]; !ok || len(answers) != 1 {
			t.Errorf("answers = %v", answers)
		}
	})
	t.Run("repository", func(t *testing.T) {
		f := &fakeRunner{outs: []string{`{"data":{"repository":null},"errors":[{"type":"NOT_FOUND","path":["repository"],"message":"Could not resolve to a Repository"}]}`},
			errs: []error{errors.New("exit status 1")}}
		answers, missing, err := (&GitHub{Run: f}).Updated(context.Background(), []tracker.Ask{ask(widgets12, false), ask(widgets13, false)})
		if err != nil || len(answers) != 0 || !reflect.DeepEqual(missing, []string{widgets12, widgets13}) {
			t.Errorf("answers = %v, missing = %v, err = %v", answers, missing, err)
		}
	})
}

func TestUpdatedRateLimitedStopsTheRun(t *testing.T) {
	f := &fakeRunner{outs: []string{`{"data":null,"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded"}]}`},
		errs: []error{errors.New("exit status 1")}}
	answers, missing, err := (&GitHub{Run: f}).Updated(context.Background(), []tracker.Ask{ask(widgets12, false), ask(gadgets5, false)})
	if f.calls != 1 {
		t.Errorf("calls = %d, want 1", f.calls)
	}
	if len(answers) != 0 || len(missing) != 0 {
		t.Errorf("answers = %v, missing = %v", answers, missing)
	}
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("err = %T, want a join", err)
	}
	var refs []string
	for _, e := range joined.Unwrap() {
		te, ok := e.(*tracker.Error)
		if !ok || te.Kind != tracker.RateLimited {
			t.Errorf("part = %v", e)
			continue
		}
		refs = append(refs, te.Refs...)
	}
	if !reflect.DeepEqual(refs, []string{gadgets5, widgets12}) {
		t.Errorf("refs = %v", refs)
	}
	var e *tracker.Error
	if !errors.As(err, &e) || e.Kind != tracker.RateLimited {
		t.Errorf("errors.As = %v", e)
	}
}

func TestUpdatedOtherGraphQLErrorIsUnreachableAndDoesNotStop(t *testing.T) {
	f := &fakeRunner{
		outs: []string{`{"errors":[{"type":"SERVICE_UNAVAILABLE","message":"try later"}]}`, `{"data":{"repository":{"i0":{"updatedAt":"2026-01-02T03:04:05Z"}}}}`},
		errs: []error{errors.New("exit status 1")},
	}
	answers, _, err := (&GitHub{Run: f}).Updated(context.Background(), []tracker.Ask{ask(gadgets5, false), ask(widgets12, false)})
	var e *tracker.Error
	if !errors.As(err, &e) || e.Kind != tracker.Unreachable || !strings.Contains(e.Error(), "try later") || !reflect.DeepEqual(e.Refs, []string{gadgets5}) {
		t.Errorf("err = %v", err)
	}
	if f.calls != 2 || len(answers) != 1 {
		t.Errorf("calls = %d, answers = %v", f.calls, answers)
	}
}

func TestUpdatedUnparsableOutputTakesTheClassifiedFailure(t *testing.T) {
	f := &fakeRunner{err: errors.New("gh api graphql: Not Found (HTTP 404)")}
	_, _, err := (&GitHub{Run: f}).Updated(context.Background(), []tracker.Ask{ask(widgets12, false)})
	var e *tracker.Error
	if !errors.As(err, &e) || e.Kind != tracker.NotFound || !reflect.DeepEqual(e.Refs, []string{widgets12}) {
		t.Errorf("err = %v", err)
	}
}

func TestUpdatedCancelledContextMakesNoCall(t *testing.T) {
	f := &fakeRunner{out: "{}"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := (&GitHub{Run: f}).Updated(ctx, []tracker.Ask{ask(widgets12, false)})
	var e *tracker.Error
	if f.calls != 0 || !errors.As(err, &e) || e.Kind != tracker.NotReached || !reflect.DeepEqual(e.Refs, []string{widgets12}) {
		t.Errorf("calls = %d, err = %v", f.calls, err)
	}
}

func TestUpdatedBadAddressIsItsOwnError(t *testing.T) {
	f := &fakeRunner{out: "{}"}
	_, _, err := (&GitHub{Run: f}).Updated(context.Background(), []tracker.Ask{ask("--web", false)})
	var e *tracker.Error
	if f.calls != 0 || !errors.As(err, &e) || e.Kind != tracker.Unreachable || !reflect.DeepEqual(e.Refs, []string{"--web"}) {
		t.Errorf("calls = %d, err = %v", f.calls, err)
	}
}
