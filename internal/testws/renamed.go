package testws

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/schema"
)

// Edit replaces Old with New in a schema file: every occurrence, or only the
// first when First is set. SchemaWith fails the test if Old isn't there.
type Edit struct {
	Old, New string
	First    bool
}

// Edits describes how SchemaWith changes the shipped schemas. Moves renames
// schema files (from -> to), and rewrites the file's own "schema/<from>" to
// "schema/<to>". Replace lists each file's edits, keyed by the name the file
// has after the moves, and applies them in order.
type Edits struct {
	Moves   map[string]string
	Replace map[string][]Edit
}

// SchemaWith returns the shipped schemas with the edits applied, for a test
// that loads an edited schema with registry.Parse. It fails the test if a moved
// file or an edit's old text isn't there.
func SchemaWith(t testing.TB, edits Edits) fs.FS {
	t.Helper()
	out := fstest.MapFS{}
	files, err := fs.Glob(schema.FS, "*")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		data, err := fs.ReadFile(schema.FS, f)
		if err != nil {
			t.Fatal(err)
		}
		out[f] = &fstest.MapFile{Data: data}
	}
	for from, to := range edits.Moves {
		if out[from] == nil {
			t.Fatalf("no schema file %s", from)
		}
		out[to] = out[from]
		delete(out, from)
		out[to].Data = []byte(strings.ReplaceAll(string(out[to].Data), "schema/"+from, "schema/"+to))
	}
	for file, list := range edits.Replace {
		if out[file] == nil {
			t.Fatalf("no schema file %s", file)
		}
		text := string(out[file].Data)
		for _, e := range list {
			if !strings.Contains(text, e.Old) {
				t.Fatalf("%s has no %q", file, e.Old)
			}
			n := -1
			if e.First {
				n = 1
			}
			text = strings.Replace(text, e.Old, e.New, n)
		}
		out[file].Data = []byte(text)
	}
	return out
}

// RenamedRegistry loads the shipped schemas with the bill-of-materials names
// changed: the bom_line type is shopping_row, part is widget, and the keys the
// code reads from types.yaml (the status field, the lists, their statuses, the
// shown fields and the heading) are all different. A test that passes with it
// and with the shipped registry reads those names from the registry, not from
// its own text. It fails the test if an old name is no longer in the schemas.
func RenamedRegistry(t testing.TB) *registry.Registry {
	t.Helper()
	reg, err := registry.Parse(SchemaWith(t, Edits{
		Moves: map[string]string{"bom-line.json": "shopping-row.json", "part.json": "widget.json"},
		Replace: map[string][]Edit{
			"types.yaml": {
				{Old: "bom_line", New: "shopping_row"},
				{Old: "candidates", New: "options_list"},
				{Old: "selected", New: "chosen"},
				{Old: "quantity", New: "count"},
				{Old: "lifecycle", New: "supply"},
				{Old: "where: bill of materials", New: "where: shopping"},
				{Old: "  part:\n    prefix: part", New: "  widget:\n    prefix: part", First: true},
				{Old: "part: {to: [part],", New: "pick: {to: [widget],", First: true},
			},
			"shopping-row.json": {
				{Old: "bom_line", New: "shopping_row"},
				{Old: "candidates", New: "options_list"},
				{Old: "selected", New: "chosen"},
				{Old: "quantity", New: "count"},
				{Old: "\"part\"", New: "\"pick\""},
			},
			"widget.json": {{Old: "\"lifecycle\"", New: "\"supply\""}},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return reg
}
