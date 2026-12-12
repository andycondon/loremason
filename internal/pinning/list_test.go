package pinning

import (
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

// listStartLine is the marker line that opens a PRD's list.
var listStartLine, _, _ = strings.Cut(testws.ListBlock("prd"), "\n")

// listOf returns the list block sync writes for the given lines.
func listOf(lines ...string) string { return testws.ListBlock("prd", lines...) }

func actionsAt(p *Plan, path string) []string {
	var out []string
	for _, a := range p.Actions {
		if a.Path == path {
			out = append(out, a.What)
		}
	}
	return out
}

// ---- writeList ----

// The first sync appends the list to a PRD with none; the text before it is
// kept.
func TestSyncAppendsTheList(t *testing.T) {
	w := testws.New(t, map[string]string{
		"prd/prd_a1a1a1.md":         heldPRD("prd_a1a1a1", "proposed"),
		"requirement/req_a1a1a1.md": heldReq("req_a1a1a1", "part_of: [prd_a1a1a1]\n"),
	})
	p := sync(t, w)
	if got := actionsAt(p, "graph/prd/prd_a1a1a1.md"); !slices.Contains(got, "write the list of requirements") {
		t.Errorf("actions = %v", got)
	}
	got := w.Read("prd/prd_a1a1a1.md")
	if !strings.HasSuffix(got, "---\n\nThe goal.\n\n## Requirements\n\n"+listOf("- req_a1a1a1: Requirement req_a1a1a1")) {
		t.Errorf("PRD:\n%s", got)
	}
	if p := sync(t, w); !p.Empty() {
		t.Errorf("a second sync: %v", p.Actions)
	}
	if got := problems(t, w); got != "" {
		t.Errorf("validate:\n%s", got)
	}
}

// Rewording a requirement after mason revise shows the new sentence in the
// PRD at the next sync.
func TestSyncRewritesTheListAfterRewording(t *testing.T) {
	w := prdWorkspace(t, "accepted")
	revise(t, w, "req_a1a1a1", true)
	w.Edit("requirement/req_a1a1a1.md", "statement: Requirement req_a1a1a1", "statement: A new sentence")
	if got := problems(t, w); !strings.Contains(got, "list of requirements is out of date") {
		t.Errorf("validate before sync:\n%s", got)
	}
	p := sync(t, w)
	if got := actionsAt(p, "graph/prd/prd_a1a1a1.md"); !slices.Contains(got, "rewrite the list of requirements") {
		t.Errorf("actions = %v", got)
	}
	if got := w.Read("prd/prd_a1a1a1.md"); !strings.Contains(got, listOf("- req_a1a1a1: A new sentence", "- req_b2b2b2: Requirement req_b2b2b2")) {
		t.Errorf("PRD:\n%s", got)
	}
}

// Rewording one requirement of an accepted PRD leaves every pin on the PRD
// clean, and validate has nothing to say about the PRD.
func TestListRewriteLeavesPinsOnTheOwnerClean(t *testing.T) {
	w := prdWorkspace(t, "accepted")
	revise(t, w, "req_a1a1a1", true)
	w.Edit("requirement/req_a1a1a1.md", "statement: Requirement req_a1a1a1", "statement: A new sentence")
	sync(t, w)
	g := w.Load()
	prd := g.Node("prd_a1a1a1")
	if len(prd.Revisions) != 1 {
		t.Errorf("the PRD has %d revisions", len(prd.Revisions))
	}
	for _, e := range prd.Incoming {
		if e.Concerns() != 0 {
			t.Errorf("%s -> %s has concerns %v", e.From.ID, e.Target.ID, e.Concerns())
		}
	}
	for _, d := range checked(t, w).Diagnostics {
		if d.Path == "graph/prd/prd_a1a1a1.md" {
			t.Errorf("validate: %s", d)
		}
	}
}

const handKeptPRD = "---\nid: prd_a1a1a1\ntitle: PRD\nstatus: proposed\ncreated: 2026-11-22\n---\n\n## Goal\n\nShip it.\n\n## Requirements\n\n### Area one\n\n- Hand kept.\n\n## Success\n\nIt works.\n"

// A hand-kept, grouped Requirements section of a PRD nothing seals is
// replaced by the flat list, and the revision's fingerprint follows.
func TestSyncReplacesAHandKeptSection(t *testing.T) {
	w := testws.New(t, map[string]string{
		"prd/prd_a1a1a1.md":         handKeptPRD,
		"requirement/req_a1a1a1.md": heldReq("req_a1a1a1", "part_of: [prd_a1a1a1]\n"),
	})
	p := sync(t, w)
	if got := actionsAt(p, "graph/prd/prd_a1a1a1.md"); !slices.Contains(got, "replace the hand-kept Requirements section with the list of requirements") {
		t.Errorf("actions = %v", got)
	}
	got := w.Read("prd/prd_a1a1a1.md")
	if strings.Contains(got, "Area one") || !strings.Contains(got, "## Requirements\n\n"+listOf("- req_a1a1a1: Requirement req_a1a1a1")+"\n## Success\n\nIt works.\n") {
		t.Errorf("PRD:\n%s", got)
	}
	if got := problems(t, w); got != "" {
		t.Errorf("validate:\n%s", got)
	}
}

// On a PRD whose revision a pin seals, the hand-kept section is left as it
// is, with a warning to revise first; after the revise, sync replaces it.
func TestSyncLeavesASealedHandKeptSection(t *testing.T) {
	w := testws.New(t, map[string]string{
		"prd/prd_a1a1a1.md":         strings.Replace(handKeptPRD, "created:", "revisions:\n  - rev: 1\n    date: 2026-11-22\n    fp: \"FP\"\ncreated:", 1),
		"requirement/req_a1a1a1.md": heldReq("req_a1a1a1", "part_of: [{to: prd_a1a1a1, rev: 1, fp: \"FP\"}]\n"),
	})
	fp := w.Node("prd_a1a1a1").Fingerprint().String()
	w.Edit("prd/prd_a1a1a1.md", `"FP"`, `"`+fp+`"`)
	w.Edit("requirement/req_a1a1a1.md", `"FP"`, `"`+fp+`"`)
	sealed := w.Read("prd/prd_a1a1a1.md")
	p := sync(t, w)
	if w.Read("prd/prd_a1a1a1.md") != sealed {
		t.Errorf("the sealed PRD changed:\n%s", w.Read("prd/prd_a1a1a1.md"))
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0].What, "run `mason revise --non-breaking prd_a1a1a1`, then mason sync") {
		t.Errorf("warnings = %v", p.Warnings)
	}
	if got := problems(t, w); !strings.Contains(got, "graph/prd/prd_a1a1a1.md:11: error: has a hand-kept Requirements section in place of its list of requirements; run `mason revise --non-breaking prd_a1a1a1`, then `mason sync`") {
		t.Errorf("validate:\n%s", got)
	}
	revise(t, w, "prd_a1a1a1", false)
	sync(t, w)
	if got := w.Read("prd/prd_a1a1a1.md"); strings.Contains(got, "Area one") || !strings.Contains(got, listOf("- req_a1a1a1: Requirement req_a1a1a1")) {
		t.Errorf("after revise:\n%s", got)
	}
	if got := problems(t, w); got != "" {
		t.Errorf("validate:\n%s", got)
	}
}

// A PRD saved with CRLF line endings keeps them when its list is rewritten:
// no stray carriage return, no change to the sealed meaning, no stale pin.
func TestListRewriteKeepsCRLF(t *testing.T) {
	w := prdWorkspace(t, "accepted")
	w.Write("prd/prd_a1a1a1.md", strings.ReplaceAll(w.Read("prd/prd_a1a1a1.md"), "\n", "\r\n"))
	if got := problems(t, w); got != "" {
		t.Fatalf("validate after the CRLF change:\n%s", got)
	}
	revise(t, w, "req_a1a1a1", true)
	w.Edit("requirement/req_a1a1a1.md", "statement: Requirement req_a1a1a1", "statement: A new sentence")
	sync(t, w)
	got := w.Read("prd/prd_a1a1a1.md")
	if strings.Contains(got, "\r\r") || strings.Count(got, "\n") != strings.Count(got, "\r\n") || !strings.Contains(got, "- req_a1a1a1: A new sentence\r\n") {
		t.Errorf("PRD: %q", got)
	}
	for _, d := range checked(t, w).Diagnostics {
		if d.Path == "graph/prd/prd_a1a1a1.md" {
			t.Errorf("validate: %s", d)
		}
	}
	for _, e := range w.Load().Node("prd_a1a1a1").Incoming {
		if e.Concerns() != 0 {
			t.Errorf("%s -> %s has concerns %v", e.From.ID, e.Target.ID, e.Concerns())
		}
	}
}

// A PRD whose body ends inside fenced code gets no list: sync warns and
// leaves it, so the PRD is never pinned with a list inside the fence that a
// later sync would add again.
func TestSyncLeavesABodyEndingInAFence(t *testing.T) {
	prd := strings.Replace(heldPRD("prd_a1a1a1", "proposed"), "The goal.\n", "## Goal\n\nExample:\n\n```\nmason sync\n", 1)
	w := testws.New(t, map[string]string{
		"prd/prd_a1a1a1.md":         prd,
		"requirement/req_a1a1a1.md": heldReq("req_a1a1a1", "part_of: [prd_a1a1a1]\n"),
	})
	for range 3 {
		p := sync(t, w)
		if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0].What, "ends inside fenced code") {
			t.Errorf("warnings = %v", p.Warnings)
		}
	}
	if got := w.Read("prd/prd_a1a1a1.md"); strings.Contains(got, "## Requirements") {
		t.Errorf("PRD:\n%s", got)
	}
	got := problems(t, w)
	if !strings.Contains(got, "graph/prd/prd_a1a1a1.md:11: error: has no list of requirements, and its body ends inside fenced code") || strings.Contains(got, "sealed") {
		t.Errorf("validate:\n%s", got)
	}
}

// Deleting the end marker of an accepted PRD's list is reported as that,
// at the start marker, and the message doesn't send the person to mason
// revise, which would refuse.
func TestValidateNamesALostEndMarker(t *testing.T) {
	w := prdWorkspace(t, "accepted")
	block := strings.Split(listOf(), "\n")
	w.Edit("prd/prd_a1a1a1.md", block[len(block)-2]+"\n", "")
	got := problems(t, w)
	if !strings.Contains(got, "graph/prd/prd_a1a1a1.md:16: error: the list of requirements has lost its end marker") || strings.Contains(got, "mason revise") {
		t.Errorf("validate:\n%s", got)
	}
	w = prdWorkspace(t, "accepted")
	w.Edit("prd/prd_a1a1a1.md", listStartLine+"\n", "")
	if got := problems(t, w); !strings.Contains(got, "graph/prd/prd_a1a1a1.md:18: error: the list of requirements has lost its start marker") {
		t.Errorf("validate:\n%s", got)
	}
}

// While a requirement's file can't be read, its PRD's list is left alone
// and not reported out of date; once it reads again, nothing has changed.
func TestListWaitsForAnUnreadableMember(t *testing.T) {
	w := prdWorkspace(t, "proposed")
	before := w.Read("prd/prd_a1a1a1.md")
	good := w.Read("requirement/req_b2b2b2.md")
	w.Edit("requirement/req_b2b2b2.md", "created:", "statement2: [unclosed\ncreated:")
	if got := problems(t, w); strings.Contains(got, "list of requirements") {
		t.Errorf("validate:\n%s", got)
	}
	res := checked(t, w)
	p := Sync(res.Graph, res.Broken(), today)
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	if got := w.Read("prd/prd_a1a1a1.md"); got != before {
		t.Errorf("the PRD changed:\n%s", got)
	}
	w.Write("requirement/req_b2b2b2.md", good)
	if p := sync(t, w); len(actionsAt(p, "graph/prd/prd_a1a1a1.md")) > 0 {
		t.Errorf("actions = %v", p.Actions)
	}
}

// Sync writes no list into a PRD out of force.
func TestSyncWritesNoListOutOfForce(t *testing.T) {
	w := testws.New(t, map[string]string{
		"prd/prd_a1a1a1.md":         heldPRD("prd_a1a1a1", "rejected"),
		"requirement/req_a1a1a1.md": heldReq("req_a1a1a1", "part_of: [prd_a1a1a1]\n"),
	})
	before := w.Read("prd/prd_a1a1a1.md")
	sync(t, w)
	if got := w.Read("prd/prd_a1a1a1.md"); strings.Contains(got, "## Requirements") || !strings.HasSuffix(got, strings.SplitN(before, "---\n", 3)[2]) {
		t.Errorf("PRD:\n%s", got)
	}
}

// On an unsealed PRD with a fingerprint recorded, replacing its hand-kept
// section records the fingerprint of the body as written, so the next
// sync has nothing to do. With no requirement pinning it, nothing seals it.
func TestSyncRefreshesTheFingerprintOfAReplacedSection(t *testing.T) {
	w := testws.New(t, map[string]string{
		"prd/prd_a1a1a1.md": strings.Replace(handKeptPRD, "created:", "revisions:\n  - rev: 1\n    date: 2026-11-22\n    fp: \"FP\"\ncreated:", 1),
	})
	w.Edit("prd/prd_a1a1a1.md", `"FP"`, `"`+w.Node("prd_a1a1a1").Fingerprint().String()+`"`)
	sync(t, w)
	if got := w.Read("prd/prd_a1a1a1.md"); strings.Contains(got, "Area one") || !strings.Contains(got, listOf()) {
		t.Fatalf("PRD:\n%s", got)
	}
	if n := w.Node("prd_a1a1a1"); n.Current().FP != n.Fingerprint() {
		t.Errorf("recorded %s, want %s", n.Current().FP, n.Fingerprint())
	}
	if p := sync(t, w); !p.Empty() {
		t.Errorf("a second sync: %v", p.Actions)
	}
}
