package pluginlint

import (
	"testing"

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

func TestSchemaRefusalMessages(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"group name beside other keys", "version: 1\nscan: [README.md]\ngroups:\n  North: [alpha]\n",
			`.mason-lint.yaml:4: group "North" isn't a name the profile can use: a lowercase letter, then lowercase letters, digits and hyphens`},
		{"numeric group name", "version: 1\ngroups:\n  1: [alpha]\n",
			`.mason-lint.yaml:3: group "1" isn't a name the profile can use: a lowercase letter, then lowercase letters, digits and hyphens`},
		{"repeated plugin, no rest leaf", "version: 1\ngroups:\n  north: [alpha, alpha]\n",
			`.mason-lint.yaml:3: group "north": items at 0 and 1 are equal`},
		{"group neither a list nor rest", "version: 1\ngroups:\n  north: other\n",
			`.mason-lint.yaml:3: group "north": value must be 'rest'`},
		{"uppercase plugin in a group", "version: 1\ngroups:\n  north: [Alpha]\n",
			`.mason-lint.yaml:3: group "north": 'Alpha' isn't a name the profile can use: a lowercase letter, then lowercase letters, digits and hyphens`},
		{"uppercase not_plugins", "version: 1\nnot_plugins: [File]\n",
			".mason-lint.yaml:2: `not_plugins[0]`: 'File' isn't a name the profile can use: a lowercase letter, then lowercase letters, digits and hyphens"},
		{"uppercase source", "version: 1\nrules:\n  - source: North\n    target: south\n    may_not_name: [agents]\n",
			".mason-lint.yaml:3: rule 1's `source`: 'North' isn't a name the profile can use: a lowercase letter, then lowercase letters, digits and hyphens, or two such names written <plugin>:<name>"},
		{"uppercase target", "version: 1\nrules:\n  - source: north\n    target: South\n    may_not_name: [agents]\n",
			".mason-lint.yaml:4: rule 1's `target`: 'South' isn't a name the profile can use: a lowercase letter, then lowercase letters, digits and hyphens"},
		{"rule numbered from 1", "version: 1\nrules:\n  - source: north\n    may_not_name: [agents]\n",
			".mason-lint.yaml:3: rule 1: missing property 'target'"},
		{"second rule's key", "version: 1\nrules:\n  - source: north\n    target: south\n    may_not_name: [agents]\n  - source: north\n    target: south\n    may_not_name: [agents]\n    allow: true\n",
			".mason-lint.yaml:9: rule 2's `allow` isn't a key of the profile format"},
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
			if len(got) != 1 || got[0].String() != c.want {
				t.Errorf("got %v, want [%s]", got, c.want)
			}
		})
	}
}
