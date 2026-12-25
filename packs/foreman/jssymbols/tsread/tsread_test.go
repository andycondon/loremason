package tsread_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/jssymbols/tsread"
)

func TestReadFailsWithoutTheCompiler(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	files, err := tsread.Read(context.Background(), nil)

	assert.Nil(t, files)
	assert.ErrorContains(t, err, "the TypeScript compiler is missing")
	assert.ErrorContains(t, err, "npm install -g typescript@6.0.3")
}

func TestReadRefusesACompilerWithoutItsLibrary(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	require.NoError(t, os.Mkdir(bin, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "tsc"), []byte("#!/bin/sh\n"), 0o755))
	t.Setenv("PATH", bin)

	files, err := tsread.Read(context.Background(), nil)

	assert.Nil(t, files)
	assert.ErrorContains(t, err, "can't be used")
	assert.ErrorContains(t, err, "npm install -g typescript@6.0.3")
}
