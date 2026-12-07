package testws

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/schema"
)

// RenamedRegistry loads the shipped schemas with the bill-of-materials names
// changed: the bom_line type is shopping_row, part is widget, and the keys the
// code reads from types.yaml (the status field, the lists, their statuses, the
// shown fields and the heading) are all different. A test that passes with it
// and with the shipped registry reads those names from the registry, not from
// its own text. It fails the test if an old name is no longer in the schemas.
func RenamedRegistry(t testing.TB) *registry.Registry {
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
	edit := func(file string, all bool, pairs ...string) {
		t.Helper()
		text := string(out[file].Data)
		for i := 0; i < len(pairs); i += 2 {
			old, new := pairs[i], pairs[i+1]
			if !strings.Contains(text, old) {
				t.Fatalf("%s has no %q", file, old)
			}
			n := 1
			if all {
				n = -1
			}
			text = strings.Replace(text, old, new, n)
		}
		out[file].Data = []byte(text)
	}
	move := func(from, to string) {
		t.Helper()
		if out[from] == nil {
			t.Fatalf("no schema file %s", from)
		}
		out[to] = out[from]
		delete(out, from)
		edit(to, false, "schema/"+from, "schema/"+to)
	}

	edit("types.yaml", true,
		"bom_line", "shopping_row",
		"candidates", "options_list",
		"selected", "chosen",
		"quantity", "count",
		"lifecycle", "supply",
		"where: bill of materials", "where: shopping")
	edit("types.yaml", false,
		"  part:\n    prefix: part", "  widget:\n    prefix: part",
		"part: {to: [part],", "pick: {to: [widget],")

	move("bom-line.json", "shopping-row.json")
	edit("shopping-row.json", true,
		"bom_line", "shopping_row",
		"candidates", "options_list",
		"selected", "chosen",
		"quantity", "count",
		"\"part\"", "\"pick\"")
	move("part.json", "widget.json")
	edit("widget.json", true, "\"lifecycle\"", "\"supply\"")

	reg, err := registry.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}
