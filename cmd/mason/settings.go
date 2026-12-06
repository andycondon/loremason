package main

import (
	"fmt"
	"os"

	"github.com/andycondon/loremason/internal/issues"
	"github.com/andycondon/loremason/internal/workspace"
)

// fetchEnv is the environment variable that turns issue fetching on or off for one run.
const fetchEnv = "LOREMASON_ISSUES_FETCH"

// issueSettings returns the issue settings for this run: the workspace's issues config, with fetchEnv winning when set.
// A fetchEnv other than on or off is an error.
func issueSettings(w *workspace.Workspace) (issues.Settings, error) {
	s := issues.SettingsFrom(w.Config.Issues)
	env := os.Getenv(fetchEnv)
	if env == "" {
		return s, nil
	}
	off, err := workspace.ParseFetch(env)
	if err != nil {
		return issues.Settings{}, fmt.Errorf("%s: %w", fetchEnv, err)
	}
	s.Off, s.OffWhy = off, ""
	if off {
		s.OffWhy = fetchEnv + "=off"
	}
	return s, nil
}
