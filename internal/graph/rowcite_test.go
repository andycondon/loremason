package graph

import (
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/schema"
)

// rigPack declares a citing list under names of its own, and a second list
// with the same edge and no cites_rows.
var rigPack = registry.Pack{Name: "rigs", FS: fstest.MapFS{
	"types.yaml": {Data: []byte(`types:
  rig:
    prefix: rig
    layer: committing
    meaning: [title, body]
    subrecords:
      legs:
        type: leg
        cites_rows: {edge: source, item: row, condition: under, accepts: allows}
        edges:
          source: {to: [part], propagates: false}
          spare: {to: [part], propagates: false}
      notes:
        type: note
        edges:
          source: {to: [part], propagates: false}
    template: |
      legs: []
    body: |
      _What the rig is._
`)},
	"rig.json": {Data: []byte(`{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://github.com/andycondon/loremason/packs/rigs/schema/rig.json",
  "type": "object",
  "properties": {
    "id": {"type": "string"},
    "title": {"type": "string"},
    "created": {"type": "string"},
    "mentions": {"type": "array"},
    "allows": {"type": "array"},
    "legs": {"type": "array", "items": {"type": "object", "properties": {
      "id": {"type": "string"},
      "source": {},
      "spare": {},
      "pull": {"$ref": "#/$defs/reading"},
      "push": {"$ref": "#/$defs/reading"}
    }}},
    "notes": {"type": "array", "items": {"type": "object", "properties": {"id": {"type": "string"}, "source": {}}}}
  },
  "$defs": {"reading": {"type": "object", "properties": {"row": {"type": "string"}, "under": {"type": "string"}}}}
}`)},
}}

func TestRowCites(t *testing.T) {
	reg, err := registry.Parse(schema.FS, rigPack)
	require.NoError(t, err)
	root := t.TempDir()
	put := func(typ, id string, lines ...string) {
		p := RecordPath(reg.Types[typ], id)
		write(t, filepath.Join(root, filepath.FromSlash(p)), file(id, lines...))
	}
	put("part", "prt_7k3m9q", "aliases: [old-part]")
	put("part", "prt_8m4n2p")
	put("rig", "rig_7k3m9q",
		"allows: ['  at   25 C ']",
		"mentions: [prt_7k3m9q]",
		"legs:",
		"  - id: l1",
		"    source: old-part",
		"    pull: {row: ' Max   load ', under: ' at 25  C'}",
		"    label: text",
		"    push: {row: Min load}",
		"  - id: l2", // another part
		"    source: prt_8m4n2p",
		"    pull: {row: Other, under: at 25 C}",
		"  - id: l3", // another edge
		"    spare: prt_7k3m9q",
		"    pull: {row: Spare}",
		"  - id: l4", // stated values, which name no row
		"    source: prt_7k3m9q",
		"    pull: {value: 3 N}",
		"    push: [row]",
		"notes:",
		"  - id: n1", // a kind without cites_rows
		"    source: prt_7k3m9q",
		"    pull: {row: Note}",
	)
	put("rig", "rig_8m4n2p",
		"legs:",
		"  - id: l1",
		"    source: [prt_7k3m9q, old-part]",
		"    pull: {row: Max load, under: at 25 C}",
	)
	g, ds, err := Load(root, reg, nil)
	require.NoError(t, err)
	require.Empty(t, ds)

	first, second := g.Node("rig_7k3m9q/l1"), g.Node("rig_8m4n2p/l1")
	require.NotNil(t, first)
	require.NotNil(t, second)
	assert.Equal(t, []RowCite{
		{From: first, Field: "pull", Item: "Max load", Condition: "at 25 C", Accepted: true},
		{From: first, Field: "push", Item: "Min load"},
		{From: second, Field: "pull", Item: "Max load", Condition: "at 25 C"},
	}, g.Node("prt_7k3m9q").RowCites())
	assert.Empty(t, g.Node("rig_7k3m9q").RowCites(), "a record nothing cites")
}
