package graph

import (
	"reflect"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

func TestHeadings(t *testing.T) {
	const rec = "---\nid: task_h1h1h1\ntitle: Headings\ncreated: 2026-11-22\n---\n\n# Title\n## Intent\nText.\n###  Deeper\n```gherkin\n## Value\n```\n   ##   Scope  ##\n~~~\n## Not one\n~~~\n##NoSpace\n## Acceptance criteria\n"
	want := []Heading{{1, "Title", 7}, {2, "Intent", 8}, {3, "Deeper", 10}, {2, "Scope", 14}, {2, "Acceptance criteria", 19}}
	for _, eol := range []string{"\n", "\r\n"} {
		// load can't find the id on a CRLF line, so name the path here.
		g, ds := loadFiles(t, map[string]string{"task/task_h1h1h1.md": strings.ReplaceAll(rec, "\n", eol)})
		if len(ds) > 0 {
			t.Fatalf("diagnostics loading:\n%s", lines(ds))
		}
		if got := g.Node("task_h1h1h1").Headings(); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: headings are %v, want %v", eol, got, want)
		}
	}
}

func TestHeadingsOfAnUnreadableFile(t *testing.T) {
	g, _ := loadFiles(t, map[string]string{"task/task_u1u1u1.md": "\xff\n"})
	if got := g.Node("task_u1u1u1").Headings(); got != nil {
		t.Errorf("headings are %v", got)
	}
}

// taskWithBody loads a task whose body is body, and returns it.
func taskWithBody(t *testing.T, body string) *Node {
	t.Helper()
	const head = "---\nid: task_h2h2h2\ntitle: Body\ncreated: 2026-11-22\n---\n"
	g, ds := loadFiles(t, map[string]string{"task/task_h2h2h2.md": head + body})
	if len(ds) > 0 {
		t.Fatalf("diagnostics loading:\n%s", lines(ds))
	}
	return g.Node("task_h2h2h2")
}

func TestHeadingsFenceAndIndentRules(t *testing.T) {
	for _, c := range []struct {
		name string
		body string
		want []string // the heading texts found
	}{
		{"a shorter closing fence doesn't close", "````\n```\n## Hidden\n````\n## Shown\n", []string{"Shown"}},
		{"a closing fence with trailing text doesn't close", "```\n``` text\n## Hidden\n```\n## Shown\n", []string{"Shown"}},
		{"backticks don't close a tilde fence", "~~~\n```\n## Hidden\n~~~\n## Shown\n", []string{"Shown"}},
		{"four spaces isn't a heading", "    ## Code\n## Shown\n", []string{"Shown"}},
		{"three spaces is a heading", "   ## Indented\n", []string{"Indented"}},
		{"an HTML comment isn't headings", "<!--\n## Hidden\n-->\n## Shown\n", []string{"Shown"}},
		{"an HTML comment ends at the first line holding -->", "   <!-- note\n## Hidden --> after\n## Shown\n", []string{"Shown"}},
		{"a one-line HTML comment closes itself", "<!-- note -->\n## Shown\n", []string{"Shown"}},
		{"a fence inside an HTML comment opens nothing", "<!--\n```\n-->\n## Shown\n", []string{"Shown"}},
		{"an HTML comment inside a fence opens nothing", "```\n<!--\n```\n## Shown\n", []string{"Shown"}},
		{"four spaces before <!-- isn't a comment", "    <!--\n## Shown\n", []string{"Shown"}},
	} {
		var got []string
		for _, h := range taskWithBody(t, c.body).Headings() {
			got = append(got, h.Text)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: headings are %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRepeatedHeadings(t *testing.T) {
	for _, c := range []struct {
		name string
		body string
		want []Repeat
	}{
		{"the same name twice", "\n## Notes\n\n## Notes\n", []Repeat{{Heading{2, "Notes", 7}, Heading{2, "Notes", 9}}}},
		{"names differing in case", "\n## Intent\n## INTENT\n", []Repeat{{Heading{2, "Intent", 7}, Heading{2, "INTENT", 8}}}},
		{"each later one is paired with the first", "\n### A\n### a\n### A\n", []Repeat{{Heading{3, "A", 7}, Heading{3, "a", 8}}, {Heading{3, "A", 7}, Heading{3, "A", 9}}}},
		{"different levels aren't repeats", "\n## Value\n### Value\n", nil},
		{"distinct names", "\n## Intent\n## Value\n", nil},
		{"headings in fenced code aren't sections", "\n## Value\n```gherkin\n## Value\n```\n~~~mermaid\n## Value\n~~~\n", nil},
		{"headings with no text aren't counted", "\n##\n##\n", nil},
		{"headings in an HTML comment aren't sections", "\n## Notes\n<!--\n## Notes\n-->\n", nil},
	} {
		if got := taskWithBody(t, c.body).RepeatedHeadings(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRepeatedHeadingsOfAnUnreadableFile(t *testing.T) {
	g, _ := loadFiles(t, map[string]string{"task/task_u1u1u1.md": "\xff\n"})
	if got := g.Node("task_u1u1u1").RepeatedHeadings(); got != nil {
		t.Errorf("repeats are %v", got)
	}
}

func TestMissingSections(t *testing.T) {
	all := "## Intent\n## Value\n## Scope\n## Acceptance criteria\n"
	for _, c := range []struct {
		name string
		body string
		want []string
	}{
		{"all present", all, nil},
		{"one missing", "## Intent\n## Scope\n## Acceptance criteria\n", []string{"Value"}},
		{"only inside a fence", "## Intent\n```\n## Value\n```\n## Scope\n## Acceptance criteria\n", []string{"Value"}},
		{"level 3 doesn't count", "## Intent\n### Value\n## Scope\n## Acceptance criteria\n", []string{"Value"}},
		{"case differs", "## intent\n## value\n## SCOPE\n## acceptance Criteria\n", nil},
		{"none, in the type's order", "Nothing.\n", []string{"Intent", "Value", "Scope", "Acceptance criteria"}},
	} {
		if got := taskWithBody(t, c.body).MissingSections(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: missing %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMissingSectionsNoneToCheck(t *testing.T) {
	g, _ := loadFiles(t, map[string]string{"task/task_u1u1u1.md": "\xff\n"})
	if got := g.Node("task_u1u1u1").MissingSections(); got != nil {
		t.Errorf("unreadable file: missing %v", got)
	}
	g = load(t, file("bel_7k3m9q", "status: held", "support:\n  - {id: s1}"))
	if got := g.Node("bel_7k3m9q").MissingSections(); got != nil {
		t.Errorf("type with no Sections: missing %v", got)
	}
	if got := g.Node("bel_7k3m9q/s1").MissingSections(); got != nil {
		t.Errorf("sub-record: missing %v", got)
	}
}

func TestSection(t *testing.T) {
	for _, c := range []struct {
		name    string
		body    string
		section string
		want    string
		wantOK  bool
	}{
		{"text between headings", "## Intent\nThe text.\n## Value\nOther.\n", "Intent", "The text.", true},
		{"a level 3 stays inside", "## Intent\nThe text.\n### Sub\nMore.\n## Value\nOther.\n", "Intent", "The text.\n### Sub\nMore.", true},
		{"a fenced heading stays inside", "## Intent\nThe text.\n```\n## Value\n```\n## Value\nOther.\n", "Intent", "The text.\n```\n## Value\n```", true},
		{"the last section runs to the end", "## Intent\nA.\n## Value\nLast one.\nTwo lines.\n", "Value", "Last one.\nTwo lines.", true},
		{"an empty section", "## Intent\n## Value\nOther.\n", "Intent", "", true},
		{"a missing section", "## Intent\nA.\n", "Value", "", false},
		{"case-insensitive", "## intent\nThe text.\n", "INTENT", "The text.", true},
		{"CRLF body", "## Intent\r\nThe text.\r\n## Value\r\nOther.\r\n", "Intent", "The text.", true},
	} {
		got, ok := taskWithBody(t, c.body).Section(c.section)
		if got != c.want || ok != c.wantOK {
			t.Errorf("%s: got %q, %v; want %q, %v", c.name, got, ok, c.want, c.wantOK)
		}
	}
}

func TestSectionNoneToRead(t *testing.T) {
	g, _ := loadFiles(t, map[string]string{"task/task_u1u1u1.md": "\xff\n"})
	if got, ok := g.Node("task_u1u1u1").Section("Intent"); got != "" || ok {
		t.Errorf("unreadable file: got %q, %v", got, ok)
	}
	g = load(t, file("bel_7k3m9q", "status: held", "support:\n  - {id: s1}"))
	if got, ok := g.Node("bel_7k3m9q/s1").Section("Intent"); got != "" || ok {
		t.Errorf("sub-record: got %q, %v", got, ok)
	}
}

func TestSectionLines(t *testing.T) {
	for _, c := range []struct {
		name       string
		body       string
		section    string
		start, end int
		ok         bool
	}{
		{"a section in the middle", "## Intent\nA.\n## Value\nB.\nC.\n## Scope\nD.\n", "Value", 3, 5, true},
		{"the last section", "## Intent\nA.\n## Value\nB.\n", "Value", 3, 5, true},
		{"the first of two with a name", "## Value\nA.\n## Value\nB.\n", "Value", 1, 2, true},
		{"a name in another case", "## intent\nA.\n", "INTENT", 1, 3, true},
		{"CRLF body", "## Intent\r\nA.\r\n## Value\r\nB.\r\n", "Intent", 1, 2, true},
		{"a fenced heading doesn't end it", "## Intent\n```\n## Value\n```\n## Scope\n", "Intent", 1, 4, true},
		{"no such section", "## Intent\nA.\n", "Value", 0, 0, false},
	} {
		start, end, ok := taskWithBody(t, c.body).SectionLines(c.section)
		if start != c.start || end != c.end || ok != c.ok {
			t.Errorf("%s: got %d, %d, %v; want %d, %d, %v", c.name, start, end, ok, c.start, c.end, c.ok)
		}
	}
}

func TestUnready(t *testing.T) {
	const placeholder = "```gherkin\nFeature: <what the task delivers>\n\n  Scenario: <one observable behaviour>\n    Given <the starting state>\n    When <what someone does>\n    Then <what they can see>\n```\n"
	for _, c := range []struct {
		name string
		body string
		want []string
	}{
		{"the untouched template", "", []string{"Intent", "Acceptance criteria"}},
		{"both written", "## Intent\nFor Andy.\n## Acceptance criteria\n```gherkin\nGiven a task\nWhen it is hollowed\nThen one line stays\n```\n", nil},
		{"intent only", "## Intent\nFor Andy.\n## Acceptance criteria\n_Gherkin scenarios someone can check by watching the behaviour. Name no types, packages or files._\n", []string{"Acceptance criteria"}},
		{"placeholder block is not criteria", "## Intent\nFor Andy.\n## Acceptance criteria\n" + placeholder, []string{"Acceptance criteria"}},
		{"empty headings", "## Intent\n\n## Acceptance criteria\n\n", []string{"Intent", "Acceptance criteria"}},
		{"missing heading", "## Intent\nFor Andy.\n", []string{"Acceptance criteria"}},
		{"extra text beside the placeholder counts", "## Intent\nx\n## Acceptance criteria\n" + placeholder + "Plus a line.\n", nil},
	} {
		body := c.body
		if body == "" {
			body = registryTaskBody(t)
		}
		if got := taskWithBody(t, body).Unready(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: unready is %v, want %v", c.name, got, c.want)
		}
	}
}

func registryTaskBody(t *testing.T) string {
	t.Helper()
	return mustFind(t, "task").Body
}

func mustFind(t *testing.T, name string) *registry.Type {
	t.Helper()
	ty, err := coretypes.Registry().Find(name)
	if err != nil {
		t.Fatal(err)
	}
	return ty
}

func TestTemplateOnlyAndBodyWithoutEmptyOptional(t *testing.T) {
	n := taskWithBody(t, "\n## Intent\n\nWritten.\n\n## Value\n\n_Why it is worth doing: what it makes possible, or what goes wrong without it._\n\n## Scope\n\n- **In:**\n- **Out:**\n\n## Acceptance criteria\n\nGiven x\n\n## Notes\n\n_Only what the builder needs that the criteria can't say. Delete this section if there is nothing for it._\n")
	if got, want := strings.Join(n.TemplateOnly(), ","), "Value,Scope,Notes"; got != want {
		t.Errorf("TemplateOnly = %q, want %q", got, want)
	}
	got := n.BodyWithoutEmptyOptional()
	if strings.Contains(got, "Notes") || strings.Contains(got, "Delete this section") || !strings.HasSuffix(got, "Given x\n") || !strings.Contains(got, "## Value") {
		t.Errorf("BodyWithoutEmptyOptional:\n%s", got)
	}
	// A written Notes stays.
	w := taskWithBody(t, "\n## Intent\n\nA.\n\n## Notes\n\nKeep this.\n")
	if got := w.BodyWithoutEmptyOptional(); got != w.File.Record.Body {
		t.Errorf("BodyWithoutEmptyOptional changed a written Notes:\n%s", got)
	}
}

func TestBody(t *testing.T) {
	n := taskWithBody(t, "\n## Intent\n\nWritten.\n")
	if got, want := n.Body(), n.File.Record.Body; got == "" || got != want {
		t.Errorf("Body = %q, want %q", got, want)
	}
	if got := (&Node{}).Body(); got != "" {
		t.Errorf("Body of an unreadable file = %q", got)
	}
}

// TestReadyAndOptionalSectionsComeFromTheType gives a node a type whose ready
// section is Value and whose optional section is Scope, and expects those, not
// a task's Intent, Acceptance criteria and Notes, to be honoured.
func TestReadyAndOptionalSectionsComeFromTheType(t *testing.T) {
	n := taskWithBody(t, "## Intent\nWritten.\n## Value\n\n## Scope\n\n_Scope guide._\n\n## Notes\n\n_Notes guide._\n")
	ty := *n.File.Type
	ty.ReadySections, ty.OptionalSections = []string{"Value"}, []string{"Scope"}
	ty.Body = "## Intent\n## Value\n## Scope\n_Scope guide._\n## Notes\n_Notes guide._\n"
	n.File.Type = &ty
	if got := n.Unready(); !reflect.DeepEqual(got, []string{"Value"}) {
		t.Errorf("Unready = %v, want [Value]", got)
	}
	got := n.BodyWithoutEmptyOptional()
	if strings.Contains(got, "## Scope") || !strings.Contains(got, "## Notes") {
		t.Errorf("BodyWithoutEmptyOptional should drop Scope and keep Notes:\n%s", got)
	}
	ty.ReadySections = nil
	if got := n.Unready(); got != nil {
		t.Errorf("a type with no ReadySections: unready %v", got)
	}
}

// TestUnwrittenSectionsLeaveOutTheTypesOptionalOnes gives a node a type whose
// optional section is Scope: Notes is reported as unwritten, Scope is not.
func TestUnwrittenSectionsLeaveOutTheTypesOptionalOnes(t *testing.T) {
	n := taskWithBody(t, "\n## Intent\n\nWritten.\n\n## Scope\n\n_Scope guide._\n\n## Notes\n\n_Notes guide._\n")
	ty := *n.File.Type
	ty.OptionalSections = []string{"scope"}
	ty.Body = "## Intent\n## Scope\n_Scope guide._\n## Notes\n_Notes guide._\n"
	n.File.Type = &ty
	if got := strings.Join(n.UnwrittenSections(), ","); got != "Notes" {
		t.Errorf("UnwrittenSections = %q, want Notes", got)
	}
	if got := (&Node{}).UnwrittenSections(); got != nil {
		t.Errorf("UnwrittenSections of an unreadable file = %v", got)
	}
}

// TestBodyWithoutEmptyOptionalDropsEveryEmptyOne gives a type two optional
// sections, both template-only: neither remains.
func TestBodyWithoutEmptyOptionalDropsEveryEmptyOne(t *testing.T) {
	n := taskWithBody(t, "\n## Intent\n\nWritten.\n\n## Scope\n\n_Scope guide._\n\n## Notes\n\n_Notes guide._\n")
	ty := *n.File.Type
	ty.OptionalSections = []string{"Scope", "Notes"}
	ty.Body = "## Intent\n## Scope\n_Scope guide._\n## Notes\n_Notes guide._\n"
	n.File.Type = &ty
	got := n.BodyWithoutEmptyOptional()
	if strings.Contains(got, "## Scope") || strings.Contains(got, "## Notes") || !strings.Contains(got, "Written.") {
		t.Errorf("want both optional sections gone:\n%s", got)
	}
}

// TestDuplicateOptionalSectionsAreJudgedByTheirOwnText: with two Notes
// sections, only the template-only one is removed, whichever comes first.
func TestDuplicateOptionalSectionsAreJudgedByTheirOwnText(t *testing.T) {
	const guide = "_Only what the builder needs that the criteria can't say. Delete this section if there is nothing for it._\n"
	for _, tc := range []struct {
		name, body, want string
	}{
		{"template first", "\n## Intent\n\nA.\n\n## Notes\n\n" + guide + "\n## Notes\n\nKeep this.\n", "\n## Intent\n\nA.\n\n## Notes\n\nKeep this.\n"},
		{"written first", "\n## Intent\n\nA.\n\n## Notes\n\nKeep this.\n\n## Notes\n\n" + guide, "\n## Intent\n\nA.\n\n## Notes\n\nKeep this.\n"},
	} {
		n := taskWithBody(t, tc.body)
		if got := n.BodyWithoutEmptyOptional(); got != tc.want {
			t.Errorf("%s: BodyWithoutEmptyOptional:\n%q\nwant\n%q", tc.name, got, tc.want)
		}
		// Notes is optional, so it is template-only yet not unwritten.
		if got := strings.Join(n.TemplateOnly(), ","); got != "Notes" {
			t.Errorf("%s: TemplateOnly = %q, want Notes", tc.name, got)
		}
		if got := n.UnwrittenSections(); len(got) != 0 {
			t.Errorf("%s: UnwrittenSections = %v, want none", tc.name, got)
		}
	}
}

// TestTemplateOnlyReportsANameOnceWhateverItsCase: "## Intent" and "## INTENT",
// both template-only, report Intent once.
func TestTemplateOnlyReportsANameOnceWhateverItsCase(t *testing.T) {
	const guide = "_What will be true when this is done, and who it is for. Say what, not how._\n"
	n := taskWithBody(t, "## Intent\n"+guide+"## INTENT\n"+guide)
	if got := strings.Join(n.TemplateOnly(), ","); got != "Intent" {
		t.Errorf("TemplateOnly = %q, want Intent once", got)
	}
	if got := strings.Join(n.UnwrittenSections(), ","); got != "Intent" {
		t.Errorf("UnwrittenSections = %q, want Intent once", got)
	}
}

// TestSectionAndUnreadyUseTheFirstSectionWithAName: when Intent appears twice,
// the first decides, even if the second is written.
func TestSectionAndUnreadyUseTheFirstSectionWithAName(t *testing.T) {
	const guide = "_What will be true when this is done, and who it is for. Say what, not how._"
	n := taskWithBody(t, "## Intent\n"+guide+"\n## Intent\nFor Andy.\n## Acceptance criteria\nGiven x\n")
	if got, ok := n.Section("Intent"); !ok || got != guide {
		t.Errorf("Section = %q, %v; want the first's text", got, ok)
	}
	if got := n.Unready(); !reflect.DeepEqual(got, []string{"Intent"}) {
		t.Errorf("Unready = %v, want [Intent]", got)
	}
}

func TestSameName(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Intent", "Intent", true},
		{"Intent", "INTENT", true},
		{" Notes ", "notes", true},
		{"Ärger", "ÄRGER", true},
		{"Value", "Values", false},
		{"Acceptance criteria", "Acceptance  criteria", false},
	} {
		if got := sameName(c.a, c.b); got != c.want {
			t.Errorf("sameName(%q, %q) is %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
