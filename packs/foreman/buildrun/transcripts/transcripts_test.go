package transcripts_test

import (
	"testing"
	"time"

	"github.com/andycondon/loremason/packs/foreman/buildrun/transcripts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func at(clock string) time.Time {
	t, err := time.Parse(time.RFC3339, "2026-11-22T"+clock+"Z")
	if err != nil {
		panic(err)
	}
	return t
}

func TestRead(t *testing.T) {
	got, err := transcripts.Read("testdata/pass")
	require.NoError(t, err)
	assert.Equal(t, []transcripts.Agent{
		// m1 is split over two lines and counts once, by its last. The lines
		// before it were copied in from before the agent started.
		{ID: "a1", Label: "plan: task_aaaaaa", Available: true, Turns: 2, Tokens: transcripts.Tokens{Input: 12, CacheCreation: 100, CacheRead: 1000, Output: 8}, Started: at("10:00:05.25"), Ended: at("10:01:00")},
		{ID: "a2", Label: "build: task_aaaaaa/b1", Available: true, Turns: 1, Tokens: transcripts.Tokens{Input: 1, Output: 1}, Started: at("10:03:00"), Ended: at("10:04:00")},
		{ID: "a3", Label: "mason", Available: true, Turns: 1, Tokens: transcripts.Tokens{Input: 4, Output: 4}, Started: at("10:05:00"), Ended: at("10:05:00")},
		{ID: "a4", Label: "review plan: task_aaaaaa"},
	}, got)
	assert.Equal(t, 1120, got[0].Tokens.Total())
}

func TestReadFailsWithoutAJournal(t *testing.T) {
	_, err := transcripts.Read(t.TempDir())
	assert.Error(t, err)
}
