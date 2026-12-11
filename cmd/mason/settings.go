package main

import (
	"fmt"
	"os"
	"time"

	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/issues"
)

// issueSettings returns the issue settings for this run: the workspace's issues config, with fetchEnv winning when set.
// A fetchEnv other than on or off is an error.
func issueSettings(w *workspace.Workspace) (issues.Settings, error) {
	s := issues.SettingsFrom(w.Config.Issues)
	s.Now = time.Now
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
