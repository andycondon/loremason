package pluginlint

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"
	"testing/fstest"
)

// ---- readProfile ----

func TestReadProfileOnlyAtTheRoot(t *testing.T) {
	p, err := readProfile(tree(map[string]string{".mason-lint.yaml": "version: 1\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p, &profileFile{}) {
		t.Errorf("profile = %+v, want empty", p)
	}
	for _, path := range []string{"", ".loremason/.mason-lint.yaml", ".loremason/mason-lint.yaml", "sub/.mason-lint.yaml", ".mason-lint.yml", ".Mason-Lint.yaml"} {
		files := map[string]string{"other.txt": "x"}
		if path != "" {
			files[path] = "version: 1\n"
		}
		if _, err := readProfile(tree(files)); !errors.Is(err, ErrNoProfile) {
			t.Errorf("only %q: err = %v, want ErrNoProfile", path, err)
		}
	}
}

// A profile that is a symlink to nothing, or a looping one, is there but
// can't be read: an error, not ErrNoProfile.
func TestReadProfileALinkThatLeadsNowhere(t *testing.T) {
	for _, target := range []string{"missing.yaml", ProfilePath} {
		fsys := symlinked(t, nil, map[string]string{ProfilePath: target})
		_, err := readProfile(fsys)
		if errors.Is(err, ErrNoProfile) || err == nil || err.Error() != ".mason-lint.yaml is a symlink that leads to no file" {
			t.Errorf("link to %s: err = %v, want \".mason-lint.yaml is a symlink that leads to no file\"", target, err)
		}
	}
}

// A profile that is there but isn't a regular file, such as a named pipe, is
// refused, not read.
func TestReadProfileNotARegularFile(t *testing.T) {
	_, err := readProfile(fstest.MapFS{ProfilePath: {Mode: fs.ModeNamedPipe}})
	if errors.Is(err, ErrNoProfile) || err == nil || err.Error() != ".mason-lint.yaml isn't a regular file" {
		t.Errorf("err = %v, want \".mason-lint.yaml isn't a regular file\"", err)
	}
}

func TestReadProfileAFolderOfItsName(t *testing.T) {
	fsys := tree(map[string]string{".mason-lint.yaml/version.yaml": "version: 1\n"})
	_, err := readProfile(fsys)
	if err == nil || errors.Is(err, ErrNoProfile) || err.Error() != ".mason-lint.yaml is a folder, not a file" {
		t.Errorf("err = %v, want one saying it is a folder", err)
	}
}

func TestReadProfileRefusesYAMLItCantHold(t *testing.T) {
	cases := []struct {
		name, src string
		n, line   int // refusal count (0: any), a line a refusal is at (0: any)
	}{
		{"unclosed list", "version: 1\nscan: [\n", 1, 0},
		{"duplicate key", "version: 1\nversion: 1\n", 0, 2},
		{"alias", "version: 1\na: &x 1\nb: *x\n", 0, 2},
		{"not a mapping", "- a\n", 1, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := readProfile(tree(map[string]string{ProfilePath: c.src}))
			rs := refusalsOf(t, err)
			if c.n > 0 && len(rs) != c.n {
				t.Errorf("got %d refusals, want %d: %v", len(rs), c.n, rs)
			}
			if len(rs) == 0 {
				t.Fatal("no refusals")
			}
			for _, r := range rs {
				if r.Kind != RefusedYAML {
					t.Errorf("kind = %v, want RefusedYAML", r.Kind)
				}
			}
			if c.line > 0 && !hasLine(rs, c.line) {
				t.Errorf("no refusal at line %d: %v", c.line, rs)
			}
		})
	}
}

// hasLine reports whether any refusal is at line.
func hasLine(rs []Refusal, line int) bool {
	for _, r := range rs {
		if r.Line == line {
			return true
		}
	}
	return false
}

func TestReadProfileVersion(t *testing.T) {
	for _, src := range []string{"version: 1\n", "# a profile\n\nversion: 1\nscan: []\n"} {
		if _, err := readProfile(tree(map[string]string{ProfilePath: src})); err != nil {
			t.Errorf("%q: %v", src, err)
		}
	}
	refused := []struct {
		src  string
		line int
	}{
		{"", 1}, {"# only a comment\n", 1}, {"scan: []\nversion: 1\n", 1}, {"version: 2\n", 1},
		{"version: \"1\"\n", 1}, {"version: 1.0\n", 1}, {"version:\n", 1}, {"\n\nscan: []\n", 3},
	}
	for _, c := range refused {
		_, err := readProfile(tree(map[string]string{ProfilePath: c.src}))
		rs := refusalsOf(t, err)
		if len(rs) != 1 || rs[0].Kind != RefusedVersion || rs[0].Line != c.line {
			t.Errorf("%q: refusals = %v, want one RefusedVersion at line %d", c.src, rs, c.line)
		}
	}
}

func TestReadProfileRefusesASchemaMismatch(t *testing.T) {
	cases := []struct {
		name, src string
		line      int
	}{
		{"extra key", "version: 1\nextra: x\n", 2},
		{"target names a plugin", "version: 1\nrules:\n  - source: north\n    target: south:x\n    may_not_name: [agents]\n", 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := readProfile(tree(map[string]string{ProfilePath: c.src}))
			rs := refusalsOf(t, err)
			found := false
			for _, r := range rs {
				if r.Kind != RefusedSchema {
					t.Errorf("kind = %v, want RefusedSchema", r.Kind)
				}
				found = found || r.Line == c.line
			}
			if !found {
				t.Errorf("no refusal at line %d: %v", c.line, rs)
			}
		})
	}
	t.Run("ordered by line", func(t *testing.T) {
		src := "version: 1\nzzz: 1\nrules:\n  - source: Bad\n    target: south\n    may_not_name: [agents]\n"
		_, err := readProfile(tree(map[string]string{ProfilePath: src}))
		rs := refusalsOf(t, err)
		if len(rs) < 2 {
			t.Fatalf("want at least two refusals, got %v", rs)
		}
		for i := 1; i < len(rs); i++ {
			if rs[i].Line < rs[i-1].Line {
				t.Errorf("refusals out of order: %v", rs)
			}
		}
	})
}

// ---- versionRefusal ----

// versionRefusal is covered through readProfile by TestReadProfileVersion.

// ---- decodeProfile ----

func TestDecodeProfile(t *testing.T) {
	got, err := readProfile(tree(map[string]string{ProfilePath: fullProfile}))
	if err != nil {
		t.Fatal(err)
	}
	want := &profileFile{
		scan:       []ScanEntry{{"README.md", 3}, {"docs/**/*.md", 4}},
		notPlugins: []string{"file"},
		groups: []groupFile{
			{nameAt: nameAt{"north", 7}, listed: []nameAt{{"alpha", 7}, {"beta", 7}}},
			{nameAt: nameAt{"south", 8}, rest: true},
		},
		rules: []ruleFile{
			{number: 1, line: 10, source: nameAt{"north", 10}, target: nameAt{"south", 11}, mayNotName: ItemKinds{Agents: true}},
			{number: 2, line: 13, source: nameAt{"alpha:one", 13}, target: nameAt{"south", 14}, mayNotName: ItemKinds{Skills: true, Agents: true}},
		},
		tables: []Table{{File: "README.md", Header: "Plugin", Lists: TableOfPlugins, Line: 17}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("profile = %+v\nwant %+v", got, want)
	}
}

func TestDecodeProfileTableKindsAndEmptyGroup(t *testing.T) {
	src := "version: 1\ngroups:\n  east: []\ntables:\n  - file: a.md\n    header: Skill\n    lists: skills\n  - file: b.md\n    header: Agent\n    lists: agents\n"
	got, err := readProfile(tree(map[string]string{ProfilePath: src}))
	if err != nil {
		t.Fatal(err)
	}
	want := &profileFile{
		groups: []groupFile{{nameAt: nameAt{"east", 3}}},
		tables: []Table{
			{File: "a.md", Header: "Skill", Lists: TableOfSkills, Line: 5},
			{File: "b.md", Header: "Agent", Lists: TableOfAgents, Line: 8},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("profile = %+v\nwant %+v", got, want)
	}
}
