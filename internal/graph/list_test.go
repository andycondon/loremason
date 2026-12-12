package graph

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
)

// prdWith returns the text of a PRD with the header lines given and a body.
func prdWith(id, body string, lines ...string) string {
	header := ""
	for _, l := range lines {
		header += l + "\n"
	}
	return "---\nid: " + id + "\ntitle: PRD " + id + "\n" + header + "created: 2026-11-22\n---\n" + body
}

var listStartLine = listStart("requirement")

// ---- MemberList ----

// The list comes from the records: three requirements made in the order
// c, a, b are listed a, b, c, each with its statement, white space collapsed.
func TestMemberListInIDOrder(t *testing.T) {
	g := load(t,
		file("prd_a1a1a1", "status: accepted"),
		file("req_c3c3c3", "statement: Third one.", "part_of: [prd_a1a1a1]"),
		file("req_a1a1a1", "statement: |\n  First\n    one.", "part_of: [prd_a1a1a1]"),
		file("req_b2b2b2", "statement: Second one.", "part_of: [prd_a1a1a1]"),
	)
	m, ok := g.Node("prd_a1a1a1").MemberList()
	if !ok {
		t.Fatal("a PRD declares a list")
	}
	want := listStartLine + "\n- req_a1a1a1: First one.\n- req_b2b2b2: Second one.\n- req_c3c3c3: Third one.\n<!-- mason: end of list -->\n"
	if got := m.Block(); got != want {
		t.Errorf("Block =\n%s\nwant\n%s", got, want)
	}
	if m.What() != "list of requirements" {
		t.Errorf("What = %q", m.What())
	}
	if _, ok := g.Node("req_a1a1a1").MemberList(); ok {
		t.Error("a requirement declares no list")
	}
}

// A requirement rejected or superseded leaves the list.
func TestMemberListLeavesOutRecordsOutOfForce(t *testing.T) {
	for _, status := range []string{"rejected", "superseded"} {
		t.Run(status, func(t *testing.T) {
			g := load(t,
				file("prd_a1a1a1", "status: accepted"),
				file("req_a1a1a1", "statement: Kept.", "part_of: [prd_a1a1a1]"),
				file("req_b2b2b2", "statement: Gone.", "status: "+status, "part_of: [prd_a1a1a1]"),
			)
			m, _ := g.Node("prd_a1a1a1").MemberList()
			if len(m.Lines) != 1 || m.Lines[0].ID != "req_a1a1a1" {
				t.Errorf("lines = %v", m.Lines)
			}
		})
	}
}

// A requirement filed on the initiative, not the PRD, is left off.
func TestMemberListLeavesOutOtherScopes(t *testing.T) {
	g := load(t,
		file("ini_a1a1a1", "slug: one", "status: active"),
		file("prd_a1a1a1", "status: accepted", "part_of: [ini_a1a1a1]"),
		file("req_a1a1a1", "statement: On the PRD.", "part_of: [prd_a1a1a1]"),
		file("req_b2b2b2", "statement: On the initiative.", "part_of: [ini_a1a1a1]"),
	)
	m, _ := g.Node("prd_a1a1a1").MemberList()
	if len(m.Lines) != 1 || m.Lines[0].ID != "req_a1a1a1" {
		t.Errorf("lines = %v", m.Lines)
	}
}

// A PRD with no requirements says so.
func TestMemberListWithNoMembers(t *testing.T) {
	g := load(t, file("prd_a1a1a1", "status: proposed"))
	m, _ := g.Node("prd_a1a1a1").MemberList()
	want := listStartLine + "\n_No requirements yet._\n<!-- mason: end of list -->\n"
	if got := m.Block(); got != want {
		t.Errorf("Block =\n%s", got)
	}
}

// ---- WrittenList ----

// The markers are found outside fenced code, and a start with no end is no
// list.
func TestWrittenList(t *testing.T) {
	body := "\nGoal.\n\n```\n" + listStartLine + "\n<!-- mason: end of list -->\n```\n\n## Requirements\n\n" + listStartLine + "\n- req_a1a1a1: A.\n<!-- mason: end of list -->\n"
	g := load(t, prdWith("prd_a1a1a1", body, "status: proposed"))
	w := g.Node("prd_a1a1a1").WrittenList()
	// The body starts on line 7, and the list's start marker is ten lines below.
	if !w.Found || w.Start != 17 || w.End != 19 || w.Text != listStartLine+"\n- req_a1a1a1: A.\n<!-- mason: end of list -->\n" {
		t.Errorf("WrittenList = %+v", w)
	}
	g = load(t, prdWith("prd_a1a1a1", "\nGoal.\n\n"+listStartLine+"\n- x\n", "status: proposed"))
	if w := g.Node("prd_a1a1a1").WrittenList(); w.Found {
		t.Errorf("a start with no end: %+v", w)
	}
}

// ---- BodyWithList ----

// A PRD with no markers gets the heading and the list at the end, and the
// text before is kept.
func TestBodyWithListAppends(t *testing.T) {
	g := load(t,
		prdWith("prd_a1a1a1", "\n## Goal\n\nShip it.\n\n", "status: proposed"),
		file("req_a1a1a1", "statement: A.", "part_of: [prd_a1a1a1]"),
	)
	got, _ := g.Node("prd_a1a1a1").BodyWithList()
	want := "\n## Goal\n\nShip it.\n\n## Requirements\n\n" + listStartLine + "\n- req_a1a1a1: A.\n<!-- mason: end of list -->\n"
	if got.How != ListAppended || got.Body != want {
		t.Errorf("BodyWithList = %v\n%s", got.How, got.Body)
	}
}

// Text between the markers that differs is rewritten; a current list isn't.
func TestBodyWithListRewrites(t *testing.T) {
	body := "\nGoal.\n\n## Requirements\n\n" + listStartLine + "\n- req_a1a1a1: Old.\n<!-- mason: end of list -->\n\nAfter.\n"
	g := load(t,
		prdWith("prd_a1a1a1", body, "status: proposed"),
		file("req_a1a1a1", "statement: New.", "part_of: [prd_a1a1a1]"),
	)
	n := g.Node("prd_a1a1a1")
	got, _ := n.BodyWithList()
	want := strings.Replace(body, "Old.", "New.", 1)
	if got.How != ListRewritten || got.Body != want {
		t.Errorf("BodyWithList = %v\n%s", got.How, got.Body)
	}
	g = load(t,
		prdWith("prd_a1a1a1", want, "status: proposed"),
		file("req_a1a1a1", "statement: New.", "part_of: [prd_a1a1a1]"),
	)
	if got, _ := g.Node("prd_a1a1a1").BodyWithList(); got.How != ListCurrent || got.Body != want {
		t.Errorf("a current list: %v", got.How)
	}
}

// A hand-kept, grouped Requirements section is replaced in place by the flat
// list; its sub-headings go with it, and the next section stays.
func TestBodyWithListReplacesTheSection(t *testing.T) {
	body := "\n## Goal\n\nShip it.\n\n## requirements\n\n### Area one\n\n- Hand kept.\n\n### Area two\n\n- Also.\n\n## Success\n\nIt works.\n"
	g := load(t,
		prdWith("prd_a1a1a1", body, "status: proposed"),
		file("req_b2b2b2", "statement: B.", "part_of: [prd_a1a1a1]"),
		file("req_a1a1a1", "statement: A.", "part_of: [prd_a1a1a1]"),
	)
	got, _ := g.Node("prd_a1a1a1").BodyWithList()
	want := "\n## Goal\n\nShip it.\n\n## Requirements\n\n" + listStartLine + "\n- req_a1a1a1: A.\n- req_b2b2b2: B.\n<!-- mason: end of list -->\n\n## Success\n\nIt works.\n"
	if got.How != ListReplacedSection || got.Body != want {
		t.Errorf("BodyWithList = %v\n%s", got.How, got.Body)
	}
}

// The goal, scope and success sections, and the text around the list, are
// kept byte for byte when the list is rewritten.
func TestBodyWithListKeepsOtherSections(t *testing.T) {
	before := "\n## Goal\n\nShip  it.  \n\n## Scope\n\n- In: all.\n"
	after := "\n## Success\n\n```\n## not a heading\n```\n"
	body := before + "\n## Requirements\n\n" + listStartLine + "\n<!-- mason: end of list -->\n" + after
	g := load(t,
		prdWith("prd_a1a1a1", body, "status: proposed"),
		file("req_a1a1a1", "statement: A.", "part_of: [prd_a1a1a1]"),
	)
	got, _ := g.Node("prd_a1a1a1").BodyWithList()
	if !strings.HasPrefix(got.Body, before+"\n## Requirements\n\n") || !strings.HasSuffix(got.Body, "<!-- mason: end of list -->\n"+after) {
		t.Errorf("BodyWithList changed text around the list:\n%s", got.Body)
	}
}

// ---- the fingerprint ----

// The list, and the heading directly above it, are outside the fingerprint;
// the rest of the body is in it.
func TestFingerprintLeavesOutTheList(t *testing.T) {
	g := load(t,
		prdWith("prd_a1a1a1", "\nGoal.\n", "status: proposed"),
		file("req_a1a1a1", "statement: A.", "part_of: [prd_a1a1a1]"),
	)
	n := g.Node("prd_a1a1a1")
	bare := n.Fingerprint()
	listed, _ := n.BodyWithList()
	if got := n.FingerprintOf(listed.Body); got != bare {
		t.Errorf("appending the list moved the fingerprint: %s, want %s", got, bare)
	}
	if got := n.FingerprintOf(strings.Replace(listed.Body, "- req_a1a1a1: A.", "- req_a1a1a1: Other.", 1)); got != bare {
		t.Errorf("rewording the list moved the fingerprint: %s", got)
	}
	if got := n.FingerprintOf(strings.Replace(listed.Body, "Goal.", "Other goal.", 1)); got == bare {
		t.Error("the text outside the list is in the fingerprint")
	}
	if got := n.FingerprintOf(strings.Replace(listed.Body, "## Requirements", "## Elsewhere", 1)); got == bare {
		t.Error("a heading that isn't the list's is in the fingerprint")
	}
}

// ---- the type declares it ----

// TestListComesFromTheType gives the PRD a list of findings by mentions,
// under another heading: those, not requirements, are listed.
func TestListComesFromTheType(t *testing.T) {
	g := load(t,
		prdWith("prd_a1a1a1", "\nGoal.\n", "status: proposed"),
		file("req_a1a1a1", "statement: A.", "part_of: [prd_a1a1a1]"),
		file("fnd_a1a1a1", "mentions: [prd_a1a1a1]"),
	)
	n := g.Node("prd_a1a1a1")
	ty := *n.File.Type
	list := *ty.List
	list.Type, list.Edge, list.Field, list.Heading = "finding", "mentions", "title", "Learned"
	ty.List = &list
	n.File.Type = &ty
	got, _ := n.BodyWithList()
	want := "\nGoal.\n\n## Learned\n\n<!-- mason: list of finding records; edit those, then run mason sync -->\n- fnd_a1a1a1: Record fnd_a1a1a1\n<!-- mason: end of list -->\n"
	if got.Body != want {
		t.Errorf("BodyWithList =\n%s", got.Body)
	}
	ty.List = nil
	if _, ok := n.BodyWithList(); ok {
		t.Error("a type with no list has none")
	}
}

// A body with CRLF line endings gives a body with LF ones, the list
// rewritten and the rest kept, and a fingerprint as before: the writer gives
// it the file's own endings.
func TestBodyWithListRewritesACRLFBody(t *testing.T) {
	body := "\nGoal.\n\n## Requirements\n\n" + listStartLine + "\n- req_a1a1a1: Old.\n<!-- mason: end of list -->\n\nAfter.\n"
	g := load(t,
		prdWith("prd_a1a1a1", strings.ReplaceAll(body, "\n", "\r\n"), "status: proposed"),
		file("req_a1a1a1", "statement: New.", "part_of: [prd_a1a1a1]"),
	)
	n := g.Node("prd_a1a1a1")
	got, _ := n.BodyWithList()
	if want := strings.Replace(body, "Old.", "New.", 1); got.How != ListRewritten || got.Body != want {
		t.Errorf("BodyWithList = %v %q", got.How, got.Body)
	}
	if n.FingerprintOf(got.Body) != n.Fingerprint() {
		t.Error("rewriting the list of a CRLF body moved the fingerprint")
	}
}

// A start marker left without its end, before a whole list, isn't taken to
// run to that list's end: the list is the whole one after it.
func TestWrittenListAfterAnOrphanStart(t *testing.T) {
	body := "\nGoal.\n\n" + listStartLine + "\n- left over\n\n## Requirements\n\n" + listStartLine + "\n- req_a1a1a1: A.\n<!-- mason: end of list -->\n"
	g := load(t, prdWith("prd_a1a1a1", body, "status: proposed"))
	w := g.Node("prd_a1a1a1").WrittenList()
	if !w.Found || w.Text != listStartLine+"\n- req_a1a1a1: A.\n<!-- mason: end of list -->\n" {
		t.Errorf("WrittenList = %+v", w)
	}
}

// A marker without its pair is reported where it is, and the body left.
func TestBodyWithListLostMarker(t *testing.T) {
	for _, c := range []struct {
		body       string
		missingEnd bool
	}{
		{"\nGoal.\n\n## Requirements\n\n" + listStartLine + "\n- req_a1a1a1: A.\n", true},
		{"\nGoal.\n\n## Requirements\n\n- req_a1a1a1: A.\n<!-- mason: end of list -->\n", false},
	} {
		g := load(t,
			prdWith("prd_a1a1a1", c.body, "status: proposed"),
			file("req_a1a1a1", "statement: A.", "part_of: [prd_a1a1a1]"),
		)
		n := g.Node("prd_a1a1a1")
		got, _ := n.BodyWithList()
		// The body starts on line 7; the marker is its sixth line or seventh.
		line := 12
		if !c.missingEnd {
			line = 13
		}
		if got.How != ListBroken || got.MissingEnd != c.missingEnd || got.Line != line || got.Body != c.body {
			t.Errorf("BodyWithList = %+v", got)
		}
	}
}

// A body ending inside fenced code gets no list added.
func TestBodyWithListInOpenFence(t *testing.T) {
	body := "\n## Goal\n\n```\nmason sync\n"
	g := load(t,
		prdWith("prd_a1a1a1", body, "status: proposed"),
		file("req_a1a1a1", "statement: A.", "part_of: [prd_a1a1a1]"),
	)
	if got, _ := g.Node("prd_a1a1a1").BodyWithList(); got.How != ListInOpenFence || got.Body != body {
		t.Errorf("BodyWithList = %+v", got)
	}
}

// Each member is listed once, however many links it has to the record, and
// a sub-record with a link of the declared edge isn't a member.
func TestMemberListOncePerRecord(t *testing.T) {
	g, _ := loadFiles(t, map[string]string{
		"prd/prd_a1a1a1.md":         prdWith("prd_a1a1a1", "\nGoal.\n", "status: proposed"),
		"requirement/req_a1a1a1.md": file("req_a1a1a1", "statement: A.", "part_of: [prd_a1a1a1, prd_a1a1a1]"),
	})
	if m, _ := g.Node("prd_a1a1a1").MemberList(); len(m.Lines) != 1 {
		t.Errorf("lines = %v", m.Lines)
	}
	g = load(t,
		file("ev_a1a1a1"),
		file("bel_a1a1a1", "claim: A claim.", "support:\n  - {id: s1, direction: supports, evidence: ev_a1a1a1}"),
	)
	n := g.Node("ev_a1a1a1")
	ty := *n.File.Type
	ty.List = &registry.ListSpec{Type: "belief", Edge: "evidence", Field: "claim", Heading: "Beliefs"}
	n.File.Type = &ty
	if m, ok := n.MemberList(); !ok || len(m.Lines) != 0 {
		t.Errorf("lines = %v, %v", m.Lines, ok)
	}
}

// A revision's kept body leaves out its list, as the fingerprint does.
func TestKeptFingerprintLeavesOutTheList(t *testing.T) {
	g := load(t,
		prdWith("prd_a1a1a1", "\nGoal.\n", "status: proposed"),
		file("req_a1a1a1", "statement: A.", "part_of: [prd_a1a1a1]"),
	)
	n := g.Node("prd_a1a1a1")
	listed, _ := n.BodyWithList()
	kept := n.Wording()
	kept["body"] = record.Str(listed.Body)
	if fp, ok := n.KeptFingerprint(Revision{Kept: kept}); !ok || fp != n.Fingerprint() {
		t.Errorf("KeptFingerprint = %s, %v; want %s", fp, ok, n.Fingerprint())
	}
}

// A body that is its type's template plus the list is still the template.
func TestHasTemplateBodyLeavesOutTheList(t *testing.T) {
	g := load(t, file("prd_a1a1a1", "status: proposed"))
	n := g.Node("prd_a1a1a1")
	ty := *n.File.Type
	ty.Body = "## Goal\n\n_Say what it is for._\n"
	n.File.Type = &ty
	n.File.Record.Body = "\n" + withEmptyList(&ty, ty.Body)
	if !n.HasTemplateBody() {
		t.Errorf("not the template body:\n%s", n.File.Record.Body)
	}
}
