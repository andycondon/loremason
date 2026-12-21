package foreman

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

func TestTimeLimitStopsAtTheLimit(t *testing.T) {
	s := newStub(t, nil)
	s.runner.Block = true
	code, _, stderr := s.run("time-limit", "10ms", "sleep 30")
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "stopped at the time limit of 10ms: sleep 30")
	assert.Equal(t, []toolset.Command{"sleep 30"}, s.runner.Ran)
}

func TestTimeLimitRunsTheCommand(t *testing.T) {
	s := newStub(t, nil)
	code, _, _ := s.run("time-limit", "1m", "make slow")
	assert.Equal(t, 0, code)
	assert.Equal(t, []toolset.Command{"make slow"}, s.runner.Ran)
}

func TestTimeLimitReportsAFailedCommand(t *testing.T) {
	s := newStub(t, nil)
	s.runner.Err = errors.New("exited: exit status 3")
	code, _, stderr := s.run("time-limit", "1m", "false")
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "the command failed: exited: exit status 3")
}

func TestTimeLimitRefusesABadLimit(t *testing.T) {
	for _, limit := range []string{"soon", "0s"} {
		s := newStub(t, nil)
		code, _, stderr := s.run("time-limit", limit, "true")
		assert.Equal(t, 2, code, limit)
		assert.Contains(t, stderr, "isn't a time limit; give one such as 60m", limit)
		assert.Empty(t, s.runner.Ran, limit)
	}
}
