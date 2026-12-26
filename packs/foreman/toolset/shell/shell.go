// Package shell is the adapter that runs a toolset's install command, and any
// other command, with sh. The commands in cmd/mason and cmd/foreman build it;
// domain code takes a toolset.Installer or a toolset.Runner instead.
package shell

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// Installer installs a toolset by running its install command with sh -c.
type Installer struct {
	Dir    string    // the folder the command runs in; empty means the current one
	Env    []string  // the command's environment, as os/exec reads it; nil means this process's
	Stdout io.Writer // where the command's standard output goes; nil discards it
	Stderr io.Writer // where the command's standard error goes; nil discards it
}

var _ toolset.Installer = Installer{}

// Install runs the toolset's install command and fails, naming the toolset,
// when the command can't start or exits non-zero.
func (in Installer) Install(ctx context.Context, t toolset.Toolset) error {
	cmd := exec.CommandContext(ctx, "sh", "-c", string(t.Install))
	cmd.Dir = in.Dir
	cmd.Env = in.Env
	cmd.Stdout = in.Stdout
	cmd.Stderr = in.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return fmt.Errorf("%s: its install command failed: %w", t.Name, err)
		}
		return fmt.Errorf("%s: sh couldn't start: %w", t.Name, err)
	}
	return nil
}

// grace is how long a stopped command has, after SIGTERM, to stop what it
// started before SIGKILL.
const grace = 3 * time.Second

// Runner runs a command with sh -c and stops it when the context ends: its
// process group gets SIGTERM, and SIGKILL if any of it is left after a grace
// period of 3 seconds. A process the command started in another group stops
// only if its parent stops it. Where there are no process groups, sh alone is
// killed, without a grace period.
type Runner struct {
	Dir    string    // the folder the command runs in; empty means the current one
	Env    []string  // the command's environment, as os/exec reads it; nil means this process's
	Stdout io.Writer // where the command's standard output goes; nil discards it
	Stderr io.Writer // where the command's standard error goes; nil discards it
}

var _ toolset.Runner = Runner{}

// Run runs the command and returns an error wrapping ctx.Err() when the
// context ended first, or one naming the exit when the command failed.
func (r Runner) Run(ctx context.Context, command toolset.Command) error {
	cmd := exec.CommandContext(ctx, "sh", "-c", string(command))
	cmd.Dir = r.Dir
	cmd.Env = r.Env
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr
	// Longer than grace, so the group has had its SIGKILL before os/exec
	// gives up on sh and on any output still held open.
	cmd.WaitDelay = grace + 2*time.Second
	wait := ownGroup(cmd)
	err := cmd.Run()
	wait()
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("stopped: %w", ctx.Err())
		}
		return fmt.Errorf("exited: %w", err)
	}
	return nil
}
