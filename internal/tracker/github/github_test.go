package github

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/tracker"
)

// fakeRunner records what it was asked to run and returns canned output.
type fakeRunner struct {
	out   string
	err   error
	calls int
	stdin string
	args  []string
}

func (f *fakeRunner) Run(_ context.Context, stdin string, args ...string) (string, error) {
	f.calls++
	f.stdin = stdin
	f.args = args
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

func TestGet(t *testing.T) {
	reply := func(state string) string {
		return `{"title":"Fix it","body":"details","state":"` + state + `","url":"` + issueURL + `"}`
	}
	for state, want := range map[string]tracker.State{"OPEN": tracker.Open, "CLOSED": tracker.Closed} {
		f := &fakeRunner{out: reply(state)}
		got, err := (&GitHub{Repo: "acme/other", Run: f}).Get(context.Background(), tracker.Ref{URL: issueURL})
		if err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		wantArgs := []string{"issue", "view", "--json", "title,body,state,url", "--", issueURL}
		if !reflect.DeepEqual(f.args, wantArgs) {
			t.Errorf("args = %q, want %q", f.args, wantArgs)
		}
		if f.stdin != "" {
			t.Errorf("stdin = %q, want none", f.stdin)
		}
		want := tracker.Issue{
			Ref:   tracker.Ref{URL: issueURL, Name: "acme/widgets#12"},
			Title: "Fix it", Body: "details", State: want,
		}
		if got != want {
			t.Errorf("%s: got %+v, want %+v", state, got, want)
		}
	}
}

func TestGetRefusals(t *testing.T) {
	ref := tracker.Ref{URL: issueURL}
	t.Run("unknown state", func(t *testing.T) {
		out := `{"title":"t","body":"b","state":"MERGED","url":"` + issueURL + `"}`
		_, err := (&GitHub{Run: &fakeRunner{out: out}}).Get(context.Background(), ref)
		if err == nil || !strings.Contains(err.Error(), "MERGED") {
			t.Errorf("err = %v, want one naming MERGED", err)
		}
	})
	t.Run("invalid JSON", func(t *testing.T) {
		if _, err := (&GitHub{Run: &fakeRunner{out: "{nope"}}).Get(context.Background(), ref); err == nil {
			t.Error("want an error")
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
		if _, err := (&GitHub{Run: &fakeRunner{err: boom}}).Get(context.Background(), ref); !errors.Is(err, boom) {
			t.Errorf("err = %v, want the runner's error", err)
		}
	})
}

func TestExecRunnerWithoutGh(t *testing.T) {
	t.Setenv("PATH", "")
	_, err := ExecRunner{}.Run(context.Background(), "", "version")
	if err == nil || !strings.Contains(err.Error(), "isn't installed") {
		t.Errorf("err = %v, want the not-installed error", err)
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
	if err == nil || !strings.Contains(err.Error(), "no such issue") {
		t.Fatalf("err = %v, want gh's stderr", err)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Errorf("err = %v, want it to wrap the ExitError", err)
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

func TestNewLeavesTheDefaultRunnerToRunner(t *testing.T) {
	g := New("acme/widgets")
	if g.Run != nil {
		t.Errorf("New set Run to %T; runner() is the one place that picks the default", g.Run)
	}
	if _, ok := g.runner().(ExecRunner); !ok {
		t.Errorf("runner() = %T, want ExecRunner", g.runner())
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
	f := &fakeRunner{out: `{"title":"t","body":"b","state":"OPEN","url":"` + issueURL + `"}`}
	_, err := (&GitHub{Run: f}).Get(context.Background(), tracker.Ref{URL: "https://github.com//acme/widgets/issues/12/"})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.args[len(f.args)-1]; got != issueURL {
		t.Errorf("gh got %q, want %q", got, issueURL)
	}
}
