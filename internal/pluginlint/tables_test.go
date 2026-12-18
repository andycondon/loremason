package pluginlint

import "testing"

// ---- ReadTables ----

func TestReadTablesMapped(t *testing.T) {
	profile := `version: 1
tables:
  - file: README.md
    header: Skill
    lists: skills
  - file: README.md
    header: Agent
    lists: agents
  - file: ./docs/x.md
    header: Plugin
    lists: plugins
  - file: gone.md
    header: Plugin
    lists: plugins
  - file: Readme.md
    header: Skill
    lists: skills
`
	fsys := tree(shipping([]string{"alpha"}, map[string]string{
		ProfilePath: profile,
		"README.md": "# R\n\n| Skill | x |\n|---|---|\n| `a:s1` | y |\n\n| Skill | z |\n|---|---|\n| `a:s2` | y |\n",
		"docs/x.md": "| Plugin | Brings |\n|---|---|\n| `a` | b |\n",
	}))
	r, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	p, err := LoadProfile(fsys, r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadTables(fsys, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("got %d mapped tables, want 5", len(got))
	}
	if !got[0].File || got[0].Found == nil || got[0].Found.Line != 3 {
		t.Errorf("first = %+v", got[0])
	}
	if !got[1].File || got[1].Found != nil {
		t.Errorf("missing header = %+v", got[1])
	}
	if got[2].Entry.File != "docs/x.md" || !got[2].File || got[2].Found == nil {
		t.Errorf("cleaned path = %+v", got[2])
	}
	if got[3].File || got[3].Found != nil {
		t.Errorf("gone = %+v", got[3])
	}
	if got[4].File || got[4].Found != nil {
		t.Errorf("exact case = %+v", got[4])
	}
}

func TestReadTablesWithoutProfile(t *testing.T) {
	fsys := tree(nil)
	for _, p := range []*Profile{nil, {}} {
		if got, err := ReadTables(fsys, p); got != nil || err != nil {
			t.Errorf("ReadTables(%+v) = %v, %v; want nil, nil", p, got, err)
		}
	}
}
