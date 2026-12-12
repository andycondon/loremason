package main

import (
	"os"
	"strings"
	"testing"
)

// These tests prove the wiring of a requirement taking its PRD's status:
// what status, new, revise and show print and write. The rules are tested
// in graph, pinning and check.

func heldFiles(prdStatus string) map[string]string {
	return map[string]string{
		"initiative/ini_a1a1a1.md":  iniRec("ini_a1a1a1", "search"),
		"prd/prd_a1a1a1.md":         rec("prd_a1a1a1", "Search", "status: "+prdStatus, "part_of: ini_a1a1a1"),
		"requirement/req_a1a1a1.md": rec("req_a1a1a1", "Results in a second", "statement: Results in a second", "part_of: [prd_a1a1a1]"),
		"task/task_a1a1a1.md":       statusTask("task_a1a1a1", "accepted", "part_of: ini_a1a1a1", "implements: [req_a1a1a1]"),
	}
}

func TestStatusPrintsTakesItsStatus(t *testing.T) {
	w := newWorkspace(t, heldFiles("proposed"))
	before := w.Read("requirement/req_a1a1a1.md")
	code, out, _ := mason("status", "accepted", "req_a1a1a1")
	if want := "req_a1a1a1: not changed: its prd prd_a1a1a1 is proposed; set the prd's status instead\n"; code != 1 || out != want {
		t.Errorf("exit %d, stdout %q, want %q", code, out, want)
	}
	if w.Read("requirement/req_a1a1a1.md") != before {
		t.Error("the requirement changed")
	}
}

// Rejecting a requirement prints the status it read as, its PRD's, not the
// empty one it stores.
func TestStatusPrintsTheHeldStatusItLeaves(t *testing.T) {
	newWorkspace(t, heldFiles("accepted"))
	code, out, errOut := mason("status", "rejected", "req_a1a1a1")
	if code != 0 || !strings.HasPrefix(out, "req_a1a1a1: accepted -> rejected\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// A requirement under a PRD whose file doesn't parse is written, but mason
// new exits 1 naming the PRD and how to put its status back by hand.
func TestNewRequirementUnderAnUnreadablePRD(t *testing.T) {
	w := newWorkspace(t, heldFiles("accepted"))
	if code, _, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: %s", errOut)
	}
	w.Write("prd/prd_a1a1a1.md", "---\nid: prd_a1a1a1\ntitle: [unclosed\nstatus: accepted\n---\n")
	code, out, errOut := mason("new", "requirement", "--title", "Ranks by date", "--part-of", "prd_a1a1a1")
	if code != 1 || !strings.Contains(errOut, "graph/prd/prd_a1a1a1.md can't be read") || !strings.Contains(errOut, "run `mason status proposed prd_a1a1a1`") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestShowNamesTheStatusSource(t *testing.T) {
	newWorkspace(t, heldFiles("accepted"))
	code, out, _ := mason("show", "req_a1a1a1")
	if code != 0 || !strings.Contains(out, "req_a1a1a1  requirement  accepted") || !strings.Contains(out, "\nstatus  accepted (from prd_a1a1a1)\n") {
		t.Errorf("exit %d\n%s", code, out)
	}
	code, out, _ = mason("show", "prd_a1a1a1")
	if code != 0 || strings.Contains(out, "(from ") {
		t.Errorf("a prd holds its own status: exit %d\n%s", code, out)
	}
}

func TestNewRequirementReopensItsPRD(t *testing.T) {
	newWorkspace(t, heldFiles("accepted"))
	if code, _, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: %s", errOut)
	}
	useSession(t, "k1", statusActor)
	code, out, errOut := mason("new", "requirement", "--title", "Ranks by date", "--part-of", "prd_a1a1a1")
	if code != 0 || !strings.Contains(errOut, "note: graph/prd/prd_a1a1a1.md: status accepted -> proposed, since req_") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if _, err := os.Stat(strings.TrimSpace(out)); err != nil {
		t.Errorf("stdout isn't the new record's path: %q", out)
	}
	code, out, _ = mason("show", "prd_a1a1a1")
	if code != 0 || !strings.Contains(out, "prd_a1a1a1  prd  proposed") || !strings.Contains(out, "set by  mason new of req_") || !strings.Contains(out, "session k1, actor "+statusActor) {
		t.Errorf("show prd: exit %d\n%s", code, out)
	}
	code, out, _ = mason("show", "task_a1a1a1")
	if code != 0 || !strings.Contains(out, "task  accepted") {
		t.Errorf("show task: exit %d\n%s", code, out)
	}
}

func TestReviseRequirementReopensItsPRD(t *testing.T) {
	newWorkspace(t, heldFiles("accepted"))
	if code, _, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: %s", errOut)
	}
	code, out, errOut := mason("revise", "req_a1a1a1", "--non-breaking")
	if code != 0 || !strings.Contains(out, "graph/prd/prd_a1a1a1.md: status accepted -> proposed, since req_a1a1a1 changed") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	code, out, _ = mason("show", "prd_a1a1a1")
	if code != 0 || !strings.Contains(out, "set by  mason revise of req_a1a1a1; no session or actor recorded") {
		t.Errorf("show prd: exit %d\n%s", code, out)
	}
}
