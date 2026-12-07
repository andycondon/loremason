package margin

import (
	"slices"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws"
)

// A part made from the part template has a Ratings table with the columns
// ratings.go reads, so a new part can be cited at once.
func TestRatingsAgreeWithThePartTemplate(t *testing.T) {
	w := testws.New(t, nil)
	typ, err := registry.Load().Find("part")
	if err != nil {
		t.Fatal(err)
	}
	made, err := graph.Create(w.Root, typ, "Test part", time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC), graph.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	part := w.Node(made.ID)
	table, ok := part.Table(ratingsSection)
	if !ok {
		t.Fatalf("a new part has no %s table", ratingsSection)
	}
	for _, col := range []string{itemColumn, valueColumn, conditionColumn} {
		if !slices.Contains(table.Columns, col) {
			t.Errorf("a new part's %s table has no %s column; it has %v", ratingsSection, col, table.Columns)
		}
	}
	rows, ok := ratingsOf(part)
	if !ok || len(rows) != 0 {
		t.Errorf("ratingsOf a new part = %v, %v; want no rows and ok", rows, ok)
	}
}

func TestRatingsOfReadsTheRowsInOrder(t *testing.T) {
	_, g := loadChain(t, map[string]string{"part/part_j1j1j1.md": partRecord("part_j1j1j1", "Jack",
		[3]string{"Contact resistance", "30 milliohm max", ""},
		[3]string{"Current (carrying)", "5 A", "at 25 C"},
	)})
	rows, ok := ratingsOf(g.Node("part_j1j1j1"))
	want := []Rating{
		{"Contact resistance", "30 milliohm max", ""},
		{"Current (carrying)", "5 A", "at 25 C"},
	}
	if !ok || !slices.Equal(rows, want) {
		t.Errorf("got %v, %v; want %v", rows, ok, want)
	}
}

func TestRatingsOfAPartWithoutTheSection(t *testing.T) {
	_, g := loadChain(t, map[string]string{"part/part_j1j1j1.md": "---\nid: part_j1j1j1\ntitle: Jack\ncreated: 2026-11-22\n---\n\n## Summary\n\nNothing else.\n"})
	if rows, ok := ratingsOf(g.Node("part_j1j1j1")); ok || rows != nil {
		t.Errorf("got %v, %v; want none and false", rows, ok)
	}
}
