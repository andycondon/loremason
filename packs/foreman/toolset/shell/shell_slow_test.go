//go:build slow

package shell_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/andycondon/loremason/packs/foreman/toolset/shell"
	"github.com/andycondon/loremason/packs/foreman/toolset/toolsettest"
)

func TestInstallerMeetsTheInstallerContract(t *testing.T) {
	t.Parallel()
	in := shell.Installer{Dir: t.TempDir(), Stdout: io.Discard, Stderr: io.Discard}
	works := toolset.Toolset{Name: "works", Install: "true"}
	fails := toolset.Toolset{Name: "fails", Install: "exit 3"}
	toolsettest.InstallerContract(t, in, works, fails)
	err := in.Install(context.Background(), fails)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "its install command failed: exit status 3")
}

func TestInstallerRunsInDirAndStreamsOutput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	in := shell.Installer{Dir: dir, Stdout: &stdout, Stderr: &stderr}
	require.NoError(t, in.Install(context.Background(), toolset.Toolset{Name: "pwd", Install: "pwd; echo oops >&2"}))
	want, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	// sh's pwd may print the folder through a symlink (/var on macOS), so
	// resolve what it printed too.
	got, err := filepath.EvalSymlinks(strings.TrimSpace(stdout.String()))
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, "oops\n", stderr.String())
}

func TestRunnerMeetsTheRunnerContract(t *testing.T) {
	t.Parallel()
	toolsettest.RunnerContract(t, shell.Runner{Dir: t.TempDir()}, "sleep 30")
}

func TestRunnerStopsTheProcessGroup(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := shell.Runner{Dir: dir}.Run(ctx, "sleep 30 & echo $! > pid; wait")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	raw, err := os.ReadFile(filepath.Join(dir, "pid"))
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	require.NoError(t, err)
	// Wait on the event itself: the child is gone once signalling it fails.
	// The bound only keeps a failure from hanging the run.
	require.Eventually(t, func() bool { return syscall.Kill(pid, 0) != nil }, 5*time.Second, 10*time.Millisecond)
}
