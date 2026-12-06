package issues

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/tracker"
	"github.com/andycondon/loremason/internal/workspace"
)

func settingsFor(t *testing.T, issuesYAML, env string) (Settings, error) {
	t.Helper()
	w := testws.New(t, nil)
	cfg := "version: " + testws.Version + "\n" + issuesYAML
	if err := os.WriteFile(filepath.Join(w.Root, ".loremason", "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.Find(w.Root, w.Root)
	if err != nil {
		t.Fatal(err)
	}
	return SettingsFor(ws, func(k string) string {
		if k == FetchEnv {
			return env
		}
		return ""
	})
}

func TestSettingsFor(t *testing.T) {
	tests := []struct {
		name, cfg, env string
		expiry         time.Duration
		off            bool
		why            string
	}{
		{"no config", "", "", 5 * time.Minute, false, ""},
		{"config expiry", "issues:\n  expiry: 30m\n", "", 30 * time.Minute, false, ""},
		{"config fetch off", "issues:\n  fetch: off\n", "", 5 * time.Minute, true, "fetch: off in .loremason/config.yaml"},
		{"env off wins over config on", "issues:\n  fetch: on\n", "off", 5 * time.Minute, true, "LOREMASON_ISSUES_FETCH=off"},
		{"env on wins over config off", "issues:\n  fetch: off\n", "on", 5 * time.Minute, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := settingsFor(t, tt.cfg, tt.env)
			if err != nil {
				t.Fatal(err)
			}
			if s.Expiry != tt.expiry || s.Off != tt.off || s.OffWhy != tt.why {
				t.Errorf("got %+v", s)
			}
			if s.Timeout != 5*time.Second || s.Now == nil {
				t.Errorf("timeout or clock not set: %+v", s)
			}
		})
	}
	t.Run("bad env", func(t *testing.T) {
		_, err := settingsFor(t, "", "maybe")
		if err == nil || !strings.Contains(err.Error(), FetchEnv) {
			t.Errorf("err = %v", err)
		}
	})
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
	}
	for _, tt := range tests {
		if got := tt.n.String(); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func TestAgo(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "just now"},
		{59 * time.Second, "just now"},
		{time.Minute, "1m ago"},
		{12 * time.Minute, "12m ago"},
		{time.Hour, "1h ago"},
		{47 * time.Hour, "47h ago"},
		{48 * time.Hour, "2d ago"},
		{75 * time.Hour, "3d ago"},
	}
	for _, tt := range tests {
		if got := Ago(tt.d); got != tt.want {
			t.Errorf("Ago(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestOverlay(t *testing.T) {
	sum := func(id, title string) index.Summary { return index.Summary{ID: id, Title: title} }
	v := &index.View{Promoted: []index.Promoted{
		{Task: sum("task_a1a1a1", "Frozen A"), URL: "https://github.com/o/r/issues/1"},
		{Task: sum("task_b2b2b2", "Frozen B"), URL: "https://github.com/o/r/issues/2"},
		{Task: sum("task_c3c3c3", "Frozen C"), URL: "https://github.com/o/r/issues/3"},
	}}
	run := &Run{Shown: map[string]Shown{
		"task_a1a1a1": {Title: "Closed A", State: tracker.Closed},
		"task_b2b2b2": {Title: "Reopened B", State: tracker.Open, URL: "https://github.com/o/r/issues/2"},
	}}
	got := Overlay(v, run)
	if len(got) != 2 || got[0].Task.ID != "task_b2b2b2" || got[0].Shown.Title != "Reopened B" {
		t.Fatalf("got %+v", got)
	}
	if got[1].Task.ID != "task_c3c3c3" || got[1].Shown.Title != "Frozen C" || got[1].Shown.URL != "https://github.com/o/r/issues/3" {
		t.Errorf("fallback = %+v", got[1])
	}
	if n := len(Overlay(v, nil)); n != 3 {
		t.Errorf("nil run listed %d, want 3", n)
	}
}
