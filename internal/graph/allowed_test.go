package graph

import (
	"os"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws/coretypes"
	"go.yaml.in/yaml/v3"
)

func TestAllowedHas(t *testing.T) {
	a := Allowed{"*.comments.json", "scratch-?.txt"}
	for name, want := range map[string]bool{
		"task_abc123.md.comments.json": true,
		"scratch-1.txt":                true,
		"notes.txt":                    false,
		"task_abc123.md":               false,
		"x.md":                         false,
	} {
		if got := a.Has(name); got != want {
			t.Errorf("Has(%q) = %v, want %v", name, got, want)
		}
	}
	if Allowed(nil).Has("task_abc123.md.comments.json") {
		t.Error("a nil list allowed a file")
	}
}

func TestAllowedCheck(t *testing.T) {
	if err := (Allowed{"*.comments.json", "a?b"}).Check(); err != nil {
		t.Errorf("good patterns refused: %v", err)
	}
	for _, p := range []string{"[", "*.md", "review/*"} {
		if err := (Allowed{"ok.txt", p}).Check(); err == nil || !strings.Contains(err.Error(), `"`+p+`"`) {
			t.Errorf("pattern %q: got %v", p, err)
		}
	}
}

func TestLoadSkipsAllowedFilesAndReadsTheRecord(t *testing.T) {
	root := t.TempDir()
	write(t, root+"/graph/belief/bel_7k3m9q.md", file("bel_7k3m9q"))
	write(t, root+"/graph/belief/bel_7k3m9q.md.comments.json", "{}")
	write(t, root+"/graph/belief/notes.txt", "notes")
	g, ds, err := Load(root, coretypes.Registry(), Allowed{"*.comments.json"})
	if err != nil {
		t.Fatal(err)
	}
	if g.Node("bel_7k3m9q") == nil {
		t.Error("the record wasn't read")
	}
	if got := lines(ds); got != "graph/belief/notes.txt:1: error: only record files (<id>.md) belong here" {
		t.Errorf("diagnostics:\n%s", got)
	}
}

func TestLoadWithoutAnAllowListReportsEveryStrayFile(t *testing.T) {
	root := t.TempDir()
	write(t, root+"/graph/belief/bel_7k3m9q.md.comments.json", "{}")
	_, ds := loadRoot(t, root)
	if got := lines(ds); got != "graph/belief/bel_7k3m9q.md.comments.json:1: error: only record files (<id>.md) belong here" {
		t.Errorf("diagnostics:\n%s", got)
	}
}

func TestAllowedNeverHasARecordFile(t *testing.T) {
	for _, a := range []Allowed{{"*"}, {"task_*"}, {"*.md*"}} {
		if a.Has("task_abc123.md") {
			t.Errorf("%v allowed a record file", a)
		}
	}
	if !(Allowed{"*"}).Has("notes.txt") {
		t.Error("* didn't allow notes.txt")
	}
}

func TestLoadWithAnAllowEverythingPatternStillReadsRecords(t *testing.T) {
	root := t.TempDir()
	write(t, root+"/graph/belief/bel_7k3m9q.md", file("bel_7k3m9q"))
	write(t, root+"/graph/belief/notes.txt", "x")
	g, ds, err := Load(root, coretypes.Registry(), Allowed{"*"})
	if err != nil {
		t.Fatal(err)
	}
	if g.Node("bel_7k3m9q") == nil || len(ds) != 0 {
		t.Errorf("record read: %v, diagnostics:\n%s", g.Node("bel_7k3m9q") != nil, lines(ds))
	}
}

func TestAllowedFilesOutsideATypeFolderAndFoldersAreStillReported(t *testing.T) {
	root := t.TempDir()
	write(t, root+"/graph/x.comments.json", "{}")
	write(t, root+"/graph/belief/x.comments.json/inner.txt", "x")
	_, ds, err := Load(root, coretypes.Registry(), Allowed{"*.comments.json"})
	if err != nil {
		t.Fatal(err)
	}
	want := "graph/belief/x.comments.json:1: error: records aren't kept in folders inside a type's folder\n" +
		"graph/x.comments.json:1: error: records are kept in a folder named after their type, such as graph/belief/"
	ds.Sort()
	if got := lines(ds); got != want {
		t.Errorf("diagnostics:\n%s", got)
	}
}

func TestAllowedDanglingSymlinkIsStillReported(t *testing.T) {
	root := t.TempDir()
	write(t, root+"/graph/belief/bel_7k3m9q.md", file("bel_7k3m9q"))
	if err := os.Symlink(root+"/nowhere", root+"/graph/belief/x.comments.json"); err != nil {
		t.Skip(err)
	}
	_, ds, err := Load(root, coretypes.Registry(), Allowed{"*.comments.json"})
	if err != nil {
		t.Fatal(err)
	}
	if got := lines(ds); got != "graph/belief/x.comments.json:1: error: only record files (<id>.md) belong here" {
		t.Errorf("diagnostics:\n%s", got)
	}
}

func TestAllowedYAMLWantsAList(t *testing.T) {
	var ok struct{ Allow Allowed }
	if err := yaml.Unmarshal([]byte("allow: [a, b]"), &ok); err != nil || len(ok.Allow) != 2 {
		t.Errorf("list: %v, %v", ok.Allow, err)
	}
	for _, in := range []string{"allow: \"*.json\"", "allow: {a: b}", "allow: [[a]]"} {
		var v struct{ Allow Allowed }
		err := yaml.Unmarshal([]byte(in), &v)
		if err == nil || !strings.Contains(err.Error(), "`allow` should be a list of file name patterns") || strings.Contains(err.Error(), "Allowed") {
			t.Errorf("%s: got %v", in, err)
		}
	}
}
