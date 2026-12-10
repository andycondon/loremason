package registry

import (
	"errors"
	"strings"
	"testing"

	"github.com/andycondon/loremason/schema"
)

func TestParseLintsAPack(t *testing.T) {
	const core = "https://github.com/andycondon/loremason/schema/"
	edgeMissing := packEdit{"types.yaml",
		"      part_of: {to: [initiative], propagates: false}",
		"      part_of: {to: [initiative], propagates: false}\n      blocks: {to: [widget], propagates: false}"}
	sectionMissing := packEdit{"types.yaml", "layer: committing", "layer: committing\n    sections: [Purpose]"}
	for _, c := range []struct {
		name  string
		edits []packEdit
		want  string
	}{
		{"edge missing from schema", []packEdit{edgeMissing}, "edge blocks isn't in the schema"},
		{"edge to no type", []packEdit{{"types.yaml", "part_of: {to: [initiative]", "part_of: {to: [nothing]"}}, `edge part_of points at unknown type "nothing"`},
		{"link field by a relative ref", []packEdit{{"widget.json", `"extra": {`, `"blocks": {"$ref": "../../../schema/common.json#/$defs/links"},` + "\n" + `"extra": {`}}, "link field blocks isn't in the registry"},
		{"revisions as a ref with no entries", []packEdit{{"widget.json", `"revisions": {`, `"revisions": {"$ref": "#/$defs/value"},` + "\n" + `"old_revisions": {`}}, "the schema's revisions field has no entries"},
		{"sub-record edge that would pin", []packEdit{{"types.yaml", "part: {to: [part], propagates: false, warn_other_types: true}", "part: {to: [widget], propagates: true}"}}, "sub-record elements, edge part would pin widget"},
		{"template edge field not empty", []packEdit{{"types.yaml", "part_of: []", "part_of: [ini_aaaaaa]"}}, "edge field part_of is"},
		{"section not in body", []packEdit{sectionMissing}, `section "Purpose" is not a heading in its body`},
		{"malformed body table", []packEdit{{"types.yaml", "_What the widget is for", "| a | b |\n      |---|\n\n      _What the widget is for"}}, `table "| a | b |" has 2 header cells but 1 delimiter cells`},
	} {
		_, err := Parse(schema.FS, goodPack(t, "good", c.edits...))
		var se *SchemaError
		if !errors.As(err, &se) {
			t.Errorf("%s: %v, want a *SchemaError", c.name, err)
			continue
		}
		if se.Rule != RuleLint || se.Origin.Pack != "good" || se.Type != "widget" || se.File != "" {
			t.Errorf("%s: %+v", c.name, se)
		}
		for _, want := range []string{"pack good", "type widget", c.want} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q lacks %q", c.name, err, want)
			}
		}
	}

	_, err := Parse(schema.FS, goodPack(t, "good", edgeMissing, sectionMissing))
	if err == nil {
		t.Fatal("two problems: no error")
	}
	first, second := strings.Index(err.Error(), "edge blocks isn't in the schema"), strings.Index(err.Error(), `section "Purpose"`)
	if first < 0 || second < first {
		t.Errorf("two problems, in the order of the checks: %q", err)
	}

	for _, c := range []struct {
		name  string
		edits []packEdit
	}{
		{"a property whose ref is the pack's own ref is not a link", []packEdit{
			{"widget.json", `"$defs": {`, `"$defs": {` + "\n" + `"ref": {"type": "string"},`},
			{"widget.json", `"extra": {`, `"note": {"$ref": "#/$defs/ref"},` + "\n" + `"extra": {`},
		}},
		{"revisions through a ref to a list", []packEdit{
			{"widget.json", `"revisions": {`, `"revisions": {"$ref": "#/$defs/revs"},` + "\n" + `"old_revisions": {`},
			{"widget.json", `"$defs": {`, `"$defs": {` + "\n" + `"revs": {"type": "array", "items": {"type": "object", "properties": {"rev": {"type": "integer"}, "commit": {"$ref": "` + core + `common.json#/$defs/commit"}}}},`},
		}},
	} {
		if _, err := Parse(schema.FS, goodPack(t, "good", c.edits...)); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestLintGuardsUntrustedInput(t *testing.T) {
	r, err := Parse(schema.FS, goodPack(t, "good"))
	if err != nil {
		t.Fatal(err)
	}
	errs := r.lint([]string{"nope"})
	var se *SchemaError
	if len(errs) != 1 || !errors.As(errs[0], &se) || se.Type != "nope" || !strings.Contains(errs[0].Error(), "no such type") {
		t.Errorf("an unknown type: %v", errs)
	}
	if errs := r.lint(r.Names()); len(errs) != 0 {
		t.Errorf("the good pack: %v", errs)
	}
	r, err = Parse(schema.FS, goodPack(t, "good"))
	if err != nil {
		t.Fatal(err)
	}
	r.Types["widget"].Schema = nil
	errs = r.lint([]string{"widget"})
	if len(errs) == 0 || !strings.Contains(errs[0].Error(), "no compiled schema") {
		t.Errorf("no schema: %v", errs)
	}
}

func TestLinkDefs(t *testing.T) {
	r := coreTypes(t)
	links, ref := r.linkDefs()
	if links == nil || ref == nil || links == ref {
		t.Fatalf("links %p, ref %p", links, ref)
	}
	if got := r.Types["task"].Schema.Properties["part_of"].Ref; got != links {
		t.Errorf("task part_of Ref = %p, want links %p", got, links)
	}
}
