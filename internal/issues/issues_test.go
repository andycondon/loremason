package issues

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
)

func TestSettingsFrom(t *testing.T) {
	tests := []struct {
		name, cfg string
		expiry    time.Duration
		off       bool
		why       string
	}{
		{"no config", "", 5 * time.Minute, false, ""},
		{"config expiry", "issues:\n  expiry: 30m\n", 30 * time.Minute, false, ""},
		{"config fetch off", "issues:\n  fetch: off\n", 5 * time.Minute, true, "fetch: off in .loremason/config.yaml"},
		{"config fetch on", "issues:\n  fetch: on\n", 5 * time.Minute, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := testws.New(t, nil)
			cfg := "version: " + testws.Version + "\n" + tt.cfg
			if err := os.WriteFile(filepath.Join(w.Root, ".loremason", "config.yaml"), []byte(cfg), 0o644); err != nil {
				t.Fatal(err)
			}
			ws, err := workspace.Find(w.Root, w.Root)
			if err != nil {
				t.Fatal(err)
			}
			s := SettingsFrom(ws.Config.Issues)
			if s.Expiry != tt.expiry || s.Off != tt.off || s.OffWhy != tt.why {
				t.Errorf("got %+v", s)
			}
			if s.Timeout != 5*time.Second {
				t.Errorf("timeout not set: %+v", s)
			}
		})
	}
}

func TestNoticeString(t *testing.T) {
	tests := []struct {
		n    Notice
		want string
	}{
		{Notice{}, ""},
		{Notice{Kind: Stale, Age: 12 * time.Minute, Why: "gh isn't logged in"}, "shown from the copy fetched 12m ago; gh isn't logged in"},
		{Notice{Kind: NeverFetched, Why: "gh isn't logged in"}, "its content couldn't be fetched (gh isn't logged in); shown with the title it was promoted with"},
		{Notice{Kind: NotFound, Age: 3 * time.Hour}, "the issue couldn't be found or read (checked 3h ago)"},
		{Notice{Kind: Off, Age: 2 * 24 * time.Hour, Why: "X"}, "not fetched: fetching is off (X); shown from the copy fetched 2d ago"},
		{Notice{Kind: Off, Why: "X"}, "not fetched: fetching is off (X); shown with the title it was promoted with"},
		{Notice{Kind: NotAnAddress}, "its issue link isn't an issue address, so it wasn't fetched"},
		{Notice{Kind: Held, Age: 3 * time.Hour}, "shown from the copy fetched 3h ago"},
	}
	for _, tt := range tests {
		if got := tt.n.String(); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}
