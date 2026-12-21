// Package shell is the adapter that runs a toolset's install command. cmd/mason
// builds it; domain code takes a toolset.Installer instead.
package shell

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"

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
