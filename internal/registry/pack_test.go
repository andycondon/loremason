package registry

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andycondon/loremason/schema"
)

// packEdit changes one file of a test pack: Old replaced by New once; Old empty
// sets the file to New; both empty deletes it.
type packEdit struct{ File, Old, New string }

// goodPack reads testdata/packs/good, renames it to name and applies the edits.
func goodPack(t *testing.T, name string, edits ...packEdit) Pack {
	t.Helper()
	dir := filepath.Join("testdata", "packs", "good")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := fstest.MapFS{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		m[e.Name()] = &fstest.MapFile{Data: []byte(strings.ReplaceAll(string(data), "packs/good/", "packs/"+name+"/"))}
	}
	for _, e := range edits {
		switch {
		case e.Old == "" && e.New == "":
			delete(m, e.File)
		case e.Old == "":
			m[e.File] = &fstest.MapFile{Data: []byte(e.New)}
		default:
			f := m[e.File]
			if f == nil || !strings.Contains(string(f.Data), e.Old) {
				t.Fatalf("%s has no %q", e.File, e.Old)
			}
			f.Data = []byte(strings.Replace(string(f.Data), e.Old, e.New, 1))
		}
	}
	return Pack{Name: name, FS: m}
}

// variant is the good pack with its type renamed (and its schema file to
// match), given another prefix, plus more edits.
func variant(t *testing.T, pack, typ, prefix string, more ...packEdit) Pack {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "packs", "good", "widget.json"))
	if err != nil {
		t.Fatal(err)
	}
	file := strings.ReplaceAll(typ, "_", "-") + ".json"
	json := strings.ReplaceAll(string(raw), "packs/good/schema/widget.json", "packs/"+pack+"/schema/"+file)
	edits := []packEdit{
		{"types.yaml", "  widget:", "  " + typ + ":"},
		{"types.yaml", "prefix: wid", "prefix: " + prefix},
		{"types.yaml", "type: gizmo", "type: gizmo_" + pack},
		{File: "widget.json"},
		{file, "", json},
	}
	return goodPack(t, pack, append(edits, more...)...)
}

func TestParseAcceptsAPack(t *testing.T) {
	r, err := Parse(schema.FS, goodPack(t, "good"))
	if err != nil {
		t.Fatal(err)
	}
	w := r.Types["widget"]
	if w == nil || w.Origin.Pack != "good" || w.Origin.Core() {
		t.Fatalf("widget = %+v", w)
	}
	for n, ty := range r.Types {
		if n != "widget" && !ty.Origin.Core() {
			t.Errorf("%s: origin %v, want the core", n, ty.Origin)
		}
	}
	if r.ByPrefix("wid") != w || r.ByFolder("widget") != w {
		t.Error("the pack's type isn't found by prefix or folder")
	}
	if _, ok := w.Edges["mentions"]; !ok {
		t.Error("the pack's type has no common edge")
	}
	if _, err := Parse(schema.FS, goodPack(t, "good", packEdit{"widget.json", `"$id": "https://github.com/andycondon/loremason/packs/good/schema/widget.json"`, `"$id": "widget.json"`})); err != nil {
		t.Errorf("a relative $id: %v", err)
	}
}

func TestParseRefusesAPack(t *testing.T) {
	const core = "https://github.com/andycondon/loremason/schema/"
	for _, c := range []struct {
		name  string
		pack  Pack
		rule  Rule
		pk    string // the pack's name; "good" when empty
		typ   string // the type the error names
		file  string // the file the error names
		known string // text Error() must hold
	}{
		{name: "core name", pack: goodPack(t, "good", packEdit{"types.yaml", "  widget:", "  task:"}), rule: RuleCoreType, typ: "task"},
		{name: "changes a core type", pack: goodPack(t, "good", packEdit{"types.yaml", "", "types:\n  task:\n    sections: [Intent]\n"}), rule: RuleCoreType, typ: "task"},
		{name: "adds to a core link", pack: goodPack(t, "good", packEdit{"types.yaml", "", "types:\n  task:\n    edges:\n      blocked_by: {to: [widget], propagates: false}\n"}), rule: RuleCoreType, typ: "task"},
		{name: "common edge", pack: goodPack(t, "good", packEdit{"types.yaml", "    edges:\n      part_of:", "    edges:\n      mentions: {to: [any], propagates: false}\n      part_of:"}), rule: RuleCommonEdge, typ: "widget"},
		{name: "settles a core type", pack: goodPack(t, "good", packEdit{"types.yaml", "    edges:\n      part_of:", "    edges:\n      answers: {to: [question], propagates: false, settles: [x]}\n      part_of:"}), rule: RuleSettlesCore, typ: "widget"},
		{name: "document", pack: goodPack(t, "good", packEdit{"types.yaml", "    revisable: true", "    revisable: true\n    document: true"}), rule: RuleDocument, typ: "widget"},
		{name: "not YAML", pack: goodPack(t, "good", packEdit{"types.yaml", "", "types: ["}), rule: RuleFormat, file: "types.yaml"},
		{name: "common_edges key", pack: goodPack(t, "good", packEdit{"types.yaml", "types:\n", "common_edges: {}\ntypes:\n"}), rule: RuleFormat, file: "types.yaml"},
		{name: "no types", pack: goodPack(t, "good", packEdit{"types.yaml", "", ""}), rule: RuleFormat, file: "types.yaml"},
		{name: "lacks a prefix", pack: goodPack(t, "good", packEdit{"types.yaml", "    prefix: wid\n", ""}), rule: RuleUndeclared, typ: "widget"},
		{name: "empty sub-record list", pack: goodPack(t, "good", packEdit{"types.yaml", "      elements:\n        type: gizmo", "      elements:\n      xx:\n        type: gizmo"}), rule: RuleUndeclared, typ: "widget"},
		{name: "bad layer", pack: goodPack(t, "good", packEdit{"types.yaml", "layer: committing", "layer: other"}), rule: RuleUndeclared, typ: "widget"},
		{name: "no meaning", pack: goodPack(t, "good", packEdit{"types.yaml", "    meaning: [title, current, accepts, elements, body]\n", ""}), rule: RuleUndeclared, typ: "widget"},
		{name: "bad type name", pack: variant(t, "good", "Chain-X", "wid"), rule: RuleUndeclared, typ: "Chain-X"},
		{name: "type any", pack: variant(t, "good", "any", "wid"), rule: RuleCoreType, typ: "any"},
		{name: "type document", pack: variant(t, "good", "document", "wid"), rule: RuleCoreType, typ: "document"},
		{name: "does not compile", pack: goodPack(t, "good", packEdit{"widget.json", `"type": "object"`, `"type": 5`}), rule: RuleCompile, typ: "widget", file: "widget.json"},
		{name: "not JSON", pack: goodPack(t, "good", packEdit{"widget.json", "", "not json"}), rule: RuleCompile, typ: "widget", file: "widget.json"},
		{name: "no schema", pack: goodPack(t, "good", packEdit{File: "widget.json"}), rule: RuleNoSchema, typ: "widget"},
		{name: "core address", pack: goodPack(t, "good", packEdit{"widget.json", "packs/good/schema/widget.json", "schema/task.json"}), rule: RuleAddress, typ: "widget", file: "widget.json"},
		{name: "foreign address", pack: goodPack(t, "good", packEdit{"widget.json", `"https://github.com/andycondon/loremason/packs/good/schema/widget.json"`, `"https://example.com/w.json"`}), rule: RuleAddress, typ: "widget", file: "widget.json"},
		{name: "nested $id at a core address", pack: goodPack(t, "good", packEdit{"widget.json", `"description": "a list of revisions",`, `"description": "a list of revisions", "$id": "` + core + `common.json",`}), rule: RuleAddress, typ: "widget", file: "widget.json"},
		{name: "stray file", pack: goodPack(t, "good", packEdit{"extra.json", "", "{}"}), rule: RuleStray, file: "extra.json"},
		{name: "fixed where heading, case ignored", pack: goodPack(t, "good", packEdit{"types.yaml", "layer: committing", "layer: committing\n    where: Open questions"}), rule: RuleFixedHeading, typ: "widget"},
		{name: "fixed where heading", pack: goodPack(t, "good", packEdit{"types.yaml", "layer: committing", "layer: committing\n    where: next up"}), rule: RuleFixedHeading, typ: "widget"},
		{name: "a check every type passes", pack: goodPack(t, "good", packEdit{"types.yaml", "shown: [current]", "shown: [gone]"}), rule: RuleTypeCheck, typ: "widget", file: "types.yaml", known: "shows `gone`"},
		{name: "pack name", pack: goodPack(t, "Good"), rule: RuleName, pk: "Good"},
	} {
		_, err := Parse(schema.FS, c.pack)
		var se *SchemaError
		if !errors.As(err, &se) {
			t.Errorf("%s: %v, want a *SchemaError", c.name, err)
			continue
		}
		pk := c.pk
		if pk == "" {
			pk = "good"
		}
		if se.Rule != c.rule || se.Origin.Pack != pk || se.Type != c.typ || se.File != c.file {
			t.Errorf("%s: rule %d pack %q type %q file %q, want %d %q %q %q (%v)", c.name, se.Rule, se.Origin.Pack, se.Type, se.File, c.rule, pk, c.typ, c.file, err)
		}
		for _, want := range []string{pk, c.typ, c.file, c.known} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q lacks %q", c.name, err, want)
			}
		}
		if strings.Contains(err.Error(), "types.yaml: ") && se.Rule == RuleTypeCheck {
			t.Errorf("%s: %q keeps the types.yaml prefix", c.name, err)
		}
	}
	good := goodPack(t, "good")
	_, err := Parse(schema.FS, good, good)
	var se *SchemaError
	if !errors.As(err, &se) || se.Rule != RuleName || se.Origin.Pack != "good" || !strings.Contains(err.Error(), "twice") {
		t.Errorf("the same pack twice: %v", err)
	}
}

func TestParseRefusesAPackThatClashesWithTheCore(t *testing.T) {
	for _, c := range []struct {
		name  string
		pack  Pack
		kind  ClashKind
		value string
		first string
	}{
		{"prefix", goodPack(t, "good", packEdit{"types.yaml", "prefix: wid", "prefix: task"}), ClashPrefix, "task", "task"},
		{"folder", variant(t, "good", "design-doc", "wid"), ClashFolder, "design-doc", "design_doc"},
		{"where heading", goodPack(t, "good", packEdit{"types.yaml", "layer: committing", "layer: committing\n    where: bill of materials"}), ClashWhere, "bill of materials", "bom_line"},
	} {
		_, err := Parse(schema.FS, c.pack)
		var cl *Clash
		if !errors.As(err, &cl) {
			t.Errorf("%s: %v, want a *Clash", c.name, err)
			continue
		}
		if cl.Kind != c.kind || cl.Value != c.value || cl.First != (Owner{Origin{}, c.first}) || cl.Second.Origin.Pack != "good" {
			t.Errorf("%s: %+v", c.name, cl)
		}
		for _, want := range []string{"the core", c.first, "pack good", c.value, c.kind.String()} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q lacks %q", c.name, err, want)
			}
		}
	}
}

func TestParseRefusesClashingPacks(t *testing.T) {
	a := goodPack(t, "a")
	for _, c := range []struct {
		name      string
		b         Pack
		a         Pack
		kind      ClashKind
		value     string
		fa, fb    string
		wantTypes string
	}{
		{"name", goodPack(t, "b", packEdit{"types.yaml", "prefix: wid", "prefix: gad"}), a, ClashName, "widget", "widget", "widget", ""},
		{"prefix", variant(t, "b", "gadget", "wid"), a, ClashPrefix, "wid", "widget", "gadget", ""},
		{"folder", variant(t, "b", "x-y", "bbb"), variant(t, "a", "x_y", "aaa"), ClashFolder, "x-y", "x_y", "x-y", ""},
		{"where heading", variant(t, "b", "gadget", "gad", packEdit{"types.yaml", "layer: committing", "layer: committing\n    where: widgets"}),
			goodPack(t, "a", packEdit{"types.yaml", "layer: committing", "layer: committing\n    where: widgets"}), ClashWhere, "widgets", "widget", "gadget", ""},
		{"where heading, case ignored", variant(t, "b", "gadget", "gad", packEdit{"types.yaml", "layer: committing", "layer: committing\n    where: Widgets"}),
			goodPack(t, "a", packEdit{"types.yaml", "layer: committing", "layer: committing\n    where: widgets"}), ClashWhere, "Widgets", "widget", "gadget", ""},
		{"address", variant(t, "b", "gadget", "gad", packEdit{"gadget.json", "packs/b/schema/gadget.json", "packs/a/schema/widget.json"}), a, ClashAddress, PackBaseURL("a") + "widget.json", "widget", "gadget", ""},
	} {
		_, err := Parse(schema.FS, c.a, c.b)
		var cl *Clash
		if !errors.As(err, &cl) {
			t.Errorf("%s: %v, want a *Clash", c.name, err)
			continue
		}
		if cl.Kind != c.kind || cl.Value != c.value || cl.First != (Owner{Origin{"a"}, c.fa}) || cl.Second != (Owner{Origin{"b"}, c.fb}) {
			t.Errorf("%s: %+v", c.name, cl)
		}
		for _, want := range []string{"pack a", "pack b", c.fa, c.fb, c.value} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q lacks %q", c.name, err, want)
			}
		}
	}
}

func TestPackBaseURL(t *testing.T) {
	if got, want := PackBaseURL("sparky"), "https://github.com/andycondon/loremason/packs/sparky/schema/"; got != want {
		t.Errorf("PackBaseURL = %q, want %q", got, want)
	}
}

func TestParseNamelessPack(t *testing.T) {
	_, err := Parse(schema.FS, Pack{})
	var se *SchemaError
	if err == nil || !errors.As(err, &se) || se.Rule != RuleName || !strings.HasPrefix(err.Error(), `pack "":`) {
		t.Errorf("got %v, want a RuleName SchemaError starting pack \"\":", err)
	}
}

func TestSchemaIDs(t *testing.T) {
	for _, c := range []struct {
		name, in, top string
		nested        []string
		bad           bool
	}{
		{name: "top", in: `{"$id": "a", "x": 1}`, top: "a"},
		{name: "nested", in: `{"$id": "a", "$defs": {"b": {"$id": "b"}}, "l": [{"$id": "c"}]}`, top: "a", nested: []string{"b", "c"}},
		{name: "property named $id", in: `{"properties": {"$id": {"type": "string"}}}`},
		{name: "enum value", in: `{"enum": [{"$id": 5}]}`},
		{name: "default value", in: `{"default": {"$id": "x"}}`},
		{name: "dependentRequired name", in: `{"dependentRequired": {"$id": ["a"]}}`},
		{name: "none", in: `{"x": {"y": [1, null]}}`},
		{name: "non-string", in: `{"$id": 5}`, bad: true},
		{name: "bad JSON", in: `{"$id": `, bad: true},
		{name: "trailing", in: `{} {}`, bad: true},
	} {
		top, nested, err := schemaIDs([]byte(c.in))
		if (err != nil) != c.bad || top != c.top || !slices.Equal(nested, c.nested) {
			t.Errorf("%s: %q %v %v", c.name, top, nested, err)
		}
	}
}

func TestHash(t *testing.T) {
	hashOf := func(packs ...Pack) string {
		t.Helper()
		r, err := Parse(schema.FS, packs...)
		if err != nil {
			t.Fatal(err)
		}
		return r.Hash()
	}
	h := sha256.New()
	err := fs.WalkDir(schema.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(schema.FS, p)
		fmt.Fprintf(h, "%s\t%d\n", p, len(data))
		h.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	core := hashOf()
	if want := hex.EncodeToString(h.Sum(nil)); core != want {
		t.Errorf("core-only hash %s, want %s", core, want)
	}
	with := hashOf(goodPack(t, "good"))
	if with == core {
		t.Error("adding a pack leaves the hash as it was")
	}
	if again := hashOf(goodPack(t, "good")); again != with {
		t.Error("the same files hash differently")
	}
	if edited := hashOf(goodPack(t, "good", packEdit{"widget.json", `"additionalProperties": false,
  "$defs"`, `"additionalProperties": false,

  "$defs"`})); edited == with {
		t.Error("a changed byte in the pack's schema leaves the hash as it was")
	}
}
