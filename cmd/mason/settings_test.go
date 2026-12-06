package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
)

func TestIssueSettings(t *testing.T) {
	tests := []struct {
		name, cfg, env string
		expiry         time.Duration
		off            bool
		why            string
	}{
		{"no config, no env", "", "", 5 * time.Minute, false, ""},
		{"config fetch off", "issues:\n  fetch: off\n", "", 5 * time.Minute, true, "fetch: off in .loremason/config.yaml"},
		{"env off wins over config on", "issues:\n  fetch: on\n", "off", 5 * time.Minute, true, "LOREMASON_ISSUES_FETCH=off"},
		{"env on wins over config off", "issues:\n  fetch: off\n", "on", 5 * time.Minute, false, ""},
		{"env on keeps config expiry", "issues:\n  expiry: 30m\n", "on", 30 * time.Minute, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := issueSettings(workspaceWith(t, tt.cfg, tt.env))
			if err != nil {
				t.Fatal(err)
			}
			if s.Expiry != tt.expiry || s.Off != tt.off || s.OffWhy != tt.why {
				t.Errorf("got %+v", s)
			}
		})
	}
	t.Run("bad env", func(t *testing.T) {
		_, err := issueSettings(workspaceWith(t, "", "maybe"))
		if err == nil || !strings.Contains(err.Error(), fetchEnv) {
			t.Errorf("err = %v", err)
		}
	})
}

// workspaceWith returns a workspace whose config.yaml has issuesYAML and whose environment sets fetchEnv to env.
func workspaceWith(t *testing.T, issuesYAML, env string) *workspace.Workspace {
	t.Helper()
	w := newWorkspace(t, nil)
	t.Setenv(fetchEnv, env)
	cfg := "version: " + testws.Version + "\n" + issuesYAML
	if err := os.WriteFile(filepath.Join(w.Root, ".loremason", "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.Find(w.Root, w.Root)
	if err != nil {
		t.Fatal(err)
	}
	return ws
}
