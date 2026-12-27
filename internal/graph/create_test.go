package graph

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

var day = time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)

func TestCreateFillsTheTemplate(t *testing.T) {
	initiative, _ := coretypes.Registry().Find("initiative")
	root := t.TempDir()
	created, err := Create(root, initiative, "Reading files: safely", day, CreateOptions{})
	rel := created.Path
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`^graph/initiative/(ini_[0-9a-z]{6})\.md$`).FindStringSubmatch(rel)
	if m == nil {
		t.Fatalf("written to %s", rel)
	}
	data, _ := os.ReadFile(filepath.Join(root, rel))
	want := "---\nid: " + m[1] + "\ntitle: 'Reading files: safely'\nslug: reading-files-safely\nstatus: active\npurpose: \"\"\ngoals: []\ninvolves: []\ncreated: 2026-11-25\n---\n\nPurpose and goals, in more detail.\n"
	if string(data) != want {
		t.Errorf("got:\n%s\nwant:\n%s", data, want)
	}
}

func TestCreateKeepsToTheTitleRule(t *testing.T) {
	belief, _ := coretypes.Registry().Find("belief")
	root := t.TempDir()
	for _, bad := range []string{"", "   ", "a\nb", "tab\there", "bad \xff byte"} {
		if _, err := Create(root, belief, bad, day, CreateOptions{}); !errors.Is(err, ErrTitle) {
			t.Errorf("Create(%q): %v", bad, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, Dir)); err == nil {
		t.Error("a bad title still wrote to graph/")
	}
	created, err := Create(root, belief, "  spaced  ", day, CreateOptions{})
	rel := created.Path
	if err != nil {
		t.Fatal(err)
	}
	g, _ := loadRoot(t, root)
	if len(g.Files) != 1 || g.Files[0].Path != rel || g.Files[0].Node.Fields.Text("title") != "spaced" {
		t.Errorf("got %+v", g.Files)
	}
}

func TestSlug(t *testing.T) {
	for title, want := range map[string]string{
		"Reading files: safely": "reading-files-safely",
		"  UTF-8 -- and more ":  "utf-8-and-more",
		"日本語 notes":             "notes",
		"日本語":                   "ini-2m8vqe", // nothing usable, so the ID
	} {
		if got := slug(title, "ini_2m8vqe"); got != want {
			t.Errorf("slug(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestCreateWritesGeneratedBy(t *testing.T) {
	reg := coretypes.Registry()
	for typ, want := range map[string]string{
		// evidence's template has an empty list to fill
		"evidence": "from: []\ngenerated_by: actv_k3m9qx\ncreated:",
		// a finding's template has none, so the line is added
		"finding": "title: Caching helps\ngenerated_by: actv_k3m9qx\ncreated:",
	} {
		ty, _ := reg.Find(typ)
		root := t.TempDir()
		created, err := Create(root, ty, "Caching helps", day, CreateOptions{GeneratedBy: "actv_k3m9qx"})
		rel := created.Path
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(filepath.Join(root, rel))
		if !strings.Contains(string(data), want) || strings.Count(string(data), "generated_by") != 1 {
			t.Errorf("%s:\n%s", typ, data)
		}
	}
}

func TestCreateWithoutOptionsAddsNoLink(t *testing.T) {
	finding, _ := coretypes.Registry().Find("finding")
	root := t.TempDir()
	created, _ := Create(root, finding, "Caching helps", day, CreateOptions{})
	rel := created.Path
	data, _ := os.ReadFile(filepath.Join(root, rel))
	if strings.Contains(string(data), "generated_by") {
		t.Errorf("got:\n%s", data)
	}
}

func TestCreateWritesAboutAsABlockList(t *testing.T) {
	evidence, _ := coretypes.Registry().Find("evidence")
	root := t.TempDir()
	created, err := Create(root, evidence, "Seen", day, CreateOptions{Links: map[string][]string{"about": {"bel_7k3m9q", "fnd_k3m9qx"}}})
	rel := created.Path
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, rel))
	if want := "about:\n  - bel_7k3m9q\n  - fnd_k3m9qx\ncreated:"; !strings.Contains(string(data), want) {
		t.Errorf("got:\n%s\nwant it to contain:\n%s", data, want)
	}
	if _, ds := loadRoot(t, root); len(ds) != 0 {
		t.Errorf("diagnostics: %v", ds)
	}
}

func TestCreateBodyReplacesTheTemplateBody(t *testing.T) {
	initiative, _ := coretypes.Registry().Find("initiative")
	root := t.TempDir()
	created, err := Create(root, initiative, "Reading files: safely", day, CreateOptions{Body: "Only this.\n\n"})
	rel := created.Path
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, rel))
	if !strings.HasSuffix(string(data), "---\n\nOnly this.\n") {
		t.Errorf("got:\n%s", data)
	}
	if _, ds := loadRoot(t, root); len(ds) != 0 {
		t.Errorf("diagnostics: %v", ds)
	}
}

func TestCreateEvidenceObservedAtIsAFullTime(t *testing.T) {
	evidence, _ := coretypes.Registry().Find("evidence")
	root := t.TempDir()
	created, err := Create(root, evidence, "Seen", day, CreateOptions{})
	rel := created.Path
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, rel))
	if !strings.Contains(string(data), "observed_at: 2026-11-25T09:00:00Z\n") {
		t.Errorf("got:\n%s", data)
	}
	g, ds := loadRoot(t, root)
	if len(ds) != 0 || len(g.Files) != 1 {
		t.Fatalf("diagnostics %v, files %+v", ds, g.Files)
	}
	at, ok := registry.ParseTime(g.Files[0].Node.Fields.Text("observed_at"))
	if !ok || !at.Equal(day) {
		t.Errorf("observed_at parsed to %v, %v; want %v", at, ok, day)
	}
}

func TestCreateThatCantWriteLeavesNothing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	belief, _ := coretypes.Registry().Find("belief")
	root := t.TempDir()
	dir := filepath.Join(root, "graph", "belief")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	if _, err := Create(root, belief, "X", day, CreateOptions{}); err == nil {
		t.Fatal("Create into an unwritable folder succeeded")
	}
	os.Chmod(dir, 0o755)
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Errorf("left behind: %v", es)
	}
}

func TestCreateLinksReplaceTemplateLinesAndKeepOrder(t *testing.T) {
	task, _ := coretypes.Registry().Find("task")
	root := t.TempDir()
	created, err := Create(root, task, "Do it", day, CreateOptions{Links: map[string][]string{
		"part_of":    {"ini_a1b2c3"},
		"blocked_by": {"tsk_zzzzzz", "tsk_aaaaaa"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, created.Path))
	want := "progress: todo\npart_of:\n  - ini_a1b2c3\nimplements: []\nblocked_by:\n  - tsk_zzzzzz\n  - tsk_aaaaaa\ncreated:"
	if !strings.Contains(string(data), want) {
		t.Errorf("missing %q in:\n%s", want, data)
	}
}

func TestCreateLinkWithNoIDsLeavesItsFieldOut(t *testing.T) {
	task, _ := coretypes.Registry().Find("task")
	root := t.TempDir()
	created, err := Create(root, task, "Do it", day, CreateOptions{Links: map[string][]string{"part_of": {}}})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, created.Path))
	if strings.Contains(string(data), "part_of") {
		t.Errorf("part_of written:\n%s", data)
	}
}

func TestRenderPutsValuesAfterTheTemplateInNameOrder(t *testing.T) {
	activity, _ := coretypes.Registry().Find("activity")
	got := Render(activity, "actv_000000", "Ran", day, CreateOptions{
		Links:  map[string][]string{"part_of": {"ini_a1b2c3"}},
		Values: map[string]record.Out{"session": record.Str("k")},
	})
	want := "---\nid: actv_000000\ntitle: Ran\nstarted_at: 2026-11-25T09:00:00Z\nassociated_with: []\npart_of:\n  - ini_a1b2c3\nsession: k\ncreated: 2026-11-25\n---\n"
	if !strings.HasPrefix(got, want) {
		t.Errorf("got:\n%s\nwant prefix:\n%s", got, want)
	}
}

func TestRenderRefusesAValueTheTemplateHas(t *testing.T) {
	activity, _ := coretypes.Registry().Find("activity")
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	Render(activity, "actv_000000", "Ran", day, CreateOptions{Values: map[string]record.Out{"started_at": record.Str("k")}})
}

func TestRenderReplacesAFixedTemplateValueInPlace(t *testing.T) {
	typ := &registry.Type{Template: []registry.TemplateField{
		{Name: "maker", Value: record.Str("")},
		{Name: "state", Value: record.Str("unknown")},
		{Name: "tags", Value: record.List()},
	}}
	got := Render(typ, "x_000000", "T", day, CreateOptions{Values: map[string]record.Out{
		"state": record.Str("active"),
		"extra": record.Str("k"),
	}})
	want := "---\nid: x_000000\ntitle: T\nmaker: \"\"\nstate: active\ntags: []\nextra: k\ncreated: 2026-11-25\n---\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderRefusesAValueALinkWrites(t *testing.T) {
	task, _ := coretypes.Registry().Find("task")
	for _, name := range []string{"part_of", "mentions"} { // in the template, and not
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			Render(task, "task_000000", "T", day, CreateOptions{
				Links:  map[string][]string{name: {"ini_a1b2c3"}},
				Values: map[string]record.Out{name: record.Str("k")},
			})
		}()
	}
}

func TestRenderPanicsOnAPlaceholderItDoesNotKnow(t *testing.T) {
	typ := &registry.Type{Template: []registry.TemplateField{{Name: "x", Placeholder: registry.Placeholder("bogus")}}}
	defer func() {
		got := recover()
		want := "graph: no value for placeholder {bogus}"
		if got != want {
			t.Errorf("panic = %v, want %q", got, want)
		}
	}()
	Render(typ, "actv_000000", "Ran", day, CreateOptions{})
}

func TestCreateWritesASingleLinkAsOneValue(t *testing.T) {
	finding, _ := coretypes.Registry().Find("finding")
	if !finding.SingleLink("generated_by") {
		t.Skip("generated_by takes several here")
	}
	root := t.TempDir()
	created, err := Create(root, finding, "Seen", day, CreateOptions{Links: map[string][]string{"generated_by": {"actv_k3m9qx"}}})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, created.Path))
	if !strings.Contains(string(data), "generated_by: actv_k3m9qx\n") {
		t.Errorf("got:\n%s", data)
	}
}

func TestLinkTarget(t *testing.T) {
	reg := coretypes.Registry()
	g := load(t,
		file("ini_a1b2c3", "slug: search"),
		file("bel_7k3m9q"),
	)
	task, _ := reg.Find("task")
	edge := task.Edges["part_of"]
	if n, err := g.LinkTarget("part_of", edge, "ini_a1b2c3"); err != nil || n.ID != "ini_a1b2c3" {
		t.Errorf("initiative: %v, %v", n, err)
	}
	if _, err := g.LinkTarget("part_of", edge, "bel_7k3m9q"); err == nil || !strings.Contains(err.Error(), "of type belief") {
		t.Errorf("wrong type: %v", err)
	}
	if _, err := g.LinkTarget("part_of", edge, "ini_zzzzzz"); err == nil || !strings.Contains(err.Error(), "no record") {
		t.Errorf("unresolved: %v", err)
	}
}

func TestCreateNeverWritesGeneratedByTwice(t *testing.T) {
	finding, _ := coretypes.Registry().Find("finding")
	root := t.TempDir()
	created, err := Create(root, finding, "Seen", day, CreateOptions{
		GeneratedBy: "actv_k3m9qx",
		Links:       map[string][]string{"generated_by": {"actv_k3m9qx"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, created.Path))
	if n := strings.Count(string(data), "generated_by:"); n != 1 {
		t.Errorf("generated_by appears %d times:\n%s", n, data)
	}
}

func TestLinkTargetAcceptsAnInitiativeSlug(t *testing.T) {
	reg := coretypes.Registry()
	g := load(t,
		file("ini_a1b2c3", "slug: search-tools"),
		file("ini_d4e5f6", "slug: other", "aliases: [search]"),
		file("ini_g7h8j9", "slug: search"),
		file("bel_7k3m9q", "slug: not-an-initiative"),
	)
	task, _ := reg.Find("task")
	// part_of names initiatives; mentions names any record.
	for _, edge := range []string{"part_of", "mentions"} {
		e, ok := task.Edges[edge]
		if !ok {
			t.Fatalf("task has no %s", edge)
		}
		if n, err := g.LinkTarget(edge, e, "search-tools"); err != nil || n.ID != "ini_a1b2c3" {
			t.Errorf("%s by slug: %v, %v", edge, n, err)
		}
		// An alias wins over another initiative's slug.
		if n, err := g.LinkTarget(edge, e, "search"); err != nil || n.ID != "ini_d4e5f6" {
			t.Errorf("%s alias: %v, %v", edge, n, err)
		}
	}
	// A slug on a record that isn't an initiative, or on an edge that takes no
	// initiative, doesn't count.
	if _, err := g.LinkTarget("part_of", task.Edges["part_of"], "not-an-initiative"); err == nil {
		t.Error("a belief's slug was accepted")
	}
	belief, _ := reg.Find("belief")
	if _, err := g.LinkTarget("answers", belief.Edges["answers"], "search-tools"); err == nil {
		t.Error("a slug was accepted on an edge that takes tasks")
	}
	// A near miss offers the slug.
	if _, err := g.LinkTarget("part_of", task.Edges["part_of"], "search-tool"); err == nil || !strings.Contains(err.Error(), "did you mean `search-tools`?") {
		t.Errorf("near miss: %v", err)
	}
}

func TestLinkTargetErrorWords(t *testing.T) {
	reg := coretypes.Registry()
	g := load(t, file("who_a1b2c3"), file("bel_7k3m9q"))
	task, _ := reg.Find("task")
	_, err := g.LinkTarget("part_of", task.Edges["part_of"], "who_a1b2c3")
	if err == nil || !strings.Contains(err.Error(), "of type actor") || strings.Contains(err.Error(), "is a actor") {
		t.Errorf("got %v", err)
	}
	_, err = g.LinkTarget("odd", registry.Edge{}, "bel_7k3m9q")
	if err == nil || strings.Contains(err.Error(), "takes ") && strings.HasSuffix(err.Error(), "takes ") {
		t.Errorf("empty list: %v", err)
	}
	if err != nil && !strings.Contains(err.Error(), "takes no links") {
		t.Errorf("empty list: %v", err)
	}
}

// ---- Create: every type ----

var update = flag.Bool("update", false, "rewrite testdata/new with what Create writes")

var goldenTime = time.Date(2026, 11, 25, 9, 30, 0, 0, time.FixedZone("", -5*3600))

// TestCreateWritesEveryTypeAsItsGolden pins the text of a new record of every
// type with no links, so a change in how headers are built can't change it
// unnoticed.
func TestCreateWritesEveryTypeAsItsGolden(t *testing.T) {
	reg := coretypes.Registry()
	for _, name := range reg.Names() {
		typ, err := reg.Find(name)
		if err != nil {
			t.Fatal(err)
		}
		root := t.TempDir()
		created, err := Create(root, typ, "Reading files: safely", goldenTime, CreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(root, created.Path))
		if err != nil {
			t.Fatal(err)
		}
		got := strings.ReplaceAll(string(data), created.ID, typ.Prefix+"_000000")
		golden := filepath.Join("testdata", "new", name+".md")
		if *update {
			if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s: got:\n%s\nwant:\n%s", name, got, want)
		}
	}
}

func TestPartTemplateNamesNoCommand(t *testing.T) {
	part, err := coretypes.Registry().Find("part")
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"mason", "sparky"} {
		if strings.Contains(part.Body, word) {
			t.Errorf("the part template names %q", word)
		}
	}
}
