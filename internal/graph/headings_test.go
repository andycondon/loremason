package graph

import (
	"reflect"
	"strings"
	"testing"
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
