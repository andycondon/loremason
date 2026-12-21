//go:build slow

package shell_test

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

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
