//go:build slow

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const showEnvironment = "SHOW_ENVIRONMENT"

// TestShowEnvironment is the stand-in claude when the test binary runs as it: it
// writes each variable it was handed, ended by a NUL. A shell script would not
// do, as a shell corrects a wrong PWD when it starts.
func TestShowEnvironment(*testing.T) {
	if os.Getenv(showEnvironment) == "" {
		return
	}
	for _, v := range os.Environ() {
		fmt.Print(v, "\x00")
	}
}

func TestClaudeIsNotToldWhereTheEvalWasRunFrom(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	bin := t.TempDir()
	require.NoError(t, os.Symlink(self, filepath.Join(bin, "claude")))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(showEnvironment, "1")
	was, before := t.TempDir(), t.TempDir()
	t.Setenv("PWD", was)
	t.Setenv("OLDPWD", before)
	dir := t.TempDir()

	out, err := execClaude(context.Background(), dir, "", []string{"-test.run=^TestShowEnvironment$"})

	require.NoError(t, err)
	var pwd []string
	for _, v := range strings.Split(string(out), "\x00") {
		if strings.HasPrefix(v, "PWD=") || strings.HasPrefix(v, "OLDPWD=") {
			pwd = append(pwd, v)
		}
	}
	assert.Equal(t, []string{"PWD=" + dir}, pwd)
	assert.NotContains(t, string(out), was)
	assert.NotContains(t, string(out), before)
}
