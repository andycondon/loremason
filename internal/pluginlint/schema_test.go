package pluginlint

import (
	"testing"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/record"
)

// ---- profileSchema ----

func TestProfileSchemaCompiles(t *testing.T) {
	if _, err := profileSchema(); err != nil {
		t.Fatal(err)
	}
}

// ---- schemaRefusals ----

func TestSchemaAcceptsAFullProfile(t *testing.T) {
	for _, text := range []string{fullProfile, "version: 1\n", "version: 1\ngroups:\n  east: []\n"} {
		m, data, errs := record.ParseDocument([]byte(text))
		if len(errs) > 0 {
			t.Fatalf("parse %q: %v", text, errs)
		}
		got, err := schemaRefusals(m, data)
		if err != nil || len(got) > 0 {
			t.Errorf("schemaRefusals(%q) = %v, %v; want none", text, got, err)
		}
	}
}

func TestSchemaRefusals(t *testing.T) {
	rule := func(tail string) string {
		return "version: 1\nrules:\n  - source: north\n    target: south\n    may_not_name: " + tail + "\n"
	}
	for _, c := range []struct {
		name, text string
		want       int
	}{
		{"unknown key", "version: 1\nextra: x\n", 2},
		{"empty scan path", "version: 1\nscan: [\"\"]\n", 2},
		{"uppercase not_plugins", "version: 1\nnot_plugins: [File]\n", 2},
		{"group not a list", "version: 1\ngroups:\n  north: other\n", 3},
		{"uppercase group name", "version: 1\ngroups:\n  North: [alpha]\n", 3},
		{"uppercase plugin name", "version: 1\ngroups:\n  north: [Alpha]\n", 3},
		{"groups a list", "version: 1\ngroups: [north]\n", 2},
		{"rule without target", "version: 1\nrules:\n  - source: north\n    may_not_name: [agents]\n", 3},
		{"rule extra key", "version: 1\nrules:\n  - source: north\n    target: south\n    may_not_name: [agents]\n    allow: true\n", 6},
		{"source with two colons", "version: 1\nrules:\n  - source: a:b:c\n    target: south\n    may_not_name: [agents]\n", 3},
		{"target not a group", "version: 1\nrules:\n  - source: north\n    target: south:x\n    may_not_name: [agents]\n", 4},
		{"may_not_name empty", rule("[]"), 5},
		{"may_not_name unknown", rule("[hooks]"), 5},
		{"may_not_name repeated", rule("[skills, skills]"), 5},
		{"table without header", "version: 1\ntables:\n  - file: README.md\n    lists: plugins\n", 3},
		{"table lists unknown", "version: 1\ntables:\n  - file: README.md\n    header: Plugin\n    lists: commands\n", 5},
		{"wrong version", "version: 2\n", 1},
		{"no version", "scan: []\n", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, data, errs := record.ParseDocument([]byte(c.text))
			if len(errs) > 0 {
				t.Fatalf("parse: %v", errs)
			}
			got, err := schemaRefusals(m, data)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) == 0 {
				t.Fatal("no refusals")
			}
			found := c.want == 0
			for _, r := range got {
				if r.Kind != RefusedSchema || r.Path != ProfilePath {
					t.Errorf("refusal %+v: want kind RefusedSchema at %s", r, ProfilePath)
				}
				if r.Line == c.want {
					found = true
				}
			}
			if !found {
				t.Errorf("no refusal at line %d: %v", c.want, got)
			}
		})
	}
}

// ---- Refusal ----

func TestRefusalString(t *testing.T) {
	r := Refusal{Pos: diag.Pos{Path: ProfilePath, Line: 3}, Kind: RefusedSchema, Msg: "m"}
	if got, want := r.String(), ".mason-lint.yaml:3: m"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
