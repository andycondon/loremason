//go:build slow

package goload_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/gosymbols/goload"
)

func skipWithoutGo(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go")
	}
}

func TestLoadGivesTheRootPackages(t *testing.T) {
	t.Parallel()
	skipWithoutGo(t)
	dir, err := filepath.Abs("testdata/gomod")
	require.NoError(t, err)

	pkgs, err := goload.Load(context.Background(), dir, []string{"./..."})

	require.NoError(t, err)
	require.Len(t, pkgs, 2)
	assert.Equal(t, "example.com/gomod/p", pkgs[0].Path)
	assert.Equal(t, "example.com/gomod/q", pkgs[1].Path)
	for _, p := range pkgs {
		assert.NotEmpty(t, p.Files, p.Path)
		assert.NotNil(t, p.Types, p.Path)
		require.NotNil(t, p.Info, p.Path)
		assert.NotEmpty(t, p.Info.Defs, p.Path)
	}
}

func TestLoadRefusesCodeThatDoesNotBuild(t *testing.T) {
	t.Parallel()
	skipWithoutGo(t)
	dir := t.TempDir()
	require.NoError(t, os.CopyFS(dir, os.DirFS("testdata/gomod")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "p", "broken.go"),
		[]byte("package p\n\nfunc broken() int { return \"x\" }\n"), 0o644))

	pkgs, err := goload.Load(context.Background(), dir, []string{"./..."})

	assert.Nil(t, pkgs)
	var be *goload.BuildError
	require.True(t, errors.As(err, &be))
	require.NotEmpty(t, be.Errors)
	assert.Contains(t, be.Errors[0], "broken.go:3:")
	assert.True(t, len(err.Error()) > 0 && err.Error()[:len("the code doesn't build:")] == "the code doesn't build:")
}
