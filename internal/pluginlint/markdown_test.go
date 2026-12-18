package pluginlint

import (
	"reflect"
	"testing"

	"github.com/andycondon/loremason/internal/diag"
)

// ---- spanRef ----

func TestSpanRef(t *testing.T) {
	tests := []struct {
		text string
		want Ref
		ok   bool
	}{
		{"alpha:one", Ref{"alpha", "one"}, true},
		{"/alpha:run-task <task> [owner/repo]", Ref{"alpha", "run-task"}, true},
		{"/alpha:run-task", Ref{"alpha", "run-task"}, true},
		{"a-b:c-d2", Ref{"a-b", "c-d2"}, true},
		{"alpha:one ", Ref{"alpha", "one"}, true},
		{"file:line", Ref{"file", "line"}, true},
		{"alpha:docs/a.md", Ref{}, false},
		{"Alpha:one", Ref{}, false},
		{"alpha:One", Ref{}, false},
		{"see alpha:one", Ref{}, false},
		{"alpha:one,", Ref{}, false},
		{"alpha:", Ref{}, false},
		{":one", Ref{}, false},
		{"alpha:one:two", Ref{}, false},
		{"https://x.y", Ref{}, false},
		{"1a:b", Ref{}, false},
		{"//alpha:one", Ref{}, false},
		{"alpha:one\targ", Ref{}, false},
		{"", Ref{}, false},
	}
	for _, tt := range tests {
		got, ok := spanRef(tt.text)
		if got != tt.want || ok != tt.ok {
			t.Errorf("spanRef(%q) = %v, %v; want %v, %v", tt.text, got, ok, tt.want, tt.ok)
		}
	}
}

// ---- spanName ----

func TestSpanName(t *testing.T) {
	for _, tt := range []struct {
		text string
		ok   bool
	}{{"alpha", true}, {"a-b2", true}, {"alpha:one", false}, {"Alpha", false}, {"a b", false}, {"1a", false}, {"", false}} {
		got, ok := spanName(tt.text)
		if ok != tt.ok || (ok && got != tt.text) {
			t.Errorf("spanName(%q) = %q, %v; want ok %v", tt.text, got, ok, tt.ok)
		}
	}
}

// ---- readSpans ----

func TestReadSpans(t *testing.T) {
	// The fenced, tilde-fenced, indented and HTML blocks and plain prose yield
	// nothing; the multi-line span reads as "multi line:span", which is no
	// reference.
	src := "# Heading `alpha:one`\n" +
		"\n" +
		"Run `/alpha:two <task> [owner/repo]`, then `beta:three`.\n" +
		"Plain alpha:prose is not read, nor `see alpha:longer`, `alpha:docs/a.md`, `Alpha:upper` or `file:line`.\n" +
		"\n" +
		"- a list item with `beta:four`\n" +
		"> a quote with `beta:five`\n" +
		"\n" +
		"| Plugin | Skills |\n" +
		"|---|---|\n" +
		"| `alpha:six` | x |\n" +
		"\n" +
		"```\n" +
		"`alpha:fenced` alpha:fenced\n" +
		"```\n" +
		"\n" +
		"~~~md\n" +
		"`alpha:tilde`\n" +
		"~~~\n" +
		"\n" +
		"    `alpha:indented`\n" +
		"\n" +
		"<div>`alpha:html`</div>\n" +
		"\n" +
		"A `multi\nline:span` and ``alpha:seven`` and [`alpha:eight`](x.md).\r\n"
	at := func(n int) diag.Pos { return diag.Pos{Path: "a.md", Line: n} }
	want := []Span{
		{at(1), Ref{"alpha", "one"}, "alpha:one"},
		{at(3), Ref{"alpha", "two"}, "/alpha:two <task> [owner/repo]"},
		{at(3), Ref{"beta", "three"}, "beta:three"},
		{at(4), Ref{"file", "line"}, "file:line"},
		{at(6), Ref{"beta", "four"}, "beta:four"},
		{at(7), Ref{"beta", "five"}, "beta:five"},
		{at(11), Ref{"alpha", "six"}, "alpha:six"},
		{at(26), Ref{"alpha", "seven"}, "alpha:seven"},
		{at(26), Ref{"alpha", "eight"}, "alpha:eight"},
	}
	if got := readSpans("a.md", []byte(src), 1); !reflect.DeepEqual(got, want) {
		t.Errorf("readSpans = %+v\nwant %+v", got, want)
	}
}

func TestReadSpansCountsFromFirst(t *testing.T) {
	got := readSpans("b.md", []byte("`a:b`\n\n`c:d`\n"), 5)
	if len(got) != 2 || got[0].Line != 5 || got[1].Line != 7 {
		t.Errorf("readSpans = %+v; want lines 5 and 7", got)
	}
}

func TestReadSpansJoinsLines(t *testing.T) {
	got := readSpans("c.md", []byte("x `alpha:one\nmore` y\n"), 1)
	want := []Span{{diag.Pos{Path: "c.md", Line: 1}, Ref{"alpha", "one"}, "alpha:one more"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("readSpans = %+v; want %+v", got, want)
	}
}

func TestReadSpansNone(t *testing.T) {
	for _, src := range []string{"Plain alpha:one text.\n", ""} {
		if got := readSpans("d.md", []byte(src), 1); got != nil {
			t.Errorf("readSpans(%q) = %+v; want nil", src, got)
		}
	}
}

// ---- readTables ----

func TestReadTables(t *testing.T) {
	src := "Intro\n" +
		"\n" +
		"| **Plugin** | Brings |\n" +
		"|---|---|\n" +
		"| `a` (the x) | the skills `s1`, `s2`; the agents `g` |\n" +
		"| `b` |\n" +
		"\n" +
		"- item\n" +
		"\n" +
		"  | Skill | x |\n" +
		"  |---|---|\n" +
		"  | `a:s1` | y |\n" +
		"\n" +
		"```\n" +
		"| Fenced | x |\n" +
		"|---|---|\n" +
		"```\n"
	got := readTables([]byte(src))
	if len(got) != 2 {
		t.Fatalf("tables = %+v, want 2", got)
	}
	first := got[0]
	if first.Line != 3 || first.HeaderText() != "Plugin" || first.Header[1].Text != "Brings" {
		t.Errorf("first = %+v", first)
	}
	if len(first.Rows) != 2 || first.Rows[0].Line != 5 || first.Rows[1].Line != 6 {
		t.Fatalf("first rows = %+v", first.Rows)
	}
	if c := first.Rows[0].Cells[0]; c.Text != "a (the x)" || !reflect.DeepEqual(c.Codes, []string{"a"}) {
		t.Errorf("cell = %+v", c)
	}
	if c := first.Rows[0].Cells[1]; !reflect.DeepEqual(c.Codes, []string{"s1", "s2", "g"}) {
		t.Errorf("cell = %+v", c)
	}
	if cs := first.Rows[1].Cells; len(cs) != 2 || cs[1].Text != "" || cs[1].Codes != nil {
		t.Errorf("short row cells = %+v", cs)
	}
	second := got[1]
	if second.Line != 10 || second.HeaderText() != "Skill" || len(second.Rows) != 1 || second.Rows[0].Line != 12 ||
		!reflect.DeepEqual(second.Rows[0].Cells[0].Codes, []string{"a:s1"}) {
		t.Errorf("second = %+v", second)
	}
}

func TestReadTablesNone(t *testing.T) {
	if got := readTables([]byte("Just text.\n\n```\n| a |\n|---|\n```\n")); got != nil {
		t.Errorf("readTables = %+v, want nil", got)
	}
}
