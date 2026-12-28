package check

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

var update = flag.Bool("update", false, "rewrite each fixture's want.txt with what the check reports")

// run checks a workspace and returns its diagnostics, one per line.
func run(t *testing.T, root string) (*Result, string) {
	t.Helper()
	res, err := Run(root, coretypes.Registry(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Records == 0 {
		t.Fatalf("%s holds no records", root)
	}
	return res, lines(res.Diagnostics)
}

// lines writes diagnostics one per line.
func lines(ds diag.List) string {
	var out strings.Builder
	for _, d := range ds {
		out.WriteString(d.String() + "\n")
	}
	return out.String()
}

// Each folder in testdata/check, at the top of the repo, is a workspace for
// one rule. Its want.txt holds every diagnostic the check reports there,
// RequiredLinks' included, with no provider.
func TestFixtures(t *testing.T) {
	dirs, _ := filepath.Glob("../../testdata/check/*")
	if len(dirs) < 10 {
		t.Fatalf("only %d fixtures found", len(dirs))
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			res, _ := run(t, dir)
			ds := append(diag.List{}, res.Diagnostics...)
			ds = append(ds, HeldFilesOnDisk(Disk{Workspace: os.DirFS(dir)}, res.Graph)...)
			ds = append(ds, RequiredLinks(res.Graph, nil)...)
			ds.Sort()
			got := lines(ds)
			path := filepath.Join(dir, "want.txt")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestWorkedExampleIsValid(t *testing.T) {
	if _, got := run(t, "../../testdata/worked-example"); got != "" {
		t.Error(got)
	}
}

func TestUnreadableFileIsReportedAndTheRestChecked(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read anything")
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/worked-example")); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(root, "graph", "belief", "bel_7k3m9q.md")
	os.Chmod(locked, 0)
	t.Cleanup(func() { os.Chmod(locked, 0o644) })
	if _, got := run(t, root); got != "graph/belief/bel_7k3m9q.md:1: error: can't read: permission denied\n" {
		t.Errorf("got:\n%s", got)
	}
}

func TestSymlinksAreFollowed(t *testing.T) {
	elsewhere, root := t.TempDir(), t.TempDir()
	if err := os.CopyFS(elsewhere, os.DirFS("../../testdata/worked-example")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(elsewhere, "graph"), filepath.Join(root, "graph")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	// A record that is itself a link, under its own ID.
	os.Rename(filepath.Join(elsewhere, "graph", "belief", "bel_c9d4se.md"), filepath.Join(elsewhere, "kept.md"))
	os.Symlink(filepath.Join(elsewhere, "kept.md"), filepath.Join(elsewhere, "graph", "belief", "bel_c9d4se.md"))
	if res, got := run(t, root); res.Records != 25 || got != "" {
		t.Errorf("%d records:\n%s", res.Records, got)
	}
}

func TestBrokenIgnoresContentDiagnostics(t *testing.T) {
	var ds diag.List
	ds.Contentf(diag.Pos{Path: "graph/task/task_a1a1a1.md", Line: 7}, "content")
	ds.Errorf(diag.Pos{Path: "graph/task/task_b2b2b2.md", Line: 1}, "broken")
	got := (&Result{Diagnostics: ds}).Broken()
	if got["graph/task/task_a1a1a1.md"] || !got["graph/task/task_b2b2b2.md"] || len(got) != 1 {
		t.Errorf("Broken = %v", got)
	}
}

func TestHeldFilePathErrorsBreakTheFile(t *testing.T) {
	res, _ := run(t, "../../testdata/check/held-file-paths")
	broken := res.Broken()
	if !broken["graph/artifact/art_000001.md"] {
		t.Errorf("art_000001 isn't broken: %v", broken)
	}
	if broken["graph/artifact/art_000006.md"] {
		t.Errorf("art_000006 is broken: %v", broken)
	}
}

func TestAboutNamesOneRecordsDiagnostics(t *testing.T) {
	w := testws.New(t, map[string]string{
		"plan/plan_a1a1a1.md": rec("plan_a1a1a1", "One", "status: accepted"),
		"plan/plan_b2b2b2.md": rec("plan_b2b2b2", "Two", "status: nonsense"),
	})
	res, _ := run(t, w.Root)
	path, ds, err := res.About(Disk{}, "plan_a1a1a1")
	if err != nil || path != "graph/plan/plan_a1a1a1.md" || len(ds) != 0 {
		t.Errorf("clean record: %q, %v, %v", path, ds, err)
	}
	path, ds, err = res.About(Disk{}, "plan_b2b2b2")
	if err != nil || path != "graph/plan/plan_b2b2b2.md" || len(ds) == 0 {
		t.Fatalf("bad record: %q, %v, %v", path, ds, err)
	}
	for _, d := range ds {
		if d.Path != path {
			t.Errorf("diagnostic at another file: %s", d)
		}
	}
	if errs, _ := ds.Count(); errs == 0 {
		t.Errorf("no errors in %v", ds)
	}
}

// A header that never loaded is still found by its ID, since the graph keeps
// the record under its file's name.
func TestAboutFindsARecordWithABrokenHeader(t *testing.T) {
	w := testws.New(t, map[string]string{
		"plan/plan_a1a1a1.md": rec("plan_a1a1a1", "One", "status: accepted"),
		"plan/plan_b2b2b2.md": "---\nid: plan_b2b2b2\ntitle: Two\nstatus: accepted\ncreated: 2026-11-22\n\nBody with no closing line.\n",
	})
	res, _ := run(t, w.Root)
	path, ds, err := res.About(Disk{}, "plan_b2b2b2")
	if err != nil || path != "graph/plan/plan_b2b2b2.md" || len(ds) == 0 {
		t.Errorf("%q, %v, %v", path, ds, err)
	}
}

func TestAboutFindsARecordByAliasAndASubrecordByItsParentAndLocalName(t *testing.T) {
	w := testws.New(t, map[string]string{
		"plan/plan_a1a1a1.md":  rec("plan_a1a1a1", "One", "status: accepted", "aliases: [old/P-1]"),
		"belief/bel_7k3m9q.md": rec("bel_7k3m9q", "Claim", "support:", "  - {id: s1}"),
		"belief/bel_8k4n0r.md": rec("bel_8k4n0r", "Other", "status: nonsense"),
	})
	res, _ := run(t, w.Root)
	for name, want := range map[string]string{
		"old/P-1":       "graph/plan/plan_a1a1a1.md",
		"bel_7k3m9q/s1": "graph/belief/bel_7k3m9q.md",
	} {
		if path, _, err := res.About(Disk{}, name); err != nil || path != want {
			t.Errorf("%s: %q, %v; want %s", name, path, err, want)
		}
	}
}

func TestAboutUnknownName(t *testing.T) {
	w := testws.New(t, map[string]string{"plan/plan_a1a1a1.md": rec("plan_a1a1a1", "One", "status: accepted")})
	res, _ := run(t, w.Root)
	for _, name := range []string{"plan_a1a1a2", "plan_zzzzzz", "nothing"} {
		if _, _, err := res.About(Disk{}, name); err == nil || !strings.Contains(err.Error(), "no record is called") {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, _, err := res.About(Disk{}, "plan_a1a1a2")
	if !strings.Contains(err.Error(), "did you mean") {
		t.Errorf("no suggestion: %v", err)
	}
}

func TestAboutRefusesANameWithARevision(t *testing.T) {
	w := testws.New(t, map[string]string{"plan/plan_a1a1a1.md": rec("plan_a1a1a1", "One", "status: accepted")})
	res, _ := run(t, w.Root)
	_, _, err := res.About(Disk{}, "plan_a1a1a1@r7")
	if err == nil || !strings.Contains(err.Error(), "`plan_a1a1a1@r7` names a revision; name the record, `plan_a1a1a1`") {
		t.Errorf("got %v", err)
	}
}

// Only the record's own held files are reported, with its other diagnostics.
func TestAboutAddsTheRecordsHeldFileProblems(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/gone.pdf", testws.SumHex([]byte("x"))),
		"artifact/art_b2b2b2.md": heldRecord("art_b2b2b2", "datasheets/also-gone.pdf", testws.SumHex([]byte("x"))),
	})
	res, _ := run(t, w.Root)
	_, ds, err := res.About(Disk{Workspace: fstest.MapFS{}}, "art_a1a1a1")
	if err != nil || len(ds) != 1 || !strings.Contains(ds[0].String(), "no file at datasheets/gone.pdf") {
		t.Errorf("%v, %v", lines(ds), err)
	}
}

// About reads the record's own held file and the files its links hold, and no
// other held file.
func TestAboutReadsOnlyTheHeldFilesItNeeds(t *testing.T) {
	sum := testws.SumHex([]byte("x"))
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/a.pdf", sum),
		"artifact/art_b2b2b2.md": heldRecord("art_b2b2b2", "datasheets/b.pdf", sum),
		"artifact/art_c3c3c3.md": heldRecord("art_c3c3c3", "datasheets/c.pdf", sum),
		"part/part_d4d4d4.md":    heldPartCiting("part_d4d4d4", "art_a1a1a1"),
	})
	res, _ := run(t, w.Root)
	for _, c := range []struct {
		name string
		want []string
	}{
		{"part_d4d4d4", []string{"stat datasheets/a.pdf", "open datasheets/a.pdf"}},
		{"art_b2b2b2", []string{"stat datasheets/b.pdf", "open datasheets/b.pdf"}},
	} {
		r := &recordingFS{}
		if _, _, err := res.About(Disk{Workspace: r}, c.name); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(r.asked, c.want) {
			t.Errorf("About(%s) read %v, want %v", c.name, r.asked, c.want)
		}
	}
}

// The held-file problems of a linked record's file are reported with the
// record's own.
func TestAboutReportsALinkedArtifactsHeldFileProblems(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": heldRecord("art_a1a1a1", "datasheets/gone.pdf", testws.SumHex([]byte("x"))),
		"part/part_d4d4d4.md":    heldPartCiting("part_d4d4d4", "art_a1a1a1"),
	})
	res, _ := run(t, w.Root)
	_, ds, err := res.About(Disk{Workspace: fstest.MapFS{}}, "part_d4d4d4")
	if err != nil || !strings.Contains(lines(ds), "warning: no file at datasheets/gone.pdf") {
		t.Errorf("%v, %v", lines(ds), err)
	}
}

// A link that names no record adds no held file, and its own error is shown.
func TestAboutSkipsALinkThatNamesNoRecord(t *testing.T) {
	w := testws.New(t, map[string]string{"part/part_d4d4d4.md": heldPartCiting("part_d4d4d4", "art_zzzzzz")})
	res, _ := run(t, w.Root)
	path, ds, err := res.About(Disk{Workspace: fstest.MapFS{}}, "part_d4d4d4")
	if err != nil || path != "graph/part/part_d4d4d4.md" || !strings.Contains(lines(ds), "art_zzzzzz") {
		t.Errorf("%q, %v, %v", path, lines(ds), err)
	}
}

// Graph warns only at the later file; About shows the pair from either record.
func TestAboutShowsADuplicateFromEitherSide(t *testing.T) {
	part := func(id, maker string) string {
		return "---\nid: " + id + "\ntitle: A part\nmanufacturer: " + maker + "\npart_number: AC100\nlifecycle: active\ndatasheets: []\ncreated: 2026-11-22\n---\n"
	}
	w := testws.New(t, map[string]string{
		"part/part_a1a1a1.md": part("part_a1a1a1", "Acme"),
		"part/part_b2b2b2.md": part("part_b2b2b2", "ACME"),
	})
	res, all := run(t, w.Root)
	if n := strings.Count(all, "same manufacturer and part_number"); n != 1 {
		t.Errorf("the whole list holds %d warnings:\n%s", n, all)
	}
	for name, other := range map[string]string{"part_a1a1a1": "part_b2b2b2", "part_b2b2b2": "part_a1a1a1"} {
		path, ds, err := res.About(Disk{}, name)
		if err != nil {
			t.Fatal(err)
		}
		var found []diag.Diagnostic
		for _, d := range ds {
			if strings.Contains(d.String(), "same manufacturer and part_number") {
				found = append(found, d)
			}
		}
		want := path + ":4: warning: same manufacturer and part_number as " + other + "; if they're the same thing, use that record instead"
		if len(found) != 1 || found[0].String() != want {
			t.Errorf("About(%s) = %v, want %q", name, found, want)
		}
	}
}
