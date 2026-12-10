package schema_test

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/sparky/sparkytest"
)

var update = flag.Bool("update", false, "rewrite testdata with what the tests write")

var goldenTime = time.Date(2026, 11, 25, 9, 30, 0, 0, time.FixedZone("", -5*3600))

// Titles that YAML could misread, plus one long enough to tempt it to wrap.
var titles = []string{
	"X", "日本語 one", "日本語 two", "!!!", "42", "true", "2026-11-22", "a: b", "# not a comment", `"quoted" and 'single'`,
	"[list]", "{title} {today}", "日本語", "- dash", "@at", strings.Repeat("long title ", 30) + "end",
}

// TestNewChainWritesItsGolden pins the text of a new chain with no links, as
// the core pins its own types.
func TestNewChainWritesItsGolden(t *testing.T) {
	typ, err := sparkytest.Registry(t).Find("chain")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	created, err := graph.Create(root, typ, "Reading files: safely", goldenTime, graph.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, created.Path))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.ReplaceAll(string(data), created.ID, typ.Prefix+"_000000")
	golden := filepath.Join("testdata", "new", "chain.md")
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
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A chain made by graph.Create passes every check.
func TestNewChainPassesEveryCheck(t *testing.T) {
	reg := sparkytest.Registry(t)
	w := testws.NewWith(t, reg, nil)
	typ := reg.Types["chain"]
	for _, title := range titles {
		created, err := graph.Create(w.Root, typ, title, time.Now(), graph.CreateOptions{})
		if err != nil {
			t.Fatalf("chain %q: %v", title, err)
		}
		rel := created.Path
		if !regexp.MustCompile(`^graph/` + typ.Folder() + `/` + typ.Prefix + `_[0-9a-z]{6}\.md$`).MatchString(rel) {
			t.Errorf("chain was written to %s", rel)
		}
		r, errs := record.Parse([]byte(w.Read(strings.TrimPrefix(rel, "graph/"))))
		if len(errs) > 0 || r.Data["title"] != title {
			t.Fatalf("chain %q: %v", title, errs)
		}
	}
	res, err := check.Run(w.Root, reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := lines(res.Diagnostics); got != "" {
		t.Errorf("new chains aren't valid:\n%s", got)
	}
}

// lines writes diagnostics one per line.
func lines(ds diag.List) string {
	var out strings.Builder
	for _, d := range ds {
		out.WriteString(d.String() + "\n")
	}
	return out.String()
}

// Each folder in testdata/check is a workspace for one rule. Its want.txt
// holds every diagnostic the check reports there.
func TestCheckFixtures(t *testing.T) {
	dirs, _ := filepath.Glob("testdata/check/*")
	if len(dirs) == 0 {
		t.Fatal("no fixtures found")
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			res, err := check.Run(dir, sparkytest.Registry(t), nil)
			if err != nil {
				t.Fatal(err)
			}
			if res.Records == 0 {
				t.Fatalf("%s holds no records", dir)
			}
			ds := append(diag.List{}, res.Diagnostics...)
			ds = append(ds, check.HeldFilesOnDisk(check.Disk{Workspace: os.DirFS(dir)}, res.Graph)...)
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
