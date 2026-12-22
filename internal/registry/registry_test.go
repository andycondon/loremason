package registry

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/schema"
)

// The tests follow registry.go: edges, types, the registry's lookups,
// loading types.yaml and the schemas, then dates.

// typ returns a type by name, or fails.
func typ(t *testing.T, name string) *Type {
	t.Helper()
	typ, err := coreTypes(t).Find(name)
	if err != nil {
		t.Fatal(err)
	}
	return typ
}

// ---- Edge ----

func TestEdgeShouldPin(t *testing.T) {
	task, evidence := typ(t, "task"), typ(t, "evidence")
	for _, c := range []struct {
		edge   Edge
		target string
		want   bool
	}{
		{task.Edges["relies_on"], "belief", true},    // propagates
		{task.Edges["part_of"], "initiative", false}, // doesn't propagate
		{task.Edges["mentions"], "belief", false},    // never
		{evidence.Edges["from"], "finding", true},    // pinned, though it doesn't propagate
		{evidence.Edges["from"], "artifact", false},  // artifacts have no revisions
	} {
		if got := c.edge.ShouldPin(&typ(t, c.target).Kind); got != c.want {
			t.Errorf("%+v to %s: got %v", c.edge, c.target, got)
		}
	}
}

func TestEdgeAllows(t *testing.T) {
	answers := typ(t, "belief").Edges["answers"]
	if !answers.Allows(&typ(t, "question").Kind) || answers.Allows(&typ(t, "task").Kind) {
		t.Error("answers points at questions only")
	}
	mentions := typ(t, "belief").Edges["mentions"]
	if !mentions.Allows(&typ(t, "task").Kind) || !mentions.Allows(&typ(t, "belief").Subrecords["support"].Kind) {
		t.Error("mentions points at any kind")
	}
}

// ---- Type ----

func TestTypeFolder(t *testing.T) {
	if typ(t, "bom_line").Folder() != "bom-line" || typ(t, "belief").Folder() != "belief" {
		t.Error("a folder is the type's name in kebab case")
	}
}

func TestTypeMeaning(t *testing.T) {
	for _, c := range []struct {
		name   string
		fields []string
		body   bool
	}{
		{"belief", []string{"claim"}, false},
		{"finding", []string{"title"}, true},
		{"evidence", nil, true},
	} {
		typ := typ(t, c.name)
		if !slices.Equal(typ.MeaningFields(), c.fields) || typ.BodyIsMeaning() != c.body {
			t.Errorf("%s: fields %v, body %v", c.name, typ.MeaningFields(), typ.BodyIsMeaning())
		}
	}
}

func TestTypeFallen(t *testing.T) {
	belief := typ(t, "belief")
	for status, want := range map[string]bool{"incorrect": true, "insufficient": true, "held": false, "withdrawn": false, "": false} {
		if belief.IsFallen(status) != want {
			t.Errorf("IsFallen(%q) = %v", status, !want)
		}
	}
	if typ(t, "task").IsFallen("rejected") {
		t.Error("a type with no fallen statuses has none fall")
	}
}

func TestTypeCheckFallen(t *testing.T) {
	belief, task := *typ(t, "belief"), *typ(t, "task")
	if err := belief.checkStatuses(); err != nil {
		t.Errorf("belief's own fallen statuses: %v", err)
	}
	belief.Fallen = []string{"incorrect", "gone"}
	if err := belief.checkStatuses(); err == nil || !strings.Contains(err.Error(), "`gone`") {
		t.Errorf("a status the schema lacks: %v", err)
	}
	task.Fallen = []string{"rejected"} // task's status comes from a shared definition
	task.Closed = nil
	if err := task.checkStatuses(); err != nil {
		t.Errorf("a status through a $ref: %v", err)
	}
	task.Closed = []string{"rejected"}
	if err := task.checkStatuses(); err == nil || !strings.Contains(err.Error(), "both fallen and closed") {
		t.Errorf("a status both fallen and closed: %v", err)
	}
	task.Closed = nil
	task.Fallen = []string{"held"}
	if err := task.checkStatuses(); err == nil {
		t.Error("held isn't a task status")
	}
	finding := *typ(t, "finding") // no status at all
	finding.Fallen = []string{"incorrect"}
	if err := finding.checkStatuses(); err == nil {
		t.Error("a type with no status can't have a fallen one")
	}
}

func TestTypeClosed(t *testing.T) {
	task := typ(t, "task")
	for status, want := range map[string]bool{"rejected": true, "deprecated": true, "superseded": true, "accepted": false, "": false} {
		if task.IsClosed(status) != want {
			t.Errorf("IsClosed(%q) = %v", status, !want)
		}
	}
	if !typ(t, "belief").IsClosed("withdrawn") || typ(t, "belief").IsClosed("incorrect") {
		t.Error("a belief is closed once withdrawn, not when incorrect")
	}
	if typ(t, "step").IsClosed("rejected") {
		t.Error("a type with no closed statuses has none closed")
	}
}

func TestTypeSections(t *testing.T) {
	if got := typ(t, "task").Sections; !slices.Equal(got, []string{"Intent", "Value", "Scope", "Acceptance criteria"}) {
		t.Errorf("task sections = %v", got)
	}
	if got := typ(t, "finding").Sections; len(got) != 0 {
		t.Errorf("finding sections = %v", got)
	}
}

// A within or target_status that the type or its targets don't allow is refused.
func TestRegistryRefusesBadConstraints(t *testing.T) {
	r := coreTypes(t)
	task := *r.Types["task"]
	task.Edges = maps.Clone(task.Edges)
	e := task.Edges["implements"]
	e.Within = "nope"
	task.Edges["implements"] = e
	if err := r.checkConstraints(&task); err == nil || !strings.Contains(err.Error(), "within `nope`") {
		t.Errorf("within naming an unknown edge: %v", err)
	}
	e.Within = ""
	e.TargetStatus = []string{"gone"}
	task.Edges["implements"] = e
	if err := r.checkConstraints(&task); err == nil || !strings.Contains(err.Error(), "`gone`") {
		t.Errorf("target_status with an unknown status: %v", err)
	}
	e.TargetStatus = []string{"accepted"}
	task.Edges["implements"] = e
	if err := r.checkConstraints(&task); err != nil {
		t.Errorf("a known status: %v", err)
	}
	dec := *r.Types["decision"]
	dec.Edges = maps.Clone(dec.Edges)
	c := dec.Edges["chooses"]
	c.To = []string{"question"}
	dec.Edges["chooses"] = c
	if err := r.checkConstraints(&dec); err == nil || !strings.Contains(err.Error(), "must be a sub-record type, not `question`") {
		t.Errorf("within an edge whose target isn't a sub-record type: %v", err)
	}
}

func TestTypeCheckClosed(t *testing.T) {
	task := *typ(t, "task")
	if err := task.checkStatuses(); err != nil {
		t.Errorf("task's own closed statuses: %v", err)
	}
	task.Closed = []string{"rejected", "gone"}
	want := "types.yaml: task lists `gone` as closed, but its schema has no such status"
	if err := task.checkStatuses(); err == nil || err.Error() != want {
		t.Errorf("a closed status the schema lacks: %v", err)
	}
}

func TestTypeCheckEdgeStatuses(t *testing.T) {
	// withEdge returns a copy of a type whose answers edge is changed by set.
	withEdge := func(name string, set func(*Edge)) *Type {
		c := *typ(t, name)
		c.Edges = map[string]Edge{}
		for k, e := range typ(t, name).Edges {
			c.Edges[k] = e
		}
		e := c.Edges["answers"]
		set(&e)
		c.Edges["answers"] = e
		return &c
	}
	for _, name := range []string{"decision", "belief"} {
		if err := typ(t, name).checkStatuses(); err != nil {
			t.Errorf("%s's own settles and pending statuses: %v", name, err)
		}
	}
	for _, c := range []struct{ key, want string }{
		{"settles", "types.yaml: the answers edge of decision lists `gone` as settles, but its schema has no such status"},
		{"pending", "types.yaml: the answers edge of decision lists `gone` as pending, but its schema has no such status"},
	} {
		d := withEdge("decision", func(e *Edge) {
			if c.key == "settles" {
				e.Settles = []string{"accepted", "gone"}
			} else {
				e.Pending = []string{"gone"}
			}
		})
		if err := d.checkStatuses(); err == nil || err.Error() != c.want {
			t.Errorf("an unknown status in %s: %v", c.key, err)
		}
	}
	// The statuses are the source's: held is a belief's, not a decision's.
	if err := withEdge("decision", func(e *Edge) { e.Settles = []string{"held"} }).checkStatuses(); err == nil {
		t.Error("held isn't a decision status")
	}
	if err := withEdge("belief", func(e *Edge) { e.Settles = []string{"accepted"} }).checkStatuses(); err == nil {
		t.Error("accepted isn't a belief status")
	}
}

func TestTypeEdgeSettlesAndPending(t *testing.T) {
	dec, bel := typ(t, "decision").Edges["answers"], typ(t, "belief").Edges["answers"]
	if !slices.Equal(dec.Settles, []string{"accepted"}) || !slices.Equal(dec.Pending, []string{"proposed", "leaning"}) {
		t.Errorf("a decision's answers: settles %v, pending %v", dec.Settles, dec.Pending)
	}
	if !slices.Equal(bel.Settles, []string{"held"}) || len(bel.Pending) != 0 {
		t.Errorf("a belief's answers: settles %v, pending %v", bel.Settles, bel.Pending)
	}
}

func TestTypeDefault(t *testing.T) {
	task := typ(t, "task")
	for _, c := range []struct {
		typ   *Type
		field string
		want  string
	}{
		{task, "progress", "todo"},
		{task, "status", ""},  // a field with no default
		{task, "nothing", ""}, // no such field
		{typ(t, "belief"), "progress", ""},
	} {
		if got := c.typ.Default(c.field); got != c.want {
			t.Errorf("%s Default(%q) = %q, want %q", c.typ.Name, c.field, got, c.want)
		}
	}
}

func TestTypeValidate(t *testing.T) {
	belief := typ(t, "belief")
	fields := func(created string) map[string]any {
		return map[string]any{"id": "bel_7k3m9q", "title": "T", "claim": "C", "status": "held", "asserted_by": "agent", "created": created}
	}
	if err := belief.Validate(fields("2024-02-29")); err != nil {
		t.Errorf("a valid belief: %v", err)
	}
	if err := belief.Validate(fields("2026-02-29")); err == nil || !strings.Contains(err.Error(), "no such day") {
		t.Errorf("29 February 2026: %v", err)
	}
	missing := fields("2026-11-22")
	delete(missing, "claim")
	if err := belief.Validate(missing); err == nil {
		t.Error("a belief needs a claim")
	}
}

// ---- Registry: finding a type ----

func TestRegistryFind(t *testing.T) {
	r := coreTypes(t)
	for _, name := range []string{"bom_line", "bom-line"} {
		if typ, err := r.Find(name); err != nil || typ.Name != "bom_line" {
			t.Errorf("Find(%q) = %v, %v", name, typ, err)
		}
	}
	for name, want := range map[string]string{
		"beleif":     "did you mean `belief`?",
		"xyzzyplugh": "the types are activity, actor,",
	} {
		if _, err := r.Find(name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Find(%q): %v", name, err)
		}
	}
}

func TestRegistryTypeOfID(t *testing.T) {
	r := coreTypes(t)
	for s, want := range map[string]string{
		"bel_7k3m9q":  "belief",
		"actv_7k3m9q": "activity",
		"zzz_7k3m9q":  "", // no type has the prefix
		"bel":         "", // not an ID
		"bel_7K3M9Q":  "",
	} {
		got := ""
		if typ := r.TypeOfID(s); typ != nil {
			got = typ.Name
		}
		if got != want {
			t.Errorf("TypeOfID(%q) = %q, want %q", s, got, want)
		}
	}
}

func TestRegistryByPrefixAndByFolder(t *testing.T) {
	r := coreTypes(t)
	if r.ByPrefix("bom") != typ(t, "bom_line") || r.ByPrefix("zzz") != nil {
		t.Error("ByPrefix")
	}
	if r.ByFolder("bom-line") != typ(t, "bom_line") || r.ByFolder("bom_line") != nil {
		t.Error("ByFolder takes the folder's name, not the type's")
	}
}

func TestRegistryFoldersAndNames(t *testing.T) {
	r := coreTypes(t)
	folders, names := r.Folders(), r.Names()
	if len(folders) != len(r.Types) || len(names) != len(r.Types) || !slices.IsSorted(folders) || !slices.IsSorted(names) {
		t.Fatalf("folders %v, names %v", folders, names)
	}
	if !slices.Contains(folders, "bom-line") || !slices.Contains(names, "bom_line") {
		t.Error("folders are in kebab case, names as types.yaml has them")
	}
}

// ---- Registry: a type's former folder and prefixes ----

// withFormerly is the shipped schemas with finding declaring formerly.
func withFormerly(t *testing.T, formerly string) fstest.MapFS {
	t.Helper()
	const finding = "  finding:\n    prefix: fnd\n"
	return shippedWith(t, finding, finding+"    "+formerly+"\n")
}

// formerFinding is the core's types with finding once kept in graph/digest/
// with the prefix dg.
func formerFinding(t *testing.T) *Registry {
	t.Helper()
	r, err := Parse(withFormerly(t, "formerly: {folder: digest, prefixes: [dg]}"))
	require.NoError(t, err)
	return r
}

func TestFormerNameIsNoType(t *testing.T) {
	r := formerFinding(t)
	for _, name := range []string{"digest", "dg"} {
		if typ, err := r.Find(name); err == nil || !strings.Contains(err.Error(), "unknown record type `"+name+"`") {
			t.Errorf("Find(%q) = %v, %v; want no type", name, typ, err)
		}
	}
	if r.ByFolder("digest") != nil || slices.Contains(r.Folders(), "digest") {
		t.Error("a former folder is no type's folder")
	}
}

func TestFormerFolderAndPrefixes(t *testing.T) {
	r := formerFinding(t)
	finding := r.Types["finding"]
	if finding.Formerly == nil || finding.Formerly.Folder != "digest" || !slices.Equal(finding.Formerly.Prefixes, []string{"dg"}) {
		t.Fatalf("Formerly = %+v", finding.Formerly)
	}
	if r.FormerFolder("digest") != finding || r.FormerFolder("finding") != nil || r.FormerFolder("task") != nil {
		t.Error("FormerFolder knows only former folders")
	}
	if r.ByPrefix("dg") != finding || r.TypeOfID("dg_c5r1tw") != finding || r.TypeOfID("fnd_c5r1tw") != finding {
		t.Error("a former prefix names the type, as its own does")
	}
}

func TestFormerClashes(t *testing.T) {
	formerly := func(f string) packEdit {
		return packEdit{"types.yaml", "layer: committing", "layer: committing\n    formerly: " + f}
	}
	for _, c := range []struct {
		name   string
		core   string // finding's formerly, when not digest and dg
		packs  []Pack
		kind   ClashKind
		value  string
		first  Owner
		second Owner
	}{
		{"former prefix, a core type's", "formerly: {folder: digest, prefixes: [task]}", nil,
			ClashPrefix, "task", Owner{Type: "task"}, Owner{Type: "finding"}},
		{"former prefix, its own", "formerly: {folder: digest, prefixes: [fnd]}", nil,
			ClashPrefix, "fnd", Owner{Type: "finding"}, Owner{Type: "finding"}},
		{"former folder, a core type's", "formerly: {folder: task, prefixes: [dg]}", nil,
			ClashFolder, "task", Owner{Type: "task"}, Owner{Type: "finding"}},
		{"a pack's prefix, a core former", "", []Pack{goodPack(t, "good", packEdit{"types.yaml", "prefix: wid", "prefix: dg"})},
			ClashPrefix, "dg", Owner{Type: "finding"}, Owner{Origin{"good"}, "widget"}},
		{"a pack's folder, a core former", "", []Pack{variant(t, "good", "digest", "wid")},
			ClashFolder, "digest", Owner{Type: "finding"}, Owner{Origin{"good"}, "digest"}},
		{"a pack's former prefix, a core type's", "", []Pack{goodPack(t, "good", formerly("{prefixes: [task]}"))},
			ClashPrefix, "task", Owner{Type: "task"}, Owner{Origin{"good"}, "widget"}},
		{"a pack's former folder, a core former", "", []Pack{goodPack(t, "good", formerly("{folder: digest}"))},
			ClashFolder, "digest", Owner{Type: "finding"}, Owner{Origin{"good"}, "widget"}},
		{"a pack's former folder, a core type's", "", []Pack{goodPack(t, "good", formerly("{folder: task}"))},
			ClashFolder, "task", Owner{Type: "task"}, Owner{Origin{"good"}, "widget"}},
		{"a pack's former, another pack's", "", []Pack{
			goodPack(t, "a", formerly("{folder: old-widget, prefixes: [ow]}")),
			variant(t, "b", "gadget", "gad", formerly("{prefixes: [ow]}")),
		}, ClashPrefix, "ow", Owner{Origin{"a"}, "widget"}, Owner{Origin{"b"}, "gadget"}},
		{"a pack's folder, another pack's former", "", []Pack{
			goodPack(t, "a", formerly("{folder: gadget}")),
			variant(t, "b", "gadget", "gad"),
		}, ClashFolder, "gadget", Owner{Origin{"a"}, "widget"}, Owner{Origin{"b"}, "gadget"}},
	} {
		if c.core == "" {
			c.core = "formerly: {folder: digest, prefixes: [dg]}"
		}
		_, err := Parse(withFormerly(t, c.core), c.packs...)
		var cl *Clash
		if !errors.As(err, &cl) {
			t.Errorf("%s: %v, want a *Clash", c.name, err)
			continue
		}
		if cl.Kind != c.kind || cl.Value != c.value || cl.First != c.first || cl.Second != c.second {
			t.Errorf("%s: %+v", c.name, cl)
		}
	}
}

func TestFormerMustNameAFolderOrPrefix(t *testing.T) {
	for formerly, want := range map[string]string{
		"formerly: {}":                               "names no folder and no prefix",
		"formerly: {folder: Old/digest}":             "isn't a folder name",
		"formerly: {folder: digest, prefixes: [M_]}": "isn't an ID prefix",
	} {
		_, err := Parse(withFormerly(t, formerly))
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "finding") {
			t.Errorf("%s: %v, want one naming finding and %q", formerly, err, want)
		}
	}
	_, err := Parse(schema.FS, goodPack(t, "good", packEdit{"types.yaml", "prefix: wid", "prefix: wid\n    formerly: {}"}))
	var se *SchemaError
	if !errors.As(err, &se) || se.Rule != RuleTypeCheck || se.Type != "widget" {
		t.Errorf("a pack's empty formerly: %v", err)
	}
}

func TestRegistrySubschemaAt(t *testing.T) {
	r := coreTypes(t)
	if r.SubschemaAt(schema.BaseURL+"common.json#/$defs/ref") == nil {
		t.Error("a schema that exists")
	}
	if r.SubschemaAt(schema.BaseURL+"common.json#/$defs/nothing") != nil {
		t.Error("a schema that doesn't")
	}
}

// ---- Loading types.yaml and the schemas ----

// The core's types and schemas agree.
func TestCoreTypesLint(t *testing.T) {
	r := coreTypes(t)
	for _, err := range r.lint(r.Names()) {
		t.Error(err)
	}
}

// ---- Dates ----

func TestCalendarDate(t *testing.T) {
	for v, ok := range map[any]bool{
		"2026-11-22":           true,
		"2024-02-29":           true,
		"2026-02-29":           false,
		"2026-02-30T10:00:00Z": false,
		"2026-11-22T24:00Z":    false,
		"2026-11-22T25:00Z":    false,
		"2026-11-22T10:00:60Z": false,
		"2026-11-22 10:00 Z":   true,
		"2026-11-22t10:00:00z": true,
		"22 November":          true, // not a date: the pattern's to reject
		42:                     true,
	} {
		if err := calendarDate(v); (err == nil) != ok {
			t.Errorf("calendarDate(%v): %v", v, err)
		}
	}
}

// ---- Documents ----

var documentTypes = []string{"finding", "idea", "prd", "plan"}

func TestEdgeAllowsDocument(t *testing.T) {
	from := typ(t, "evidence").Edges["from"]
	for _, name := range documentTypes {
		if !from.Allows(&typ(t, name).Kind) {
			t.Errorf("evidence can't come from %s", name)
		}
	}
	for _, name := range []string{"actor", "artifact"} {
		if !from.Allows(&typ(t, name).Kind) {
			t.Errorf("evidence can't come from %s", name)
		}
	}
	for _, name := range []string{"decision", "task", "belief"} {
		if from.Allows(&typ(t, name).Kind) {
			t.Errorf("evidence can come from %s, which isn't a document", name)
		}
	}
}

func TestCheckDocumentPassesForTheDocumentTypes(t *testing.T) {
	for _, name := range documentTypes {
		typ := typ(t, name)
		if !typ.Document {
			t.Errorf("%s isn't marked a document", name)
		}
		if err := typ.checkDocument(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if typ(t, "task").Document || typ(t, "decision").Document {
		t.Error("only finding, idea, PRD and plan are documents")
	}
}

func TestCheckDocumentFindsABrokenShape(t *testing.T) {
	// A copy of plan, broken one way at a time.
	broken := func(change func(*Type)) error {
		d := *typ(t, "plan")
		d.Edges = maps.Clone(d.Edges)
		d.Meaning = slices.Clone(d.Meaning)
		change(&d)
		return d.checkDocument()
	}
	for _, c := range []struct {
		name   string
		change func(*Type)
		want   string
	}{
		{"a missing edge", func(d *Type) { delete(d.Edges, "generated_by") }, "generated_by edge to activity"},
		{"an edge to the wrong type", func(d *Type) { d.Edges["attributed_to"] = Edge{To: []string{"artifact"}} }, "attributed_to edge to actor"},
		{"a missing schema field", func(d *Type) { d.Schema = typ(t, "decision").Schema }, "schema must have a generated_by field"},
		{"no body in meaning", func(d *Type) { d.Meaning = []string{"title"} }, "title and body"},
		{"not revisable", func(d *Type) { d.Revisable = false }, "revisable"},
		{"revisions kept inline", func(d *Type) { d.RevisionsInline = true }, "left to git"},
	} {
		err := broken(c.change)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "plan") {
			t.Errorf("%s: got %v, want one naming plan and %q", c.name, err, c.want)
		}
	}
}

func TestTypeLoadTemplate(t *testing.T) {
	good := &Type{Kind: Kind{Name: "x"}, TemplateText: "a: {title}\nb: held\nc: []\nd: {now}\n"}
	if err := good.loadTemplate(); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range good.Template {
		got = append(got, f.Name+"="+string(f.Placeholder))
	}
	if strings.Join(got, " ") != "a=title b= c= d=now" {
		t.Errorf("fields = %v", got)
	}
	empty := &Type{Kind: Kind{Name: "x"}}
	if err := empty.loadTemplate(); err != nil || len(empty.Template) != 0 {
		t.Errorf("empty: %v, %v", empty.Template, err)
	}
	for name, c := range map[string]struct{ text, phrase string }{
		"a repeated key":           {"a: 1\na: 2\n", "appears twice"},
		"a list":                   {"- a\n", "must be a list"},
		"an unknown placeholder":   {"a: {foo}\n", "isn't a placeholder"},
		"a placeholder in text":    {"a: \"about {title}\"\n", "inside"},
		"a placeholder in a list":  {"a: [\"{now}\"]\n", "inside"},
		"a nested placeholder map": {"a: [{title}]\n", "inside"},
		"a nested unknown":         {"a: [{foo}]\n", "inside"},
		"placeholders as map keys": {"a: {title, now}\n", "inside"},
		"a fixed title":            {"title: fixed\n", "writes itself"},
		"a created":                {"created: x\n", "writes itself"},
	} {
		err := (&Type{Kind: Kind{Name: "x"}, TemplateText: c.text}).loadTemplate()
		if err == nil || !strings.Contains(err.Error(), " x") || !strings.Contains(err.Error(), c.phrase) {
			t.Errorf("%s: got %v, want an error naming x and containing %q", name, err, c.phrase)
		}
	}
}

func TestEveryTemplateLoads(t *testing.T) {
	var got []string
	for _, f := range typ(t, "initiative").Template {
		got = append(got, f.Name+"="+string(f.Placeholder))
	}
	if strings.Join(got, " ") != "slug=slug status= purpose= goals= involves=" {
		t.Errorf("initiative fields = %v", got)
	}
	for _, name := range []string{"finding", "step"} {
		if n := len(typ(t, name).Template); n != 0 {
			t.Errorf("%s has %d template fields, want none", name, n)
		}
	}
}

func TestTypeReadyAndOptionalSections(t *testing.T) {
	task := typ(t, "task")
	if !slices.Equal(task.ReadySections, []string{"Intent", "Acceptance criteria"}) || !slices.Equal(task.OptionalSections, []string{"Notes"}) {
		t.Errorf("task ready %v, optional %v", task.ReadySections, task.OptionalSections)
	}
	if err := task.checkSections(); err != nil {
		t.Errorf("task's own sections: %v", err)
	}
	for _, c := range []struct {
		name            string
		ready, optional []string
		want            string
	}{
		{"ready not a section", []string{"Intent", "Gone"}, []string{"Notes"}, "types.yaml: task lists `Gone` as a ready section, but it isn't one of its sections"},
		{"ready differs only in case", []string{"intent"}, nil, ""},
		{"ready twice", []string{"Intent", "intent"}, nil, "types.yaml: task lists `intent` twice in ready_sections"},
		{"optional twice", nil, []string{"Notes", "Notes"}, "types.yaml: task lists `Notes` twice in optional_sections"},
		{"both ready and optional", []string{"Intent"}, []string{"INTENT"}, "types.yaml: task lists `Intent` as both ready and optional; a section is one or the other"},
	} {
		c2 := *task
		c2.ReadySections, c2.OptionalSections = c.ready, c.optional
		err := c2.checkSections()
		if c.want == "" && err != nil || c.want != "" && (err == nil || err.Error() != c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

func TestTypeBehaviourKeys(t *testing.T) {
	task := typ(t, "task")
	if task.Progress == nil || task.Progress.Field != "progress" || !slices.Equal(task.Progress.Done, []string{"done"}) || task.TrackedBy != "tracked_in" {
		t.Errorf("task progress %+v, tracked_by %q", task.Progress, task.TrackedBy)
	}
	if task.OldAckField != "issue_fp" {
		t.Errorf("task old_ack_field %q", task.OldAckField)
	}
	if a := typ(t, "artifact"); a.AckField != "acked_fp" || a.AckViaField != "acked_via" {
		t.Errorf("artifact ack_field %q, ack_via_field %q", a.AckField, a.AckViaField)
	}
	if !typ(t, "part").Edges["datasheets"].Watches {
		t.Error("part.datasheets doesn't watch")
	}
	if got := typ(t, "question").DropField; got != "dropped" {
		t.Errorf("question drop_field %q", got)
	}
	for _, name := range []string{"finding", "evidence", "task"} {
		if !typ(t, name).SessionAttached {
			t.Errorf("%s isn't session attached", name)
		}
	}
	for _, name := range []string{"requirement", "task"} {
		if r := typ(t, name).OutdatedLinks; r == nil || r.Edge != "mentions" || r.To != "decision" || !slices.Equal(r.Status, []string{"superseded"}) {
			t.Errorf("%s outdated_links %+v", name, r)
		}
	}
	if got := typ(t, "task").RequiresLink; got == nil || *got != (RequiresLink{Edge: "implements", ScopeHas: "prd"}) {
		t.Errorf("task requires_link %+v", got)
	}
	for _, name := range []string{"task", "question"} {
		if err := typ(t, name).checkBehaviour(); err != nil {
			t.Errorf("%s's own keys: %v", name, err)
		}
	}
}

func TestTypeCheckBehaviourRefusals(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*Type)
		want string
	}{
		{"progress field not in schema", func(x *Type) { x.Progress = &ProgressSpec{Field: "gone", Done: []string{"done"}} }, "types.yaml: task has progress field `gone`, but its schema has no such field"},
		{"progress field without enum", func(x *Type) { x.Progress = &ProgressSpec{Field: "part_of", Done: []string{"done"}} }, "types.yaml: task has progress field `part_of`, but its schema lists no values for it"},
		{"done empty", func(x *Type) { x.Progress = &ProgressSpec{Field: "progress"} }, "types.yaml: task has progress with no done values"},
		{"done not in enum", func(x *Type) { x.Progress = &ProgressSpec{Field: "progress", Done: []string{"finished"}} }, "types.yaml: task lists `finished` as a done progress, but its schema doesn't allow it for `progress`"},
		{"done twice", func(x *Type) { x.Progress = &ProgressSpec{Field: "progress", Done: []string{"done", "done"}} }, "types.yaml: task lists `done` twice in progress done"},
		{"drop field not in schema", func(x *Type) { x.DropField = "gone" }, "types.yaml: task has drop_field `gone`, but its schema has no such field"},
		{"tracked_by not an edge", func(x *Type) { x.TrackedBy = "gone" }, "types.yaml: task has tracked_by `gone`, but it isn't one of its edges"},
		{"old_ack_field without tracked_by", func(x *Type) { x.TrackedBy = "" }, "types.yaml: task has old_ack_field `issue_fp`, but no tracked_by"},
		{"old_ack_field not in schema", func(x *Type) { x.OldAckField = "gone" }, "types.yaml: task has old_ack_field `gone`, but its schema has no such field"},
		{"old_ack_field in meaning", func(x *Type) { x.OldAckField = "title" }, "types.yaml: task has old_ack_field `title`, but it is one of its meaning fields"},
		{"ack_field in meaning", func(x *Type) { x.AckField = "title" }, "types.yaml: task has ack_field `title`, but it is one of its meaning fields"},
		{"ack_field not in schema", func(x *Type) { x.AckField = "gone" }, "types.yaml: task has ack_field `gone`, but its schema has no such field"},
		{"ack_via_field is an edge", func(x *Type) { x.AckViaField = "part_of"; x.AckField = "progress" }, "types.yaml: task has ack_via_field `part_of`, but it is one of its edges"},
		{"ack_via_field with neither key", func(x *Type) { x.AckViaField = "progress" }, "types.yaml: task has ack_via_field `progress`, but neither held_file nor ack_field"},
	} {
		c2 := *typ(t, "task")
		c.set(&c2)
		if err := c2.checkBehaviour(); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

func TestTypeCheckStatusSetRefusals(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*Type)
		want string
	}{
		{"not in schema", func(x *Type) { x.StatusSetField = "gone" }, "types.yaml: task has status_set_field `gone`, but its schema has no such field"},
		{"not an object", func(x *Type) { x.StatusSetField = "revisions" }, "types.yaml: task has status_set_field `revisions`, but it isn't an object in its schema"},
		{"extra", func(x *Type) { x.StatusSetField = "extra" }, "types.yaml: task has status_set_field `extra`, which holds unchecked fields"},
		{"in meaning", func(x *Type) { x.Meaning = append(slices.Clone(x.Meaning), "status_set") }, "types.yaml: task has status_set_field `status_set`, but it is one of its meaning fields"},
		{"no statuses", func(x *Type) { x.StatusField = "title" }, "types.yaml: task has status_set_field `status_set`, but its schema lists no statuses"},
	} {
		c2 := *typ(t, "task")
		c2.StatusSetField = "status_set"
		c.set(&c2)
		if err := c2.checkStatusSet(); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	c := *typ(t, "task")
	c.StatusSetField = ""
	if err := c.checkStatusSet(); err != nil {
		t.Errorf("no status_set_field: %v", err)
	}
}

func TestTypeCheckSessionAttachedRefusals(t *testing.T) {
	noEdge := "types.yaml: task is session_attached, so it must have a generated_by edge to activity"
	for _, c := range []struct {
		name string
		set  func(*Type)
		want string
	}{
		{"edge deleted", func(x *Type) { x.Edges = maps.Clone(x.Edges); delete(x.Edges, "generated_by") }, noEdge},
		{"edge to artifact", func(x *Type) {
			x.Edges = maps.Clone(x.Edges)
			x.Edges["generated_by"] = Edge{To: []string{"artifact"}}
		}, noEdge},
		{"no single-link field", func(x *Type) { x.Kind.schema = typ(t, "decision").Kind.schema }, "types.yaml: task is session_attached, so its schema must have a generated_by field that takes one link"},
	} {
		c2 := *typ(t, "task")
		c.set(&c2)
		if err := c2.checkSessionAttached(); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	for _, name := range coreTypes(t).SessionAttached() {
		if err := typ(t, name).checkSessionAttached(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestStatusSetTypes(t *testing.T) {
	r := &Registry{Types: map[string]*Type{
		"zeta":  {Name: "zeta", StatusSetField: "status_set"},
		"mid":   {Name: "mid"},
		"alpha": {Name: "alpha", StatusSetField: "status_set"},
	}}
	if got := r.StatusSetTypes(); !slices.Equal(got, []string{"alpha", "zeta"}) {
		t.Errorf("StatusSetTypes = %v", got)
	}
	if got := coreTypes(t).StatusSetTypes(); !slices.Equal(got, []string{"decision", "idea", "initiative", "plan", "prd", "requirement", "task"}) {
		t.Errorf("shipped StatusSetTypes = %v", got)
	}
	if got := coreTypes(t).ProgressTypes(); !slices.Equal(got, []string{"task"}) {
		t.Errorf("shipped ProgressTypes = %v", got)
	}
	for _, n := range []string{"task", "decision", "initiative"} {
		if got := typ(t, n).StatusSetField; got != "status_set" {
			t.Errorf("%s StatusSetField = %q", n, got)
		}
		if err := typ(t, n).checkStatusSet(); err != nil {
			t.Errorf("%s's own status_set_field: %v", n, err)
		}
	}
}

func TestTypeOldAckFieldHonoursTheDeclaredName(t *testing.T) {
	c := *typ(t, "task")
	c.OldAckField = "progress"
	if err := c.checkBehaviour(); err != nil {
		t.Errorf("old_ack_field progress: %v", err)
	}
}

func TestRegistryCheckOldAckRefusesTargetsWithoutAckField(t *testing.T) {
	r := coreTypes(t)
	c := *typ(t, "task")
	c.Edges = maps.Clone(c.Edges)
	c.Edges["tracked_in"] = Edge{To: []string{"requirement"}}
	want := "types.yaml: task has old_ack_field `issue_fp`, but its tracked_by edge leads to `requirement`, which declares no ack_field"
	if err := r.checkOldAck(&c); err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
	if err := r.checkOldAck(typ(t, "task")); err != nil {
		t.Errorf("task's own: %v", err)
	}
}

func TestRegistryCheckWatchesRefusals(t *testing.T) {
	r := coreTypes(t)
	if err := r.checkWatches(typ(t, "part")); err != nil {
		t.Fatalf("part's own: %v", err)
	}
	for _, c := range []struct {
		name string
		set  func(*Type)
		want string
	}{
		{"to any", func(x *Type) { x.Edges["datasheets"] = Edge{To: []string{"any"}, Watches: true} }, "types.yaml: the datasheets edge of part watches `any`, but it isn't a type that holds a file or declares ack_field"},
		{"to document", func(x *Type) { x.Edges["datasheets"] = Edge{To: []string{"document"}, Watches: true} }, "types.yaml: the datasheets edge of part watches `document`, but it isn't a type that holds a file or declares ack_field"},
		{"to a type with neither key", func(x *Type) { x.Edges["datasheets"] = Edge{To: []string{"actor"}, Watches: true} }, "types.yaml: the datasheets edge of part watches `actor`, but it isn't a type that holds a file or declares ack_field"},
		{"fixed source", func(x *Type) { x.Fixed = true }, "types.yaml: the datasheets edge of part watches, but part is fixed"},
		{"field in meaning", func(x *Type) { x.Meaning = append(slices.Clone(x.Meaning), "datasheets") }, "types.yaml: the datasheets edge of part watches, but its field is one of the meaning fields"},
	} {
		c2 := *typ(t, "part")
		c2.Edges = maps.Clone(c2.Edges)
		c.set(&c2)
		if err := r.checkWatches(&c2); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

func TestCheckOutdatedLinksRefusals(t *testing.T) {
	r := coreTypes(t)
	for _, name := range []string{"requirement", "task"} {
		if err := r.checkOutdatedLinks(typ(t, name)); err != nil {
			t.Fatalf("%s's own: %v", name, err)
		}
	}
	for _, c := range []struct {
		name string
		rule LinkRule
		want string
	}{
		{"no such edge", LinkRule{Edge: "quotes", To: "decision", Status: []string{"superseded"}}, "types.yaml: task's outdated_links names `quotes`, but task has no such edge"},
		{"not a record type", LinkRule{Edge: "mentions", To: "nothing", Status: []string{"superseded"}}, "types.yaml: task's outdated_links points at `nothing`, which isn't a record type"},
		{"edge doesn't allow it", LinkRule{Edge: "part_of", To: "belief", Status: []string{"withdrawn"}}, "types.yaml: task's outdated_links points at `belief`, which its part_of edge doesn't allow"},
		{"unknown status", LinkRule{Edge: "mentions", To: "decision", Status: []string{"gone"}}, "types.yaml: task's outdated_links lists `gone`, but decision has no such status"},
		{"no status", LinkRule{Edge: "mentions", To: "decision"}, "types.yaml: task's outdated_links lists no status"},
		{"status twice", LinkRule{Edge: "mentions", To: "decision", Status: []string{"superseded", "superseded"}}, "types.yaml: task's outdated_links lists `superseded` twice"},
	} {
		c2 := *typ(t, "task")
		rule := c.rule
		c2.OutdatedLinks = &rule
		if err := r.checkOutdatedLinks(&c2); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

func TestCheckRequiresLinkRefusals(t *testing.T) {
	r := coreTypes(t)
	for _, name := range r.Names() {
		if err := r.checkRequiresLink(r.Types[name]); err != nil {
			t.Fatalf("%s's own: %v", name, err)
		}
	}
	for _, c := range []struct {
		name string
		base string
		rule RequiresLink
		want string
	}{
		{"no such edge", "task", RequiresLink{Edge: "realises", ScopeHas: "prd"}, "types.yaml: task's requires_link names `realises`, but task has no such edge"},
		{"no part_of edge", "finding", RequiresLink{Edge: "mentions", ScopeHas: "prd"}, "types.yaml: finding has a requires_link, so it needs a part_of edge"},
		{"scope_has not a record type", "task", RequiresLink{Edge: "implements", ScopeHas: "spec"}, "types.yaml: task's requires_link names `spec` as scope_has, which isn't a record type"},
		{"scope_has has no part_of", "task", RequiresLink{Edge: "implements", ScopeHas: "actor"}, "types.yaml: task's requires_link names `actor` as scope_has, but actor has no part_of edge, so none is ever a member"},
		{"edge leads to any", "task", RequiresLink{Edge: "blocked_by", ScopeHas: "prd"}, "types.yaml: task's requires_link edge `blocked_by` leads to any type, but only types that can be part_of a `prd` can count, so name them"},
		{"edge leads to a type never under scope_has", "plan", RequiresLink{Edge: "part_of", ScopeHas: "prd"}, "types.yaml: plan's requires_link edge `part_of` leads to `initiative`, which can't be part_of a `prd`, so no link by it can ever count"},
	} {
		c2 := *typ(t, c.base)
		rule := c.rule
		c2.RequiresLink = &rule
		if err := r.checkRequiresLink(&c2); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// TestListDeclarationIsChecked: the shipped prd declares its list, and Parse
// refuses a list naming no record type, an edge the member lacks or whose
// `to` leaves out the declaring type, a field that isn't single text, or no
// heading.
func TestListDeclarationIsChecked(t *testing.T) {
	r := coreTypes(t)
	if got := typ(t, "prd").List; got == nil || *got != (ListSpec{Type: "requirement", Edge: "part_of", Field: "statement", Heading: "Requirements"}) {
		t.Errorf("prd list %+v", got)
	}
	for _, name := range r.Names() {
		if err := r.checkList(r.Types[name]); err != nil {
			t.Fatalf("%s's own: %v", name, err)
		}
	}
	for _, c := range []struct {
		name string
		list ListSpec
		want string
	}{
		{"not a record type", ListSpec{Type: "nothing", Edge: "part_of", Field: "statement", Heading: "Requirements"}, "types.yaml: prd's list names `nothing`, which isn't a record type"},
		{"no such edge", ListSpec{Type: "requirement", Edge: "implements", Field: "statement", Heading: "Requirements"}, "types.yaml: prd's list names the edge `implements`, but requirement has no such edge"},
		{"edge can't lead here", ListSpec{Type: "requirement", Edge: "relies_on", Field: "statement", Heading: "Requirements"}, "types.yaml: prd's list names the edge `relies_on`, but requirement's relies_on edge can't lead to prd"},
		{"no such field", ListSpec{Type: "requirement", Edge: "part_of", Field: "wording", Heading: "Requirements"}, "types.yaml: prd's list names the field `wording`, but it isn't a single text value in requirement's schema"},
		{"a link field", ListSpec{Type: "requirement", Edge: "part_of", Field: "part_of", Heading: "Requirements"}, "types.yaml: prd's list names the field `part_of`, but it isn't a single text value in requirement's schema"},
		{"a list field", ListSpec{Type: "requirement", Edge: "part_of", Field: "revisions", Heading: "Requirements"}, "types.yaml: prd's list names the field `revisions`, but it isn't a single text value in requirement's schema"},
		{"no heading", ListSpec{Type: "requirement", Edge: "part_of", Field: "statement", Heading: " "}, "types.yaml: prd's list has no heading"},
	} {
		c2 := *typ(t, "prd")
		list := c.list
		c2.List = &list
		if err := r.checkList(&c2); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// TestTakenInBy: the shipped idea is taken in by a PRD's draws_on and is the
// registry's one loose type; Parse refuses a taken_in_by naming no record
// type, an edge that type lacks or that can't lead to the declaring type, and
// a second type declaring it, from the core or a pack; with none, Loose says so.
func TestTakenInBy(t *testing.T) {
	r := coreTypes(t)
	if got := typ(t, "idea").TakenInBy; got == nil || *got != (InboundEdge{Type: "prd", Edge: "draws_on"}) {
		t.Errorf("idea taken_in_by %+v", got)
	}
	if lt, ok := r.Loose(); !ok || lt.Name != "idea" {
		t.Errorf("Loose() = %v, %v, want idea", lt, ok)
	}
	for _, name := range r.Names() {
		if err := r.checkInbound(r.Types[name], "taken_in_by", r.Types[name].TakenInBy); err != nil {
			t.Fatalf("%s's own: %v", name, err)
		}
	}
	for _, c := range []struct {
		name string
		by   InboundEdge
		want string
	}{
		{"not a record type", InboundEdge{Type: "nothing", Edge: "draws_on"}, "types.yaml: idea's taken_in_by names `nothing`, which isn't a record type"},
		{"no such edge", InboundEdge{Type: "prd", Edge: "draws"}, "types.yaml: idea's taken_in_by names the edge `draws`, but prd has no such edge"},
		{"edge can't lead here", InboundEdge{Type: "prd", Edge: "part_of"}, "types.yaml: idea's taken_in_by names the edge `part_of`, but prd's part_of edge can't lead to idea"},
		{"another type's edge", InboundEdge{Type: "task", Edge: "draws_on"}, "types.yaml: idea's taken_in_by names the edge `draws_on`, but task has no such edge"},
	} {
		c2 := *typ(t, "idea")
		by := c.by
		c2.TakenInBy = &by
		if err := r.checkInbound(&c2, "taken_in_by", c2.TakenInBy); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}

	t.Run("a second core type", func(t *testing.T) {
		_, err := Parse(shippedWith(t, "    drop_field: dropped\n", "    drop_field: dropped\n    taken_in_by: {type: decision, edge: answers}\n"))
		if want := "types.yaml: idea and question both declare taken_in_by; only one type can"; err == nil || err.Error() != want || errors.As(err, new(*SchemaError)) {
			t.Errorf("%v, want %q", err, want)
		}
	})
	t.Run("a pack's type", func(t *testing.T) {
		_, err := Parse(schema.FS, goodPack(t, "good", packEdit{"types.yaml", "    shown: [current]\n", "    shown: [current]\n    taken_in_by: {type: prd, edge: mentions}\n"}))
		var se *SchemaError
		if !errors.As(err, &se) || se.Rule != RuleTakenInBy || se.Origin.Pack != "good" || se.Type != "widget" ||
			err.Error() != "pack good, types.yaml, type widget: it declares taken_in_by, but idea already does; only one type can" {
			t.Errorf("%v", err)
		}
	})
	t.Run("two packs' types, the later pack refused", func(t *testing.T) {
		core := shippedWith(t, "    taken_in_by: {type: prd, edge: draws_on}\n", "")
		ed := packEdit{"types.yaml", "    shown: [current]\n", "    shown: [current]\n    taken_in_by: {type: task, edge: mentions}\n"}
		// zeta sorts after alpha, so a walk by name alone would blame pack first.
		first := variant(t, "first", "zeta", "zet", ed)
		second := variant(t, "second", "alpha", "alp", ed)
		for _, c := range []struct {
			packs        []Pack
			pack, typ, o string
		}{
			{[]Pack{first, second}, "second", "alpha", "zeta"},
			{[]Pack{second, first}, "first", "zeta", "alpha"},
		} {
			_, err := Parse(core, c.packs...)
			var se *SchemaError
			want := "pack " + c.pack + ", types.yaml, type " + c.typ + ": it declares taken_in_by, but " + c.o + " already does; only one type can"
			if !errors.As(err, &se) || se.Rule != RuleTakenInBy || se.Origin.Pack != c.pack || se.Type != c.typ || err.Error() != want {
				t.Errorf("%v, want %q", err, want)
			}
		}
	})
	t.Run("none declares it", func(t *testing.T) {
		r, err := Parse(shippedWith(t, "    taken_in_by: {type: prd, edge: draws_on}\n", ""))
		if err != nil {
			t.Fatal(err)
		}
		if lt, ok := r.Loose(); ok || lt != nil {
			t.Errorf("Loose() = %v, %v, want nil, false", lt, ok)
		}
	})
}

// TestCodeModelDeclaration: the shipped task's code model is a plan, by
// derived_from, and only the task declares one; Parse refuses a code_model
// naming no record type, an edge that type lacks or that can't lead to the
// declaring type.
func TestCodeModelDeclaration(t *testing.T) {
	r := coreTypes(t)
	if got := typ(t, "task").CodeModel; got == nil || *got != (InboundEdge{Type: "plan", Edge: "derived_from"}) {
		t.Errorf("task code_model %+v", got)
	}
	for _, name := range r.Names() {
		if err := r.checkInbound(r.Types[name], "code_model", r.Types[name].CodeModel); err != nil {
			t.Fatalf("%s's own: %v", name, err)
		}
		if name != "task" && r.Types[name].CodeModel != nil {
			t.Errorf("%s declares a code_model", name)
		}
	}
	for _, c := range []struct {
		name string
		cm   InboundEdge
		want string
	}{
		{"not a record type", InboundEdge{Type: "nothing", Edge: "derived_from"}, "types.yaml: task's code_model names `nothing`, which isn't a record type"},
		{"no such edge", InboundEdge{Type: "plan", Edge: "derives"}, "types.yaml: task's code_model names the edge `derives`, but plan has no such edge"},
		{"edge can't lead here", InboundEdge{Type: "plan", Edge: "part_of"}, "types.yaml: task's code_model names the edge `part_of`, but plan's part_of edge can't lead to task"},
	} {
		c2 := *typ(t, "task")
		cm := c.cm
		c2.CodeModel = &cm
		if err := r.checkInbound(&c2, "code_model", c2.CodeModel); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	t.Run("refused when parsed", func(t *testing.T) {
		_, err := Parse(shippedWith(t, "    code_model: {type: plan, edge: derived_from}\n", "    code_model: {type: plan, edge: part_of}\n"))
		if want := "types.yaml: task's code_model names the edge `part_of`, but plan's part_of edge can't lead to task"; err == nil || err.Error() != want {
			t.Errorf("%v, want %q", err, want)
		}
	})
}

func TestSpecNamesTheShippedTypes(t *testing.T) {
	s := coreTypes(t).Spec
	if s == nil {
		t.Fatal("the shipped types.yaml has no spec")
	}
	if want := (Spec{Work: "task", PRD: "prd", Requirement: "requirement"}); *s != want {
		t.Errorf("Spec = %+v, want %+v", *s, want)
	}
	r, err := Parse(shippedWith(t, "\nspec: {work: task}\n", "\n"))
	if err != nil || r.Spec != nil {
		t.Errorf("without spec: Spec = %v, err = %v, want nil and nil", r.Spec, err)
	}
}

func TestCheckSpecRefusals(t *testing.T) {
	fresh := func() *Registry {
		t.Helper()
		r, err := Parse(schema.FS)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if err := fresh().checkSpec(); err != nil {
		t.Fatalf("the shipped spec: %v", err)
	}
	setTo := func(to ...string) func(r *Registry) {
		return func(r *Registry) {
			e := r.Types["task"].Edges["implements"]
			e.To = to
			r.Types["task"].Edges["implements"] = e
		}
	}
	for _, c := range []struct {
		name string
		edit func(r *Registry)
		want string
	}{
		{"work isn't a type", func(r *Registry) { r.Spec.Work = "chore" }, "types.yaml: spec names `chore` as work, which isn't a record type"},
		{"work has no requires_link", func(r *Registry) { r.Types["task"].RequiresLink = nil }, "types.yaml: spec's work `task` has no requires_link"},
		{"edge leads to two types", setTo("requirement", "decision"), "types.yaml: task's requires_link edge `implements` leads to more than one type, or to any, so spec can't name the requirement type"},
		{"edge leads to any", setTo("any"), "types.yaml: task's requires_link edge `implements` leads to more than one type, or to any, so spec can't name the requirement type"},
		{"work has no progress", func(r *Registry) { r.Types["task"].Progress = nil }, "types.yaml: task is spec's work, so it needs progress"},
		{"a core type shares the scope", func(r *Registry) {
			r.Types["plan"].RequiresLink = &RequiresLink{Edge: "part_of", ScopeHas: "prd"}
		}, "types.yaml: plan also has a requires_link with scope_has `prd`, but spec's work is `task`"},
	} {
		r := fresh()
		c.edit(r)
		err := r.checkSpec()
		if err == nil || err.Error() != c.want || errors.As(err, new(*SchemaError)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}

	_, err := Parse(schema.FS, goodPack(t, "good", packEdit{"types.yaml", "    shown: [current]\n    edges:\n", "    shown: [current]\n    requires_link: {edge: implements, scope_has: prd}\n    edges:\n      implements: {to: [requirement], propagates: false}\n"},
		packEdit{"widget.json", `    "part_of": {`, `    "implements": {
      "$ref": "https://github.com/andycondon/loremason/schema/common.json#/$defs/links"
    },
    "part_of": {`}))
	var se *SchemaError
	if !errors.As(err, &se) || se.Rule != RuleSpec || se.Origin.Pack != "good" || se.Type != "widget" || se.File != "types.yaml" ||
		err.Error() != "pack good, types.yaml, type widget: it also has a requires_link with scope_has `prd`, but spec's work is `task`" {
		t.Errorf("pack case: %v", err)
	}
}

func TestTypeHeldFile(t *testing.T) {
	a := typ(t, "artifact")
	if a.HeldFile == nil || *a.HeldFile != (HeldFileSpec{Path: "path", SHA256: "sha256"}) {
		t.Fatalf("artifact HeldFile = %+v", a.HeldFile)
	}
	if err := a.checkHeldFile(); err != nil {
		t.Errorf("artifact's own held_file: %v", err)
	}
}

func TestTypeCheckHeldFileRefusals(t *testing.T) {
	for _, c := range []struct {
		name string
		spec HeldFileSpec
		want string
	}{
		{"empty path", HeldFileSpec{SHA256: "sha256"}, "types.yaml: artifact has held_file with no path field"},
		{"empty sha256", HeldFileSpec{Path: "path"}, "types.yaml: artifact has held_file with no sha256 field"},
		{"equal names", HeldFileSpec{Path: "path", SHA256: "path"}, "types.yaml: artifact has held_file naming `path` for both path and sha256"},
		{"path not in schema", HeldFileSpec{Path: "gone", SHA256: "sha256"}, "types.yaml: artifact has held_file path `gone`, but its schema has no such field"},
		{"sha256 not in schema", HeldFileSpec{Path: "path", SHA256: "gone"}, "types.yaml: artifact has held_file sha256 `gone`, but its schema has no such field"},
	} {
		c2 := *typ(t, "artifact")
		c2.HeldFile = &c.spec
		if err := c2.checkHeldFile(); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	c := *typ(t, "artifact")
	c.HeldFile = &HeldFileSpec{Path: "url", SHA256: "commit"}
	if err := c.checkHeldFile(); err != nil {
		t.Errorf("other field names: %v", err)
	}
}

func TestSessionAttachedListsTheTypesThatSaySo(t *testing.T) {
	r := &Registry{Types: map[string]*Type{
		"zeta":  {Name: "zeta", SessionAttached: true},
		"mid":   {Name: "mid"},
		"alpha": {Name: "alpha", SessionAttached: true},
	}}
	if got := r.SessionAttached(); !slices.Equal(got, []string{"alpha", "zeta"}) {
		t.Errorf("SessionAttached = %v", got)
	}
	if got := coreTypes(t).SessionAttached(); !slices.Equal(got, []string{"evidence", "finding", "idea", "task"}) {
		t.Errorf("shipped SessionAttached = %v", got)
	}
}

func TestTypeStatusName(t *testing.T) {
	if got := typ(t, "task").StatusName(); got != "status" {
		t.Errorf("task StatusName = %q, want status", got)
	}
	part := typ(t, "part")
	if got := part.StatusName(); got != "lifecycle" {
		t.Errorf("part StatusName = %q, want lifecycle", got)
	}
	if got := part.statuses(); !slices.Equal(got, []string{"active", "not_recommended", "obsolete", "unknown"}) {
		t.Errorf("part statuses = %v", got)
	}
}

func TestSubKindField(t *testing.T) {
	k := typ(t, "bom_line").Subrecords["candidates"]
	if f := k.field("status"); f == nil || f.Enum == nil {
		t.Errorf("candidates' status = %+v, want an enum", f)
	}
	if f := k.field("quantity"); f == nil {
		t.Error("candidates have no quantity")
	}
	if f := k.field("gone"); f != nil {
		t.Errorf("candidates' gone = %+v", f)
	}
	if got := k.statuses(); !slices.Contains(got, "selected") {
		t.Errorf("candidate statuses = %v, want selected among them", got)
	}
	if f := (&Kind{}).field("status"); f != nil {
		t.Errorf("a kind with no schema has a field %+v", f)
	}
}

func TestTypeCheckStatusFieldRefusals(t *testing.T) {
	for _, c := range []struct {
		name  string
		typ   string
		field string
		want  string
	}{
		{"status itself", "task", "status", "types.yaml: task has status_field `status`; leave it out, since status is the default"},
		{"not in schema", "part", "gone", "types.yaml: part has status_field `gone`, but its schema has no such field"},
		{"no enum", "part", "manufacturer", "types.yaml: part has status_field `manufacturer`, but its schema lists no values for it"},
		{"schema also has status", "task", "progress", "types.yaml: task has status_field `progress`, but its schema also has a status field; a kind keeps its status in one field"},
	} {
		c2 := *typ(t, c.typ)
		c2.StatusField = c.field
		if err := c2.Kind.checkStatusField(c.typ); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	if err := typ(t, "part").Kind.checkStatusField("part"); err != nil {
		t.Errorf("part's own status_field: %v", err)
	}
}

func TestTypeCheckSubrecordsRefusals(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*Type)
		want string
	}{
		{"at_most_one status not in the entries' schema", func(x *Type) { x.Subrecords["candidates"].AtMostOne = []string{"gone"} }, "types.yaml: the candidates list of bom_line has at_most_one `gone`, but its schema has no such status"},
		{"shown field not in the entries' schema", func(x *Type) { x.Subrecords["candidates"].Shown = []string{"gone"} }, "types.yaml: the candidates list of bom_line shows `gone`, but its schema has no such field"},
		{"shown field is a link", func(x *Type) { x.Subrecords["candidates"].Shown = []string{"part"} }, "types.yaml: the candidates list of bom_line shows `part`, but it is a link"},
	} {
		c2 := *typ(t, "bom_line")
		c2.Subrecords = map[string]*SubKind{"candidates": new(SubKind)}
		*c2.Subrecords["candidates"] = *typ(t, "bom_line").Subrecords["candidates"]
		c.set(&c2)
		if err := c2.checkSubrecords(); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	if err := typ(t, "bom_line").checkSubrecords(); err != nil {
		t.Errorf("bom_line's own keys: %v", err)
	}
}

// The kind form of "isn't a single value" needs an entry field that is an
// array, so it is fed through Parse with a schema that has one.
func TestParseRefusesAKindShowingAListField(t *testing.T) {
	files := shippedWith(t, "        shown: [quantity]\n", "        shown: [tags]\n")
	data := string(files["bom-line.json"].Data)
	old := `"quantity": {
            "type": "integer",
            "minimum": 1
          }
        },
        "additionalProperties": false`
	if !strings.Contains(data, old) {
		t.Fatal("bom-line.json changed shape")
	}
	files["bom-line.json"].Data = []byte(strings.Replace(data, old, `"quantity": {
            "type": "integer",
            "minimum": 1
          },
          "tags": {"type": "array"}
        },
        "additionalProperties": false`, 1))
	want := "types.yaml: the candidates list of bom_line shows `tags`, but it isn't a single value"
	if _, err := Parse(files); err == nil || err.Error() != want {
		t.Errorf("%v, want %q", err, want)
	}
}

func TestTypeCheckShownRefusals(t *testing.T) {
	for _, c := range []struct {
		shown string
		want  string
	}{
		{"gone", "types.yaml: bom_line shows `gone`, but its schema has no such field"},
		{"serves", "types.yaml: bom_line shows `serves`, but it is a link"},
		{"candidates", "types.yaml: bom_line shows `candidates`, but it isn't a single value"},
		{"revisions", "types.yaml: bom_line shows `revisions`, but it isn't a single value"},
		{"extra", "types.yaml: bom_line shows `extra`, but it isn't a single value"},
		{"id", "types.yaml: bom_line shows `id`, but show prints it already"},
		{"title", "types.yaml: bom_line shows `title`, but show prints it already"},
		{"status", "types.yaml: bom_line shows `status`, but show prints it already"},
	} {
		c2 := *typ(t, "bom_line")
		c2.Shown = []string{c.shown}
		if err := c2.Kind.checkShown("bom_line"); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.shown, err, c.want)
		}
	}
	if err := typ(t, "bom_line").Kind.checkShown("bom_line"); err != nil {
		t.Errorf("bom_line's own shown: %v", err)
	}
}

func TestShippedKeys(t *testing.T) {
	line := typ(t, "bom_line")
	k := line.Subrecords["candidates"]
	if !slices.Equal(k.AtMostOne, []string{"selected"}) || !slices.Equal(k.Shown, []string{"quantity"}) || !k.Edges["part"].WarnOtherTypes {
		t.Errorf("candidates kind %+v", k)
	}
	if line.Where != "bill of materials" || !slices.Equal(line.Shown, []string{"quantity"}) {
		t.Errorf("bom_line where %q, shown %v", line.Where, line.Shown)
	}
	if got := typ(t, "belief").Subrecords["support"].Shown; !slices.Equal(got, []string{"direction"}) {
		t.Errorf("support shown %v", got)
	}
}

func TestRegistryWhereTypes(t *testing.T) {
	r := &Registry{Types: map[string]*Type{
		"zeta":  {Name: "zeta", Where: "zetas"},
		"mid":   {Name: "mid"},
		"alpha": {Name: "alpha", Where: "alphas"},
	}}
	var names []string
	for _, wt := range r.WhereTypes() {
		names = append(names, wt.Name)
	}
	if !slices.Equal(names, []string{"alpha", "zeta"}) {
		t.Errorf("WhereTypes = %v", names)
	}
	names = nil
	for _, wt := range coreTypes(t).WhereTypes() {
		names = append(names, wt.Name)
	}
	if !slices.Equal(names, []string{"bom_line"}) {
		t.Errorf("shipped WhereTypes = %v", names)
	}
}

// shippedWith returns the shipped schema files with types.yaml's text edited.
func shippedWith(t *testing.T, old, new string) fstest.MapFS {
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
	text := string(out["types.yaml"].Data)
	if !strings.Contains(text, old) {
		t.Fatalf("types.yaml has no %q", old)
	}
	out["types.yaml"].Data = []byte(strings.Replace(text, old, new, 1))
	return out
}

// TestParseRefusesWhatTheChecksRefuse feeds the load path itself, so a check
// that is written but not called is caught.
func TestParseRefusesWhatTheChecksRefuse(t *testing.T) {
	if _, err := Parse(shippedWith(t, "", "")); err != nil {
		t.Fatalf("the shipped schemas: %v", err)
	}
	for _, c := range []struct{ name, old, new, want string }{
		{"held_file names no such field", "held_file: {path: path, sha256: sha256}", "held_file: {path: gone, sha256: sha256}", "types.yaml: artifact has held_file path `gone`, but its schema has no such field"},
		{"status_field is status", "    status_field: lifecycle\n", "    status_field: status\n", "types.yaml: part has status_field `status`; leave it out, since status is the default"},
		{"status_field names no such field", "    status_field: lifecycle\n", "    status_field: gone\n", "types.yaml: part has status_field `gone`, but its schema has no such field"},
		{"status_field has no enum", "    status_field: lifecycle\n", "    status_field: manufacturer\n", "types.yaml: part has status_field `manufacturer`, but its schema lists no values for it"},
		{"status_field beside status", "    progress: {field: progress,", "    status_field: progress\n    progress: {field: progress,", "types.yaml: task has status_field `progress`, but its schema also has a status field; a kind keeps its status in one field"},
		{"at_most_one status unknown", "at_most_one: [selected]", "at_most_one: [gone]", "types.yaml: the candidates list of bom_line has at_most_one `gone`, but its schema has no such status"},
		{"type shows no such field", "    shown: [quantity]\n    edges:", "    shown: [gone]\n    edges:", "types.yaml: bom_line shows `gone`, but its schema has no such field"},
		{"type shows a link", "    shown: [quantity]\n    edges:", "    shown: [serves]\n    edges:", "types.yaml: bom_line shows `serves`, but it is a link"},
		{"type shows a list", "    shown: [quantity]\n    edges:", "    shown: [revisions]\n    edges:", "types.yaml: bom_line shows `revisions`, but it isn't a single value"},
		{"kind shows no such field", "        shown: [quantity]\n", "        shown: [gone]\n", "types.yaml: the candidates list of bom_line shows `gone`, but its schema has no such field"},
		{"kind shows its status", "        shown: [quantity]\n", "        shown: [status]\n", "types.yaml: the candidates list of bom_line shows `status`, but show prints it already"},
		{"part shows its status field", "    status_field: lifecycle\n", "    status_field: lifecycle\n    shown: [lifecycle]\n", "types.yaml: part shows `lifecycle`, but show prints it already"},
		{"kind shows a link", "        shown: [quantity]\n", "        shown: [part]\n", "types.yaml: the candidates list of bom_line shows `part`, but it is a link"},
		{"a type takes a fixed where heading", "    status_field: lifecycle\n", "    status_field: lifecycle\n    where: blocked\n", "types.yaml: part has the where heading `blocked`, which is one of mason where's fixed headings (stage, loose ideas, in progress, next up, blocked, promoted, open questions, needs a re-check, notes)"},
		{"a type takes the loose ideas heading", "    status_field: lifecycle\n", "    status_field: lifecycle\n    where: Loose Ideas\n", "types.yaml: part has the where heading `Loose Ideas`, which is one of mason where's fixed headings (stage, loose ideas, in progress, next up, blocked, promoted, open questions, needs a re-check, notes)"},
		{"taken_in_by names no such edge", "taken_in_by: {type: prd, edge: draws_on}", "taken_in_by: {type: prd, edge: takes}", "types.yaml: idea's taken_in_by names the edge `takes`, but prd has no such edge"},
		{"a type takes the stage heading", "    status_field: lifecycle\n", "    status_field: lifecycle\n    where: stage\n", "types.yaml: part has the where heading `stage`, which is one of mason where's fixed headings (stage, loose ideas, in progress, next up, blocked, promoted, open questions, needs a re-check, notes)"},
		{"spec names a work that isn't a type", "spec: {work: task}", "spec: {work: chore}", "types.yaml: spec names `chore` as work, which isn't a record type"},
		{"two types share a where heading", "    status_field: lifecycle\n", "    status_field: lifecycle\n    where: bill of materials\n", "types.yaml: bom_line and part both use the where heading `bill of materials`"},
		{"status_set_field names no such field", "    status_field: lifecycle\n", "    status_field: lifecycle\n    status_set_field: gone\n", "types.yaml: part has status_set_field `gone`, but its schema has no such field"},
		{"session_attached without generated_by", "    drop_field: dropped\n", "    drop_field: dropped\n    session_attached: true\n", "types.yaml: question is session_attached, so it must have a generated_by edge to activity"},
		{"progress names no such field", "progress: {field: progress,", "progress: {field: gone,", "types.yaml: task has progress field `gone`, but its schema has no such field"},
		{"outdated_links lists no such status", "status: [superseded]", "status: [gone]", "types.yaml: requirement's outdated_links lists `gone`, but decision has no such status"},
		{"requires_link names no such edge", "requires_link: {edge: implements,", "requires_link: {edge: realises,", "types.yaml: task's requires_link names `realises`, but task has no such edge"},
	} {
		if _, err := Parse(shippedWith(t, c.old, c.new)); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// at_most_one belongs to a sub-record kind: a record type that declares it is
// refused by the strict reading of types.yaml.
func TestParseRefusesAtMostOneOnAType(t *testing.T) {
	_, err := Parse(shippedWith(t, "    where: bill of materials\n", "    where: bill of materials\n    at_most_one: [selected]\n"))
	if err == nil || !strings.Contains(err.Error(), "field at_most_one not found") {
		t.Errorf("%v, want a refusal of at_most_one", err)
	}
}

// No type's where heading is one mason where uses for its own sections.
func TestWhereHeadingsDontCollide(t *testing.T) {
	for _, ty := range coreTypes(t).WhereTypes() {
		if slices.Contains(FixedWhereHeadings.All(), ty.Where) {
			t.Errorf("type %s has the where heading %q, which mason where already uses", ty.Name, ty.Where)
		}
	}
	if got := FixedWhereHeadings.All(); len(got) != 9 || got[0] != "stage" || got[1] != "loose ideas" || got[2] != "in progress" || got[8] != "notes" {
		t.Errorf("FixedWhereHeadings = %v", got)
	}
}

func TestTypeEdgeToAny(t *testing.T) {
	task := &Type{Edges: map[string]Edge{
		"generated_by": {To: []string{"activity"}},
		"mentions":     {To: []string{"any"}},
	}}
	for _, c := range []struct {
		edge, to string
		want     bool
	}{
		{"generated_by", "activity", true},
		{"generated_by", "task", false},
		{"mentions", "activity", true}, // an edge to any may point at any type
		{"missing", "activity", false},
	} {
		if got := task.edgeTo(c.edge, c.to); got != c.want {
			t.Errorf("edgeTo(%q, %q) = %v, want %v", c.edge, c.to, got, c.want)
		}
	}
}

// TestStepHintIsNeutral fails if the step type's body hint, or the step
// schema's description, names something specific to software: steps serve
// every pack, and foreman's planner brings the code wording.
func TestStepHintIsNeutral(t *testing.T) {
	raw, err := fs.ReadFile(schema.FS, "step.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"types.yaml step body": typ(t, "step").Body, "schema/step.json": string(raw)} {
		for _, word := range []string{"file", "pattern", "code"} {
			if strings.Contains(strings.ToLower(text), word) {
				t.Errorf("the %s names %q: %q", name, word, text)
			}
		}
	}
}

// A dropped idea is out of force, and an open one is in force.
func TestShippedIdeaIsClosedOnlyWhenDropped(t *testing.T) {
	idea := typ(t, "idea")
	if !idea.IsClosed("dropped") {
		t.Errorf("a dropped idea isn't closed: closed = %v", idea.Closed)
	}
	if idea.IsClosed("open") {
		t.Errorf("an open idea is closed: closed = %v", idea.Closed)
	}
}

func TestMaxLinks(t *testing.T) {
	for _, c := range []struct {
		typ, edge string
		want      int
	}{
		{"idea", "part_of", 1},      // a list whose schema says maxItems 1
		{"idea", "generated_by", 1}, // a single link
		{"idea", "mentions", 0},     // a list with no limit
		{"task", "part_of", 0},
		{"idea", "status", 0}, // no edge
	} {
		if got := typ(t, c.typ).MaxLinks(c.edge); got != c.want {
			t.Errorf("%s MaxLinks(%s) = %d, want %d", c.typ, c.edge, got, c.want)
		}
	}
}
