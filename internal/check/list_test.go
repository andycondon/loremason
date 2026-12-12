package check

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

// A record still the bare template `mason new` wrote has its list left
// unchecked, as its sections are; once written, it is checked.
func TestListSkipsAnUnwrittenRecord(t *testing.T) {
	w := testws.New(t, map[string]string{
		"prd/prd_a1a1a1.md":         "---\nid: prd_a1a1a1\ntitle: A PRD\nstatus: proposed\npart_of: []\ncreated: 2026-11-22\n---\n\n## Goal\n\n_Say what it is for._\n",
		"requirement/req_a1a1a1.md": "---\nid: req_a1a1a1\ntitle: A\nstatement: A\npart_of: [prd_a1a1a1]\ncreated: 2026-11-22\n---\n",
	})
	reported := func(body string) bool {
		g := w.Load()
		n := g.Node("prd_a1a1a1")
		ty := *n.File.Type
		ty.Body = body
		n.File.Type, n.File.Folder = &ty, &ty
		if n.Unwritten() != (body != "") {
			t.Fatalf("Unwritten = %v with the template body %q", n.Unwritten(), body)
		}
		for _, d := range Graph(g, nil, w.Reg()).Diagnostics {
			if strings.Contains(d.String(), "list of requirements") {
				return true
			}
		}
		return false
	}
	if reported("## Goal\n\n_Say what it is for._\n") {
		t.Error("the list of an unwritten PRD was checked")
	}
	if !reported("") {
		t.Error("the list of a written PRD wasn't checked")
	}
}
