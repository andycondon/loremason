// Package toolsettest holds a recording Installer and Runner for tests, so no
// test runs an install command or any other command, and the contract each
// port meets. Only tests import it.
package toolsettest

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// Installer installs from memory: it fails a toolset named in Fail and
// records each other one in Installed.
type Installer struct {
	// Fail holds, by toolset name, the error that install gives.
	Fail map[string]error
	// Installed are the names of the toolsets installed, in call order.
	Installed []string
}

// Install fails with the toolset's name and its Fail error, or records it.
func (i *Installer) Install(_ context.Context, t toolset.Toolset) error {
	if err, ok := i.Fail[t.Name]; ok {
		return fmt.Errorf("%s: %w", t.Name, err)
	}
	i.Installed = append(i.Installed, t.Name)
	return nil
}

// InstallerContract is the test every Installer meets: it installs the
// toolset that works, and fails the one that fails with an error naming it.
func InstallerContract(t *testing.T, in toolset.Installer, works, fails toolset.Toolset) {
	t.Helper()
	require.NoError(t, in.Install(context.Background(), works))
	err := in.Install(context.Background(), fails)
	require.Error(t, err)
	assert.Contains(t, err.Error(), fails.Name)
}

// Runner is a toolset.Runner that records the commands it runs. Set Block to
// make Run wait for the context to end, or Err to make it fail; read Ran after
// the calls return.
type Runner struct {
	Block bool              // Run waits for the context to end and returns its error
	Err   error             // what Run returns when Block is false
	Ran   []toolset.Command // the commands run, in the order asked
}

// Run records the command, then waits for the context when Block is set, or
// returns Err.
func (r *Runner) Run(ctx context.Context, command toolset.Command) error {
	r.Ran = append(r.Ran, command)
	if r.Block {
		<-ctx.Done()
		return ctx.Err()
	}
	return r.Err
}

// RunnerContract checks what every toolset.Runner does: given a command that
// never ends, it returns an error matching context.DeadlineExceeded once the
// context's deadline passes.
func RunnerContract(t *testing.T, r toolset.Runner, blocks toolset.Command) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	err := r.Run(ctx, blocks)
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.DeadlineExceeded), "got %v", err)
}
