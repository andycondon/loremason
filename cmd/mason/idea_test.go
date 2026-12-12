package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ideaIni = "---\nid: ini_aaaaaa\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n"

// newIdea makes an idea in the search initiative and returns its ID.
func newIdea(t *testing.T, title string) string {
	t.Helper()
	code, out, errOut := mason("new", "idea", "--title", title, "--part-of", "search")
	if code != 0 {
		t.Fatalf("new idea: exit %d, stderr %q", code, errOut)
	}
	path := strings.TrimSpace(out)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("new idea printed %q: %v", out, err)
	}
	return strings.TrimSuffix(filepath.Base(path), ".md")
}

// showLine returns mason show's first line for id: its ID, type, status and title.
func showLine(t *testing.T, id string) (first, all string) {
	t.Helper()
	code, out, errOut := mason("show", id)
	if code != 0 {
		t.Fatalf("show %s: exit %d, stderr %q", id, code, errOut)
	}
	first, _, _ = strings.Cut(out, "\n")
	return first, out
}

func TestNewIdeaIsOpenAndPartOfItsInitiative(t *testing.T) {
	newWorkspace(t, map[string]string{"initiative/ini_aaaaaa.md": ideaIni})
	id := newIdea(t, "Search by sound")
	first, all := showLine(t, id)
	if strings.Fields(first)[2] != "open" {
		t.Errorf("show: %q", first)
	}
	if !strings.Contains(all, "part_of  ini_aaaaaa  initiative  active  Search") {
		t.Errorf("show doesn't name the initiative:\n%s", all)
	}
	mason("sync")
	if code, out, _ := mason("validate"); code != 0 {
		t.Errorf("validate: exit %d\n%s", code, out)
	}
}

func TestIdeaStatusIsOpenOrDropped(t *testing.T) {
	newWorkspace(t, map[string]string{"initiative/ini_aaaaaa.md": ideaIni})
	id := newIdea(t, "Search by sound")
	for _, status := range []string{"accepted", "taken_in"} {
		code, out, errOut := mason("status", status, id)
		if code == 0 || !strings.Contains(out+errOut, "it must be one of open, dropped") {
			t.Errorf("status %s: exit %d, stdout %q, stderr %q", status, code, out, errOut)
		}
		if first, _ := showLine(t, id); strings.Fields(first)[2] != "open" {
			t.Errorf("after status %s: %q", status, first)
		}
	}
	if code, out, errOut := mason("status", "dropped", id); code != 0 {
		t.Fatalf("status dropped: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if first, _ := showLine(t, id); strings.Fields(first)[2] != "dropped" {
		t.Errorf("after status dropped: %q", first)
	}
}

func TestPRDDrawsOnIdeas(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_aaaaaa.md": ideaIni,
		"prd/prd_aaaaaa.md":        "---\nid: prd_aaaaaa\ntitle: A PRD\nstatus: accepted\npart_of: [ini_aaaaaa]\ncreated: 2026-11-22\n---\n\nThe goal.\n",
	})
	one, two := newIdea(t, "Search by sound"), newIdea(t, "Search by colour")
	prd := w.Read("prd/prd_aaaaaa.md")
	w.Write("prd/prd_aaaaaa.md", strings.Replace(prd, "part_of: [ini_aaaaaa]\n", "part_of: [ini_aaaaaa]\ndraws_on: ["+one+", "+two+"]\n", 1))
	if code, _, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: exit %d, stderr %q", code, errOut)
	}
	if code, out, _ := mason("validate"); code != 0 {
		t.Errorf("validate: exit %d\n%s", code, out)
	}
	_, all := showLine(t, "prd_aaaaaa")
	for _, id := range []string{one, two} {
		if !strings.Contains(all, "draws_on  "+id+"  idea  open") {
			t.Errorf("the PRD's show doesn't list %s:\n%s", id, all)
		}
		// Taken in by a PRD in force, the idea's status stays open.
		first, idea := showLine(t, id)
		if !strings.Contains(idea, "links in:\n  draws_on  prd_aaaaaa  prd  accepted  A PRD") {
			t.Errorf("%s's show doesn't list the PRD:\n%s", id, idea)
		}
		if strings.Fields(first)[2] != "open" {
			t.Errorf("%s: %q", id, first)
		}
	}
}

// An idea is part of one initiative, so new takes --part-of once, as it does
// --generated-by, rather than writing a record validate refuses.
func TestNewIdeaTakesPartOfOnce(t *testing.T) {
	w := newWorkspace(t, map[string]string{
		"initiative/ini_aaaaaa.md": ideaIni,
		"initiative/ini_bbbbbb.md": "---\nid: ini_bbbbbb\ntitle: Other\nslug: other\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	})
	code, out, _ := mason("new", "idea", "--help")
	if code != 0 || !strings.Contains(out, "one of initiative; once") {
		t.Errorf("help: exit %d, --part-of isn't once:\n%s", code, out)
	}
	code, _, errOut := mason("new", "idea", "--title", "Two", "--part-of", "search", "--part-of", "other")
	if code != 2 || !strings.Contains(errOut, "--part-of takes one record, not 2") {
		t.Errorf("two --part-of: exit %d, stderr %q", code, errOut)
	}
	if fs, _ := filepath.Glob(filepath.Join(w.Root, "graph", "idea", "*.md")); len(fs) != 0 {
		t.Errorf("an idea was written: %v", fs)
	}
}

// draws_on doesn't propagate: a PRD in force keeps a bare link to the ideas
// it drew on, so an idea changing later neither seals it nor puts the PRD up
// for a re-check.
func TestEditingAnIdeaAPRDDrewOnIsNoChangeToThePRD(t *testing.T) {
	w := newWorkspace(t, map[string]string{"initiative/ini_aaaaaa.md": ideaIni})
	id := newIdea(t, "Search by sound")
	idea := "idea/" + id + ".md"
	w.Write(idea, w.Read(idea)+"\nFirst thoughts.\n")
	w.Write("prd/prd_aaaaaa.md", "---\nid: prd_aaaaaa\ntitle: A PRD\nstatus: accepted\npart_of: [ini_aaaaaa]\ndraws_on: ["+id+"]\ncreated: 2026-11-22\n---\n\nThe goal.\n")
	if code, _, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync: exit %d, stderr %q", code, errOut)
	}
	if prd := w.Read("prd/prd_aaaaaa.md"); !strings.Contains(prd, "draws_on: ["+id+"]\n") {
		t.Errorf("sync pinned draws_on:\n%s", prd)
	}
	w.Write(idea, w.Read(idea)+"\nSecond thoughts.\n")
	if code, _, errOut := mason("sync"); code != 0 {
		t.Fatalf("sync after the edit: exit %d, stderr %q", code, errOut)
	}
	if code, out, _ := mason("validate"); code != 0 {
		t.Errorf("validate after the edit: exit %d\n%s", code, out)
	}
	if code, out, _ := mason("stale"); code != 0 || strings.Contains(out, "prd_aaaaaa") {
		t.Errorf("stale: exit %d\n%s", code, out)
	}
}
