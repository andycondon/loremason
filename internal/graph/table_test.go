package graph

import (
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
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

func TestTableRowReadsBackAsItsCells(t *testing.T) {
	cells := []string{"a | b", "two\r\nlines\there", `ends in \`, `kept \| as is`, "", "x", ""}
	row := TableRow(cells)
	if strings.ContainsAny(row, "\r\n") {
		t.Errorf("row has a line break: %q", row)
	}
	head := TableRow([]string{"1", "2", "3", "4", "5", "6", "7"})
	body := "\n## Ratings\n\n" + head + "\n|---|---|---|---|---|---|---|\n" + row + "\n"
	tab, ok := taskWithBody(t, body).Table("Ratings")
	if !ok {
		t.Fatal("no table")
	}
	want := [][]string{{"a | b", "two lines here", `ends in \`, `kept \| as is`, "", "x", ""}}
	if !reflect.DeepEqual(tab.Rows, want) {
		t.Errorf("rows %q, want %q", tab.Rows, want)
	}
}

// ---- Blocks ----

func TestBlocks(t *testing.T) {
	const body = "\nBefore any heading,\nover two lines.\n\n## Parts\n\n- first\n  continued\n\n  | A |\n  |---|\n  | 1 |\n\n- second\n  - nested\n\n    still nested\nlazy line\n* third\n10) tenth\n\n| B |\n|---|\n| 2 |\n| C |\n\n### Deeper\nProse.\n\n```\n| D |\n|---|\n\n## Not a heading\n```\n<!-- a\n\nnote -->\n\n## Empty\n\n## Parts\n\nAgain.\n"
	got := taskWithBody(t, body).Blocks()

	table := func(column string, rows ...string) *Table {
		t := &Table{Columns: []string{column}}
		for _, r := range rows {
			t.Rows = append(t.Rows, []string{r})
		}
		return t
	}
	assert.Equal(t, []Block{
		{Text: "Before any heading,\nover two lines."},
		{Section: "Parts", Text: "- first\n  continued"},
		{Section: "Parts", Table: table("A", "1")},
		{Section: "Parts", Text: "- second\n  - nested\n\n    still nested\nlazy line"},
		{Section: "Parts", Text: "* third"},
		{Section: "Parts", Text: "10) tenth"},
		{Section: "Parts", Table: table("B", "2", "C")},
		{Section: "Parts", Text: "### Deeper"},
		{Section: "Parts", Text: "Prose."},
		{Section: "Parts", Text: "```\n| D |\n|---|\n\n## Not a heading\n```"},
		{Section: "Parts", Text: "<!-- a\n\nnote -->"},
		{Section: "Parts", Text: "Again."},
	}, got)
}

func TestBlocksKeepsCodeNestedInAListItem(t *testing.T) {
	got := taskWithBody(t, "- run it\n\n  ```\n  mason sync\n\n  ```\n\n  then this\n\nafter\r\n```\nunclosed\n").Blocks()

	assert.Equal(t, []Block{
		{Text: "- run it\n\n  ```\n  mason sync\n\n  ```\n\n  then this"},
		{Text: "after"},
		{Text: "```\nunclosed"},
	}, got)
}

func TestTables(t *testing.T) {
	first := Table{Columns: []string{"Item", "Value"}, Rows: [][]string{{"a", "1 A"}}}
	second := Table{Columns: []string{"Pin", "Name", "Type"}, Rows: [][]string{{"1", "OE", "input"}, {"2", "1A", "input"}}}
	const one = "| Item | Value |\n| --- | --- |\n| a | 1 A |\n"
	const two = "| Pin | Name | Type |\n| --- | --- | --- |\n| 1 | OE | input |\n| 2 | 1A | input |\n"
	for _, c := range []struct {
		name string
		body string
		want []Table
	}{
		{"prose between", "## Pins\n\n" + one + "\nThe pins:\n\n" + two, []Table{first, second}},
		{"only a blank line between", "## Pins\n\n" + one + "\n" + two, []Table{first, second}},
		{"a row followed by a delimiter row stays a row", "## Pins\n\n" + one + "| --- | --- |\n", []Table{{Columns: first.Columns, Rows: [][]string{{"a", "1 A"}, {"---", "---"}}}}},
		{"a fenced table is left out", "## Pins\n\n```\n" + one + "```\n\n" + two, []Table{second}},
		{"the next section's table is left out", "## Pins\n\n" + one + "\n## Other\n\n" + two, []Table{first}},
		{"a section with no table", "## Pins\n\nProse.\n\n## Other\n\n" + two, nil},
		{"a missing section", "## Other\n\n" + two, nil},
	} {
		if got := taskWithBody(t, "\n"+c.body).Tables("Pins"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
