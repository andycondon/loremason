//go:build slow && unix

package github

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/slowtest"
)

func TestExecRunnerDoesNotHangOnLeftoverChild(t *testing.T) {
	old := waitDelay
	waitDelay = 100 * time.Millisecond
	t.Cleanup(func() { waitDelay = old })
	// gh leaves a child holding stdout open after it is killed. Cancel only
	// once the child exists, so the test doesn't race gh's start-up: gh
	// writes to a FIFO after it starts the child, and the test waits to read.
	ready := filepath.Join(t.TempDir(), "ready")
	if err := syscall.Mkfifo(ready, 0o600); err != nil {
		t.Fatal(err)
	}
	slowtest.FakeProgram(t, "gh", "sleep 3 &\necho > "+ready+"\nexec sleep 3")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		if f, err := os.Open(ready); err == nil { // blocks until gh writes
			io.Copy(io.Discard, f)
			f.Close()
		}
		cancel()
	}()
	start := time.Now()
	_, err := ExecRunner{}.Run(ctx, "", "issue", "view")
	if err == nil {
		t.Fatal("want an error")
	}
	// The skill's exception to "No test checks a wall-clock bound": "a test
	// proving a duration cuts a wait short may bound it, with a comment".
	// WaitDelay is that duration. The leftover child holds stdout for 3s; the
	// bound is generous.
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Run took %v; WaitDelay should have cut it short", d)
	}
}
