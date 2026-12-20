//go:build slow

package github

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/slowtest"
	"github.com/andycondon/loremason/packs/foreman/tracker"
)

func TestExecRunnerWithoutGh(t *testing.T) {
	t.Setenv("PATH", "")
	_, err := ExecRunner{}.Run(context.Background(), "", "version")
	if err == nil || !strings.Contains(err.Error(), "isn't installed") {
		t.Errorf("err = %v, want the not-installed error", err)
	}
	if !slowtest.IsNotFound(err) {
		t.Errorf("err = %v, want it to wrap exec.ErrNotFound", err)
	}
	if got := classify(err); got.Kind != tracker.Unreachable {
		t.Errorf("classify kind = %d, want Unreachable", got.Kind)
	}
}

func TestExecRunnerPassesEnvToGh(t *testing.T) {
	dir := t.TempDir()
	slowtest.FakeProgram(t, "gh", `printf '%s' "$FROM_ENV" > `+dir+`/env`)
	if _, err := (ExecRunner{Env: []string{"FROM_ENV=hello"}}).Run(context.Background(), "", "api", "x"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "env")); string(got) != "hello" {
		t.Errorf("FROM_ENV = %q, want hello", got)
	}
}

func TestExecRunnerNeverPrompts(t *testing.T) {
	dir := t.TempDir()
	slowtest.FakeProgram(t, "gh", `printf '%s' "$GH_PROMPT_DISABLED" > `+dir+`/env; cat > `+dir+`/stdin; echo partial; exit 4`)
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

func TestExecRunnerStderrWrapsTheCause(t *testing.T) {
	slowtest.FakeProgram(t, "gh", "echo 'no such issue' >&2; exit 3")
	_, err := ExecRunner{}.Run(context.Background(), "", "issue", "view")
	if err == nil || !strings.HasPrefix(err.Error(), "gh issue view: no such issue") {
		t.Fatalf("err = %v, want gh's stderr after the first two args", err)
	}
	if code, ok := slowtest.ExitCode(err); !ok || code != 3 {
		t.Errorf("err = %v, want it to wrap the ExitError", err)
	}
}

func TestExecRunnerErrorOmitsTheCommandLine(t *testing.T) {
	slowtest.FakeProgram(t, "gh", "echo 'error connecting to api.github.com' >&2; exit 1")
	_, err := ExecRunner{}.Run(context.Background(), "", "api", "graphql", "-f", "query=SECRETQUERY")
	if err == nil || err.Error() != "gh api graphql: error connecting to api.github.com: exit status 1" {
		t.Fatalf("err = %v", err)
	}
}

func TestExecRunnerContextEndWrapsContextError(t *testing.T) {
	slowtest.FakeProgram(t, "gh", "exec sleep 5")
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
	slowtest.FakeProgram(t, "gh", "sleep 3 &\ntouch "+ready+"\nexec sleep 3")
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

func TestExecRunnerLeftoverChildAfterSuccessStillSucceeds(t *testing.T) {
	old := waitDelay
	waitDelay = 100 * time.Millisecond
	t.Cleanup(func() { waitDelay = old })
	slowtest.FakeProgram(t, "gh", "sleep 2 &\necho "+issueURL+"\nexit 0")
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
	slowtest.FakeProgram(t, "gh", "sleep 2 &\necho boom >&2\nexit 3")
	if _, err := (ExecRunner{}).Run(context.Background(), "", "issue", "view"); err == nil {
		t.Fatal("want an error from a failing gh")
	}
}

func TestClassifyExitFour(t *testing.T) {
	slowtest.FakeProgram(t, "gh", "exit 4")
	_, err := ExecRunner{}.Run(context.Background(), "", "api")
	if got := classify(err); got.Kind != tracker.NotLoggedIn || got.Err != err {
		t.Errorf("classify = %v (kind %d), want NotLoggedIn wrapping the original", got, got.Kind)
	}
}
