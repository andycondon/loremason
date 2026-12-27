package vcs

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLastCommittedSaysWhenGitIsMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := LastCommitted(filepath.Join(t.TempDir(), "board.yaml"))

	assert.EqualError(t, err, "git isn't installed, or isn't on the PATH")
}
