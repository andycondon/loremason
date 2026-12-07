package graph

import (
	"reflect"
	"testing"
)

func TestTable(t *testing.T) {
	const body = "\n## Ratings\n\nIntro.\n\n| Item | Value | Condition |\n| --- | :-: | --- |\n| a \\| b | 30 mohm | at 25 C |\n| short |\n\nAfter.\n\n| Other | Table |\n|---|---|\n| x | y |\n\n## Empty\n\n| Only | Head |\n| --- | --- |\n\n## Prose\n\n| not a table\nplain text\n"
	n := taskWithBody(t, body)

	tab, ok := n.Table("ratings")
	if !ok {
		t.Fatal("no table in Ratings")
	}
	if want := []string{"Item", "Value", "Condition"}; !reflect.DeepEqual(tab.Columns, want) {
		t.Errorf("columns %q, want %q", tab.Columns, want)
	}
	if want := [][]string{{"a | b", "30 mohm", "at 25 C"}, {"short"}}; !reflect.DeepEqual(tab.Rows, want) {
		t.Errorf("rows %q, want %q", tab.Rows, want)
	}
	if got := tab.Cell(tab.Rows[0], "Item"); got != "a | b" {
		t.Errorf("escaped pipe cell %q", got)
	}
	if got := tab.Cell(tab.Rows[1], "Condition"); got != "" {
		t.Errorf("short row cell %q, want empty", got)
	}
	if got := tab.Cell(tab.Rows[0], "Nope"); got != "" {
		t.Errorf("missing column cell %q, want empty", got)
	}

	empty, ok := n.Table("Empty")
	if !ok || len(empty.Rows) != 0 || len(empty.Columns) != 2 {
		t.Errorf("Empty is %v, %v; want two columns, no rows, true", empty, ok)
	}
	if _, ok := n.Table("Prose"); ok {
		t.Error("a | line with no delimiter row is a table")
	}
	if _, ok := n.Table("Missing"); ok {
		t.Error("a section that isn't there has a table")
	}
}

func TestTableSkipsFencedCode(t *testing.T) {
	const body = "\n## Ratings\n\n```\n| Example | Table |\n| --- | --- |\n| a | b |\n```\n\n~~~md\n| Tilde | Table |\n| --- | --- |\n~~~\n\n| Item | Value |\n| --- | --- |\n| real | 1 A |\n"
	tab, ok := taskWithBody(t, body).Table("Ratings")
	if !ok || !reflect.DeepEqual(tab.Columns, []string{"Item", "Value"}) || !reflect.DeepEqual(tab.Rows, [][]string{{"real", "1 A"}}) {
		t.Errorf("got %v, %v; want the table after the fences", tab, ok)
	}
	if _, ok := taskWithBody(t, "\n## Ratings\n\n```\n| a | b |\n| - | - |\n```\n").Table("Ratings"); ok {
		t.Error("a table inside a fence was read")
	}
}
