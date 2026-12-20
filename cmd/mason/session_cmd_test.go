package main

import (
	"strings"
	"testing"
)

// twoInitiatives is a workspace with initiatives "search" and "billing" and a
// named session that has no initiative anywhere.
func twoInitiatives(t *testing.T) string {
	t.Helper()
	w := newWorkspace(t, map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
		"initiative/" + otherIni + ".md":   "---\nid: " + otherIni + "\ntitle: Billing\nslug: billing\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	t.Setenv("LOREMASON_SESSION", sessionKey)
	return w.Root
}

func TestSessionNamesTheInitiativeOnce(t *testing.T) {
	twoInitiatives(t)
	if code, out, errOut := mason("session"); code != 0 || out != "" || errOut != "" {
		t.Fatalf("before: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, out, errOut := mason("session", "search"); code != 0 || out != "search\n" || errOut != "" {
		t.Fatalf("bind: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, out, _ := mason("session"); code != 0 || out != "search\n" {
		t.Errorf("show: exit %d, stdout %q", code, out)
	}
	// The same initiative again changes nothing; another is refused.
	if code, out, errOut := mason("session", "search"); code != 0 || out != "search\n" {
		t.Errorf("again: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, out, errOut := mason("session", "billing"); code != 2 || out != "" || !strings.Contains(errOut, "search") {
		t.Errorf("other: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, _, errOut := mason("session"); code != 0 || errOut != "" {
		t.Errorf("after: exit %d, stderr %q", code, errOut)
	}
}
