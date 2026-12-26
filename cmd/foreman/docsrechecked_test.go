package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocsRechecked(t *testing.T) {
	saveRepo(t, map[string]string{"docs/guide.md": "# Guide\n"})
	t.Chdir("docs")
	before := time.Now().Format(time.DateOnly)
	code, stdout, stderr := foreman("docs", "rechecked", "docs/guide.md", "--listed", "4", "--changed", "0", "--tokens", "900")
	after := time.Now().Format(time.DateOnly)
	require.Zero(t, code, stderr)
	assert.Equal(t, ".loremason-rechecks.jsonl: docs/guide.md: 4 listed, 0 changed, 900 tokens\n", stdout)
	got := readText(t, "../.loremason-rechecks.jsonl")
	line := func(date string) string {
		return `{"date":"` + date + `","page":"docs/guide.md","listed":4,"changed":0,"tokens":900}` + "\n"
	}
	assert.Contains(t, []string{line(before), line(after)}, got)
}

func TestDocsRecheckedUsage(t *testing.T) {
	saveRepo(t, map[string]string{"page.md": "# Page\n"})
	all := []string{"--listed", "1", "--changed", "0", "--tokens", "1"}
	for _, row := range []struct {
		args []string
		want string
	}{
		{append([]string{"rechecked"}, all...), "docs rechecked needs the page"},
		{[]string{"rechecked", "page.md", "--changed", "0", "--tokens", "1"}, "docs rechecked needs --listed"},
		{[]string{"rechecked", "page.md", "--listed", "1", "--tokens", "1"}, "docs rechecked needs --changed"},
		{[]string{"rechecked", "page.md", "--listed", "1", "--changed", "0"}, "docs rechecked needs --tokens"},
		{append([]string{"rechecked", "page.md", "--keep"}, all...), "docs rechecked takes no --keep"},
		{[]string{"check", "--listed", "1"}, "docs check takes no --listed"},
		{[]string{"save", "page.md", "--changed", "0"}, "docs save takes no --changed"},
		{[]string{"due", "--tokens", "1"}, "docs due takes no --tokens"},
	} {
		code, _, stderr := foreman(append([]string{"docs"}, row.args...)...)
		assert.Equal(t, 2, code, row.args)
		assert.Contains(t, stderr, row.want, row.args)
	}
	assert.NoFileExists(t, ".loremason-rechecks.jsonl")
}
