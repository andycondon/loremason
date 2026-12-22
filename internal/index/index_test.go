package index

import (
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/observe/observetest"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
	"github.com/andycondon/loremason/schema"
)

// ---- Open ----

func TestOpenBuildsThenReuses(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	x := open(t, w)
	if !x.Rebuilt() {
		t.Error("the first open should build the index")
	}
	if _, err := os.Stat(indexPath(w)); err != nil {
		t.Errorf("no index file: %v", err)
	}
	x.Close()

	x = open(t, w)
	if x.Rebuilt() {
		t.Error("nothing changed, so the second open should reuse the index")
	}
	if left := leftovers(t, w); len(left) != 0 {
		t.Errorf("the temporary file was left behind: %v", left)
	}
}

func TestOpenFollowsTheFiles(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	open(t, w).Close()

	reopen := func(change string) *Index {
		t.Helper()
		x := open(t, w)
		if !x.Rebuilt() {
			t.Errorf("%s should make the next open rebuild", change)
		}
		return x
	}

	put(t, w, "belief/bel_c9d4se.md", strings.NewReplacer("bel_7k3m9q", "bel_c9d4se", "validate and encodings", "guessing").Replace(testws.Belief))
	x := reopen("an added record")
	if got, err := x.Show("bel_c9d4se"); err != nil || got.Title != "guessing" {
		t.Errorf("added record: %+v, %v", got, err)
	}
	x.Close()

	// The same size and the same name: only the modification time differs.
	edit(t, w, "belief/bel_c9d4se.md", "guessing", "gussing ")
	x = reopen("an edited record")
	if got, err := x.Show("bel_c9d4se"); err != nil || got.Title != "gussing" {
		t.Errorf("edited record: %+v, %v", got, err)
	}
	x.Close()

	if err := os.Remove(w.Path("belief/bel_c9d4se.md")); err != nil {
		t.Fatal(err)
	}
	x = reopen("a deleted record")
	if _, err := x.Show("bel_c9d4se"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted record: %v", err)
	}
	x.Close()

	if x = open(t, w); x.Rebuilt() {
		t.Error("nothing changed after the last rebuild")
	}
}

func TestOpenRebuildsForAnotherVersionOrMethod(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	open(t, w).Close()

	if err := os.WriteFile(filepath.Join(w.Root, ".loremason", "config.yaml"), []byte("version: other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	x := open(t, w)
	if !x.Rebuilt() {
		t.Error("another loremason version should rebuild")
	}
	x.Close()

	err := buildWith(t, w, fingerprint.Method+1)
	if err != nil {
		t.Fatal(err)
	}
	if x = open(t, w); !x.Rebuilt() {
		t.Error("another fingerprint method should rebuild")
	}
}

// buildWith builds the workspace's index as if another fingerprint method made
// it.
func buildWith(t *testing.T, w *testws.Workspace, method int) error {
	t.Helper()
	sig, err := Signature(w.Root, nil)
	if err != nil {
		return err
	}
	return Build(indexPath(w), w.Load(), Meta{Version: "other", FingerprintMethod: method, Signature: sig}, observe.Snapshot{})
}

func TestOpenRebuildsForAnOlderIndexSchemaOrChangedTypes(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	open(t, w).Close()
	current := func() Meta {
		t.Helper()
		sig, err := Signature(w.Root, nil)
		if err != nil {
			t.Fatal(err)
		}
		return Meta{Version: testws.Version, Schema: SchemaVersion, Types: coretypes.Registry().Hash(), FingerprintMethod: fingerprint.Method, Signature: sig}
	}
	if x := open(t, w); x.Rebuilt() {
		t.Fatal("the test's idea of a current index is wrong: Open rebuilt it")
	}
	for name, change := range map[string]func(*Meta){
		"an older index schema": func(m *Meta) { m.Schema-- },
		"changed record types":  func(m *Meta) { m.Types = "another" },
	} {
		m := current()
		change(&m)
		if err := Build(indexPath(w), w.Load(), m, observe.Snapshot{}); err != nil {
			t.Fatal(err)
		}
		x := open(t, w)
		if !x.Rebuilt() {
			t.Errorf("%s should rebuild", name)
		}
		x.Close()
		if x = open(t, w); x.Rebuilt() {
			t.Errorf("after the rebuild for %s the index should be current", name)
		}
	}
}

// parseSchema parses the core schema files core and the packs into a
// registry, failing the test when they don't parse.
func parseSchema(t *testing.T, core fs.FS, packs ...registry.Pack) *registry.Registry {
	t.Helper()
	reg, err := registry.Parse(core, packs...)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// goodPack is the registry's test pack, which declares a widget type.
func goodPack() registry.Pack {
	return registry.Pack{Name: "good", FS: os.DirFS(filepath.Join("..", "registry", "testdata", "packs", "good"))}
}

// spaced adds a space after the first brace of a JSON schema file: the same
// schema, different bytes.
func spaced(name string) testws.Edits {
	return testws.Edits{Replace: map[string][]testws.Edit{name: {{Old: "{", New: "{ ", First: true}}}}
}

func TestTypesHashCoversEverySchemaFile(t *testing.T) {
	base := coretypes.Registry().Hash()
	if got := parseSchema(t, testws.SchemaWith(t, testws.Edits{})).Hash(); got != base {
		t.Fatal("the same files should hash the same")
	}
	names, err := fs.Glob(schema.FS, "*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("no JSON schema files found")
	}
	for _, name := range names {
		if parseSchema(t, testws.SchemaWith(t, spaced(name))).Hash() == base {
			t.Errorf("a changed byte in %s doesn't change the hash", name)
		}
	}
	types := testws.Edits{Replace: map[string][]testws.Edit{"types.yaml": {{Old: "common_edges:", New: "# changed\ncommon_edges:", First: true}}}}
	if parseSchema(t, testws.SchemaWith(t, types)).Hash() == base {
		t.Error("a changed types.yaml doesn't change the hash")
	}
	if parseSchema(t, schema.FS, goodPack()).Hash() == base {
		t.Error("adding a pack doesn't change the hash")
	}
}

func TestOpenRebuildsWhenASchemaFileChanges(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	open(t, w).Close()
	if x := open(t, w); x.Rebuilt() {
		t.Fatal("nothing changed")
	}

	changed := parseSchema(t, testws.SchemaWith(t, spaced("task.json")))
	x, err := Open(w.Root, changed, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !x.Rebuilt() {
		t.Error("a changed schema file should make the next open rebuild")
	}
	x.Close()

	withPack := parseSchema(t, schema.FS, goodPack())
	for i, wantRebuilt := range []bool{true, false} {
		x, err := Open(w.Root, withPack, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if x.Rebuilt() != wantRebuilt {
			t.Errorf("open %d with a pack: Rebuilt = %v, want %v", i+1, x.Rebuilt(), wantRebuilt)
		}
		x.Close()
	}
}

// ---- FromCheck ----

func TestFromCheckBuildsOnceThenReusesACurrentIndex(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	sig, err := Signature(w.Root, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := check.Run(w.Root, coretypes.Registry(), nil)
	if err != nil {
		t.Fatal(err)
	}
	x, err := FromCheck(w.Root, coretypes.Registry(), res, sig, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !x.Rebuilt() {
		t.Error("the first FromCheck should build the index")
	}
	if got, err := x.Show("bel_7k3m9q"); err != nil || got.Title != "validate and encodings" {
		t.Errorf("built from the result: %+v, %v", got, err)
	}
	x.Close()
	if _, err := os.Stat(filepath.Join(w.Root, ".loremason", ".gitignore")); err != nil {
		t.Errorf("FromCheck should write the .gitignore as Open does: %v", err)
	}

	// The index is current, so the result isn't read: nil would panic if it were.
	x, err = FromCheck(w.Root, coretypes.Registry(), nil, sig, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if x.Rebuilt() {
		t.Error("the second FromCheck should reuse the index")
	}
	// Open sees the same index, so the two share what they build.
	if y := open(t, w); y.Rebuilt() {
		t.Error("Open should reuse the index FromCheck built")
	}
}

func TestFromCheckObservesTheGraphEvenWhenTheIndexIsCurrent(t *testing.T) {
	const url = "https://github.com/o/r/issues/1"
	w := newWS(t, map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"artifact/art_a1a1a1.md":     issue("art_a1a1a1", url),
		"task/task_p1p1p1.md":        promotedTask("task_p1p1p1", "Promoted", iniA, "art_a1a1a1"),
	})
	f := observetest.New()
	f.Set(url, "T", "B", "open")
	sig, err := Signature(w.Root, nil)
	if err != nil {
		t.Fatal(err)
	}
	fromCheck := func() (*Index, *check.Result) {
		t.Helper()
		res, err := check.Run(w.Root, coretypes.Registry(), nil)
		if err != nil {
			t.Fatal(err)
		}
		x, err := FromCheck(w.Root, coretypes.Registry(), res, sig, f)
		if err != nil {
			t.Fatal(err)
		}
		return x, res
	}
	x, _ := fromCheck()
	x.Close()
	x, res := fromCheck()
	defer x.Close()
	if x.Rebuilt() {
		t.Fatal("the second FromCheck should reuse the index")
	}
	if o, _ := res.Graph.Node("task_p1p1p1").Outside(); o.Observed != observetest.FP("T", "B") {
		t.Errorf("observed = %v, want the cached issue's fingerprint", o.Observed)
	}
}

func TestASnapshotErrorCountsAsEmpty(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	f := observetest.New()
	f.Set("https://github.com/o/r/issues/1", "T", "B", "open")
	f.Err = errors.New("unreadable")
	x := openFake(t, w, f)
	if x.ObserveErr() == nil {
		t.Error("no ObserveErr for a snapshot that failed")
	}
	if got, err := x.Show("bel_7k3m9q"); err != nil || got.Title != "validate and encodings" {
		t.Errorf("index unusable: %+v, %v", got, err)
	}
}

func TestFromCheckWithAnOldSignatureMakesTheNextOpenRebuild(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	sig, err := Signature(w.Root, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := check.Run(w.Root, coretypes.Registry(), nil)
	if err != nil {
		t.Fatal(err)
	}
	// A file edited while the command ran.
	edit(t, w, "belief/bel_7k3m9q.md", "validate and encodings", "validate and encoding")
	x, err := FromCheck(w.Root, coretypes.Registry(), res, sig, nil)
	if err != nil {
		t.Fatal(err)
	}
	x.Close()
	if y := open(t, w); !y.Rebuilt() {
		t.Error("the signature taken before the load is old, so the next open should rebuild")
	}
}

func TestOpenInParallelOnAStaleIndex(t *testing.T) {
	w := newWS(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  record("task_9w4hzd", "Task", "status: accepted", "relies_on: [bel_7k3m9q]"),
	})
	open(t, w).Close()
	put(t, w, "belief/bel_c9d4se.md", strings.NewReplacer("bel_7k3m9q", "bel_c9d4se", "validate and encodings", "guessing").Replace(testws.Belief))

	const n = 8
	got := make([]answers, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			x, err := Open(w.Root, coretypes.Registry(), nil, nil)
			if err != nil {
				errs[i] = err
				return
			}
			defer x.Close()
			if got[i], err = answersOf(x, "bel_7k3m9q"); err != nil {
				errs[i] = err
			}
		}()
	}
	close(start)
	wg.Wait()
	for i := range got {
		if errs[i] != nil {
			t.Fatalf("open %d: %v", i, errs[i])
		}
		if !reflect.DeepEqual(got[i], got[0]) {
			t.Errorf("open %d answered differently:\n%+v\nvs\n%+v", i, got[i], got[0])
		}
	}
	if len(got[0].Dependents) != 1 || got[0].Show == nil {
		t.Errorf("answers look empty: %+v", got[0])
	}
	if _, err := open(t, w).Show("bel_c9d4se"); err != nil {
		t.Errorf("the index lacks the added record: %v", err)
	}
	if left := leftovers(t, w); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestOpenRebuildsACorruptIndex(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	open(t, w).Close()
	if err := os.WriteFile(indexPath(w), []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}
	x := open(t, w)
	if !x.Rebuilt() {
		t.Error("an unreadable index should be rebuilt")
	}
	if _, err := x.Show("bel_7k3m9q"); err != nil {
		t.Error(err)
	}
}

// ignored reports whether a .gitignore of simple patterns covers name.
func ignored(gitignore, name string) bool {
	for _, pat := range strings.Fields(gitignore) {
		if ok, _ := path.Match(pat, name); ok {
			return true
		}
	}
	return false
}

func TestOpenWritesGitignoreOnce(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	open(t, w).Close()
	p := filepath.Join(w.Root, ".loremason", ".gitignore")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	// Every file a build or a crashed one can leave is covered, and the
	// config isn't.
	for _, name := range []string{"index.db", "index.db.123456.tmp", "index.db-journal", "index.db-wal", "lock"} {
		if !ignored(string(data), name) {
			t.Errorf(".gitignore doesn't cover %s:\n%s", name, data)
		}
	}
	if ignored(string(data), "config.yaml") {
		t.Errorf(".gitignore covers config.yaml:\n%s", data)
	}
	if strings.Contains(string(data), "config.yaml") {
		t.Errorf(".gitignore hides the config:\n%s", data)
	}
	if !ignored(string(data), "cache/") {
		t.Errorf(".gitignore doesn't cover the issue cache:\n%s", data)
	}
	if err := os.WriteFile(p, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	open(t, w).Close()
	// An older file without the lock line gets it appended; the user's own
	// lines stay, and a further open adds nothing.
	if data, _ = os.ReadFile(p); string(data) != "mine\nindex.db*\nlock\ncache/\nbuild-stats.jsonl\nruns/\n" {
		t.Errorf("an existing .gitignore was not extended:\n%s", data)
	}
	if err := os.WriteFile(p, []byte("mine\nindex.db*"), 0o644); err != nil {
		t.Fatal(err)
	}
	open(t, w).Close()
	open(t, w).Close()
	if data, _ = os.ReadFile(p); string(data) != "mine\nindex.db*\nlock\ncache/\nbuild-stats.jsonl\nruns/\n" {
		t.Errorf("a missing line wasn't appended once:\n%s", data)
	}
}

func TestOpenWithoutWorkspace(t *testing.T) {
	if _, err := Open(t.TempDir(), coretypes.Registry(), nil, nil); err == nil {
		t.Error("a folder with no workspace opened")
	}
}

func TestOpenWithoutGraphFolder(t *testing.T) {
	w := newWS(t, nil)
	x := open(t, w)
	if got, err := x.Find("anything"); err != nil || len(got) != 0 {
		t.Errorf("Find = %v, %v", got, err)
	}
}

func TestOpenWithoutFTS5(t *testing.T) {
	old := probeFTS5
	t.Cleanup(func() { probeFTS5 = old })
	probeFTS5 = func(db *sql.DB) error { return errors.New("no such module: fts5") }

	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	_, err := Open(w.Root, coretypes.Registry(), nil, nil)
	if err == nil {
		t.Fatal("Open succeeded without FTS5")
	}
	for _, want := range []string{"full-text search (FTS5) is missing", "rebuild mason", "no such module: fts5"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
	if _, serr := os.Stat(indexPath(w)); serr == nil {
		t.Error("an index was left in place")
	}
}

func TestOpenReportsABusyProbeAsItIs(t *testing.T) {
	old := probeFTS5
	t.Cleanup(func() { probeFTS5 = old })
	probeFTS5 = func(db *sql.DB) error { return errors.New("database is locked") }

	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	_, err := Open(w.Root, coretypes.Registry(), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "database is locked") || strings.Contains(err.Error(), "FTS5") {
		t.Errorf("Open = %v; want the busy error, not a missing-FTS5 one", err)
	}
}

func TestProbeFTS5IsSatisfiedByThisBuild(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
}

// ---- Signature ----

func TestSignatureChangesWithTheFiles(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	sig := func() string {
		t.Helper()
		s, err := Signature(w.Root, nil)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := sig()
	if first != sig() {
		t.Error("the signature changed with the files")
	}
	stamp(t, w, "belief/bel_7k3m9q.md")
	touched := sig()
	if touched == first {
		t.Error("a new modification time didn't change the signature")
	}
	put(t, w, "belief/other.md", "x")
	if sig() == touched {
		t.Error("an added file didn't change the signature")
	}
}

func TestSignatureOfNoGraph(t *testing.T) {
	if s, err := Signature(t.TempDir(), nil); err != nil || s != "" {
		t.Errorf("Signature = %q, %v", s, err)
	}
}

// ---- Problems ----

func TestProblemsCountsErrorsNotWarnings(t *testing.T) {
	w := newWS(t, map[string]string{
		"belief/bel_7k3m9q.md": testws.Belief,
		"task/task_9w4hzd.md":  record("task_9w4hzd", "Task", "status: accepted", "relies_on: [bel_zzzzzz]"),
		"belief/broken.md":     "---\nid: [\n---\n",
	})
	x := open(t, w)
	if x.Problems() < 2 {
		t.Errorf("Problems = %d, want the unreadable file and the missing target", x.Problems())
	}
	want := x.Problems()
	x.Close()
	if x = open(t, w); x.Rebuilt() || x.Problems() != want {
		t.Errorf("after reopening: rebuilt %v, Problems = %d, want %d", x.Rebuilt(), x.Problems(), want)
	}
	got, err := x.Show("task_9w4hzd")
	if err != nil || got.Title != "Task" {
		t.Errorf("a graph with errors still answers: %+v, %v", got, err)
	}
}

func TestProblemsOfACleanWorkspace(t *testing.T) {
	x := open(t, workedExample(t))
	if x.Problems() != 0 {
		t.Errorf("Problems = %d, want 0", x.Problems())
	}
}

func TestConnectOpensARelativePath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.db"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	db, err := connect(filepath.Join(".", "sub", "..", "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE t (a)`); err != nil {
		t.Fatalf("a relative path with .. should open the file: %v", err)
	}
	if info, err := os.Stat(filepath.Join(dir, "x.db")); err != nil || info.Size() == 0 {
		t.Errorf("the table wasn't written to ./x.db: %v", err)
	}
}

func TestSignatureIgnoresAllowedFiles(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	allowed := graph.Allowed{"*.comments.json"}
	sig := func() string {
		t.Helper()
		s, err := Signature(w.Root, allowed)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := sig()
	put(t, w, "belief/bel_7k3m9q.md.comments.json", "{}")
	if sig() != first {
		t.Error("adding an allowed file changed the signature")
	}
	put(t, w, "belief/bel_7k3m9q.md.comments.json", "{\"a\":1}")
	if sig() != first {
		t.Error("editing an allowed file changed the signature")
	}
	put(t, w, "belief/notes.txt", "x")
	if sig() == first {
		t.Error("adding a file that isn't allowed didn't change the signature")
	}
}

func TestSignatureAgreesWithLoadAboutWhatIsAllowed(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	allowed := graph.Allowed{"*.comments.json"}
	sig := func() string {
		t.Helper()
		s, err := Signature(w.Root, allowed)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := sig()
	put(t, w, "x.comments.json", "{}") // outside a type folder: reported, so signed
	second := sig()
	if second == first {
		t.Error("a top-level file matching an allowed name didn't change the signature")
	}
	if err := os.MkdirAll(w.Path("belief/y.comments.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, w, "belief/y.comments.json/inner.txt", "x") // inside a folder: reported, so signed
	third := sig()
	if third == second {
		t.Error("a file inside a folder named like an allowed file didn't change the signature")
	}
	if err := os.Symlink(w.Path("nowhere"), w.Path("belief/z.comments.json")); err != nil {
		t.Skip(err)
	}
	if sig() == third {
		t.Error("a dangling symlink matching an allowed name didn't change the signature")
	}
}

func TestOpenWithAllowedFilesHasNoProblemsAndDoesNotRebuildOnTheirEdit(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	allowed := graph.Allowed{"*.comments.json"}
	put(t, w, "belief/bel_7k3m9q.md.comments.json", "{}")
	openAllowed := func() *Index {
		t.Helper()
		x, err := Open(w.Root, coretypes.Registry(), allowed, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { x.Close() })
		return x
	}
	x := openAllowed()
	if x.Problems() != 0 {
		t.Errorf("Problems = %d, want 0", x.Problems())
	}
	x.Close()
	put(t, w, "belief/bel_7k3m9q.md.comments.json", "{\"a\":1}")
	if x = openAllowed(); x.Rebuilt() || x.Problems() != 0 {
		t.Errorf("after editing an allowed file: rebuilt %v, Problems = %d", x.Rebuilt(), x.Problems())
	}
}

func TestOpenRebuildsWhenWhatIsObservedChanges(t *testing.T) {
	const url = "https://github.com/o/r/issues/1"
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	f := observetest.New()
	if !openFake(t, w, f).Rebuilt() {
		t.Fatal("the first open didn't build")
	}
	f.Set(url, "T", "B", "open")
	if !openFake(t, w, f).Rebuilt() {
		t.Error("a new copy didn't rebuild the index")
	}
	if openFake(t, w, f).Rebuilt() {
		t.Error("an open with no change rebuilt the index")
	}
	f.Set(url, "T", "B", "open") // the same copy set again
	if openFake(t, w, f).Rebuilt() {
		t.Error("the same copy set again rebuilt the index")
	}
	f.Set(url, "T2", "B", "open")
	if !openFake(t, w, f).Rebuilt() {
		t.Error("an edited issue didn't rebuild the index")
	}
}

func TestReadMetaWithoutTheObservedRowIsNotOK(t *testing.T) {
	w := newWS(t, map[string]string{"belief/bel_7k3m9q.md": testws.Belief})
	open(t, w).Close()
	db, err := sql.Open("sqlite", indexPath(w))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM meta WHERE key = 'observed'`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, ok := readMeta(indexPath(w)); ok {
		t.Error("readMeta accepted an index with no observed row")
	}
	if !open(t, w).Rebuilt() {
		t.Error("an index with no observed row wasn't rebuilt")
	}
}
