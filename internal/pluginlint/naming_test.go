package pluginlint

import (
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/diag"
)

// forbidden is the places of the forbidden-reference problems Lint reports
// over files, with the profile they hold, failing the test if it is refused.
func forbidden(t *testing.T, files map[string]string) []string {
	t.Helper()
	return places(forbiddenProblems(t, files))
}

// forbiddenProblems is the forbidden-reference problems Lint reports over files.
func forbiddenProblems(t *testing.T, files map[string]string) []Problem {
	t.Helper()
	repo := load(t, files)
	prof, err := LoadProfile(tree(files), repo)
	if err != nil {
		t.Fatalf("LoadProfile: %v", err)
	}
	var out []Problem
	for _, p := range Lint(Input{Repo: repo, Profile: prof}) {
		if p.Code == CodeForbiddenReference {
			out = append(out, p)
		}
	}
	return out
}

// northSouth is a profile whose one rule forbids the group north to name the
// kinds given of the group south; the rule starts on line 6.
func northSouth(kinds string) string {
	return "version: 1\ngroups:\n  north: [alpha]\n  south: rest\nrules:\n  - source: north\n    target: south\n    may_not_name: [" + kinds + "]\n"
}

// ---- checks ----

func TestForbiddenReferenceIsANamingCheck(t *testing.T) {
	for _, c := range checks {
		if c.Code == CodeForbiddenReference {
			if c.Kind != Naming {
				t.Errorf("kind = %v, want naming", c.Kind)
			}
			return
		}
	}
	t.Error("no forbidden-reference check")
}

// ---- heldRefs ----

func TestHeldRefs(t *testing.T) {
	files := shipping([]string{"alpha", "beta"}, map[string]string{
		"beta/skills/helper/SKILL.md": "body",
		"beta/agents/helper.md":       "body",
		"beta/skills/tool/SKILL.md":   "body",
		"alpha/skills/one/SKILL.md": "---\nname: one\nagent: beta:helper\n---\n" +
			"`beta:tool`\n`beta:ghost`\n`zeta:x`\n`alpha:one`\n",
	})
	repo := load(t, files)
	one := repo.Plugin("alpha").Skill("one")
	got := heldRefs(repo, one)
	type want struct {
		shown string
		line  int
	}
	wants := []want{{"agent: beta:helper", 3}, {"`beta:tool`", 5}, {"`alpha:one`", 8}}
	if len(got) != len(wants) {
		t.Fatalf("held = %+v, want %d", got, len(wants))
	}
	for i, w := range wants {
		if got[i].Shown != w.shown || got[i].Line != w.line || got[i].Path != "alpha/skills/one/SKILL.md" {
			t.Errorf("held[%d] = %s %s:%d, want %s at line %d", i, got[i].Shown, got[i].Path, got[i].Line, w.shown, w.line)
		}
	}
	if got[0].Names.Agent == nil || got[0].Names.Skill != nil {
		t.Errorf("agent field names %+v, want the agent alone", got[0].Names)
	}
	if got[1].Names.Skill == nil {
		t.Errorf("span names %+v, want a skill", got[1].Names)
	}
}

// ---- forbiddenReferences ----

// naming is a repo of alpha, beta and gamma: beta ships the agent helper and
// the skill tool, gamma the agent aide. Alpha's skill one has an agent: field
// (line 3) and spans on lines 5 to 7; its agent rev names beta:helper on line 1.
func naming(profile string, extra map[string]string) map[string]string {
	files := shipping([]string{"alpha", "beta", "gamma"}, map[string]string{
		ProfilePath:                 profile,
		"beta/agents/helper.md":     "body",
		"beta/skills/tool/SKILL.md": "body",
		"gamma/agents/aide.md":      "body",
		"alpha/skills/one/SKILL.md": "---\nname: one\nagent: beta:helper\n---\n`beta:helper`\n`beta:tool`\n`gamma:aide`\n",
		"alpha/agents/rev.md":       "`beta:helper`\n",
	})
	for k, v := range extra {
		files[k] = v
	}
	return files
}

func TestForbiddenReferencesByGroup(t *testing.T) {
	got := forbidden(t, naming(northSouth("agents"), nil))
	want := []string{
		"alpha/agents/rev.md:1 forbidden-reference",
		"alpha/skills/one/SKILL.md:3 forbidden-reference",
		"alpha/skills/one/SKILL.md:5 forbidden-reference",
		"alpha/skills/one/SKILL.md:7 forbidden-reference",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestForbiddenReferencesBySkillKind(t *testing.T) {
	got := forbidden(t, naming(northSouth("skills"), map[string]string{"beta/skills/helper/SKILL.md": "body"}))
	want := []string{
		"alpha/agents/rev.md:1 forbidden-reference",
		"alpha/skills/one/SKILL.md:5 forbidden-reference",
		"alpha/skills/one/SKILL.md:6 forbidden-reference",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestOwnPluginIsNeverForbidden(t *testing.T) {
	files := shipping([]string{"beta", "gamma"}, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  all: rest\nrules:\n" +
			"  - source: all\n    target: all\n    may_not_name: [skills, agents]\n" +
			"  - source: beta:tool\n    target: all\n    may_not_name: [skills, agents]\n",
		"beta/agents/helper.md":     "`beta:tool`\n",
		"beta/skills/tool/SKILL.md": "`beta:helper`\n`beta:tool`\n`gamma:aide`\n",
		"gamma/agents/aide.md":      "body",
	})
	got := forbidden(t, files)
	want := []string{
		"beta/skills/tool/SKILL.md:3 forbidden-reference",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSingleItemSourceCoversSkillAndAgent(t *testing.T) {
	files := shipping([]string{"alpha", "beta"}, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  north: [alpha]\n  south: rest\nrules:\n" +
			"  - source: alpha:pair\n    target: south\n    may_not_name: [skills]\n",
		"alpha/skills/pair/SKILL.md":  "`beta:tool`\n",
		"alpha/agents/pair.md":        "`beta:tool`\n",
		"alpha/skills/other/SKILL.md": "`beta:tool`\n",
		"beta/skills/tool/SKILL.md":   "body",
	})
	got := forbidden(t, files)
	want := []string{
		"alpha/agents/pair.md:1 forbidden-reference",
		"alpha/skills/pair/SKILL.md:1 forbidden-reference",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestAgentOnlySourceCoversTheAgentAndNoSkill(t *testing.T) {
	files := shipping([]string{"alpha", "beta"}, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  north: [alpha]\n  south: rest\nrules:\n" +
			"  - source: alpha:helper\n    target: south\n    may_not_name: [skills]\n",
		"alpha/agents/helper.md":      "`beta:tool`\n",
		"alpha/skills/other/SKILL.md": "`beta:tool`\n",
		"beta/skills/tool/SKILL.md":   "body",
	})
	got := forbidden(t, files)
	want := []string{"alpha/agents/helper.md:1 forbidden-reference"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestUnresolvedReferencesAreNotJudged(t *testing.T) {
	files := shipping([]string{"alpha", "beta"}, map[string]string{
		ProfilePath:                 northSouth("skills, agents"),
		"alpha/skills/one/SKILL.md": "---\nname: one\nagent: beta:ghost\n---\n`beta:ghost`\n`zeta:x`\n",
	})
	if got := forbidden(t, files); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

func TestScannedFilesAreNotJudged(t *testing.T) {
	files := naming(northSouth("skills, agents"), nil)
	repo := load(t, files)
	prof, err := LoadProfile(tree(files), repo)
	if err != nil {
		t.Fatal(err)
	}
	doc := Doc{Path: "README.md", Spans: []Span{{Pos: diag.Pos{Path: "README.md", Line: 1}, Ref: Ref{"beta", "helper"}, Text: "beta:helper"}}}
	for _, p := range Lint(Input{Repo: repo, Profile: prof, Scanned: []Doc{doc}}) {
		if p.Code == CodeForbiddenReference && p.Path == "README.md" {
			t.Errorf("judged a scanned file: %+v", p)
		}
	}
}

func TestNoRulesNoNamingProblems(t *testing.T) {
	files := naming("version: 1\ngroups:\n  north: [alpha]\n  south: rest\n", nil)
	if got := forbidden(t, files); len(got) != 0 {
		t.Errorf("profile without rules: got %v", got)
	}
	repo := load(t, files)
	for _, p := range Lint(Input{Repo: repo}) {
		if p.Code == CodeForbiddenReference {
			t.Errorf("no profile: %+v", p)
		}
	}
}

func TestTargetGroupOnly(t *testing.T) {
	profile := "version: 1\ngroups:\n  north: [alpha]\n  east: [beta]\n  west: [gamma]\nrules:\n  - source: north\n    target: east\n    may_not_name: [agents]\n"
	files := naming(profile, map[string]string{
		"alpha/skills/one/SKILL.md": "`beta:helper`\n`gamma:aide`\n",
		"alpha/agents/rev.md":       "body",
	})
	got := forbidden(t, files)
	want := []string{"alpha/skills/one/SKILL.md:1 forbidden-reference"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestForbiddenReferenceMessage(t *testing.T) {
	const loc = "which rule 1 of .mason-lint.yaml (line 6)"
	t.Run("group source", func(t *testing.T) {
		files := shipping([]string{"alpha", "beta"}, map[string]string{
			ProfilePath:                 northSouth("agents"),
			"alpha/skills/one/SKILL.md": "`beta:helper`\n",
			"beta/agents/helper.md":     "body",
		})
		want := "`beta:helper` names the agent helper of the plugin beta, in the group south, " + loc + " forbids the group north to name"
		if got := msgs(forbiddenProblems(t, files)); !slices.Equal(got, []string{want}) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("single item source", func(t *testing.T) {
		files := shipping([]string{"alpha", "beta"}, map[string]string{
			ProfilePath: "version: 1\ngroups:\n  north: [alpha]\n  south: rest\nrules:\n" +
				"  - source: alpha:pair\n    target: south\n    may_not_name: [skills]\n",
			"alpha/skills/pair/SKILL.md": "`beta:tool`\n",
			"beta/skills/tool/SKILL.md":  "body",
		})
		want := "`beta:tool` names the skill tool of the plugin beta, in the group south, " + loc + " forbids alpha:pair to name"
		if got := msgs(forbiddenProblems(t, files)); !slices.Equal(got, []string{want}) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	for _, c := range []struct{ kinds, word string }{
		{"skills, agents", "skill and agent"},
		{"agents", "agent"},
	} {
		t.Run(c.word, func(t *testing.T) {
			files := shipping([]string{"alpha", "beta"}, map[string]string{
				ProfilePath:                 northSouth(c.kinds),
				"alpha/skills/one/SKILL.md": "`beta:pair`\n",
				"beta/skills/pair/SKILL.md": "body",
				"beta/agents/pair.md":       "body",
			})
			want := "`beta:pair` names the " + c.word + " pair of the plugin beta, in the group south, " + loc + " forbids the group north to name"
			if got := msgs(forbiddenProblems(t, files)); !slices.Equal(got, []string{want}) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestReferenceForbiddenByTwoRulesIsReportedOnce(t *testing.T) {
	files := shipping([]string{"alpha", "beta"}, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  north: [alpha]\n  south: rest\nrules:\n" +
			"  - source: north\n    target: south\n    may_not_name: [skills]\n" +
			"  - source: alpha:one\n    target: south\n    may_not_name: [skills]\n",
		"alpha/skills/one/SKILL.md": "`beta:tool`\n",
		"beta/skills/tool/SKILL.md": "body",
	})
	want := "`beta:tool` names the skill tool of the plugin beta, in the group south, which rules 1 (line 6) and 2 (line 9) of .mason-lint.yaml forbid the group north and alpha:one to name"
	if got := msgs(forbiddenProblems(t, files)); !slices.Equal(got, []string{want}) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestForbiddenAndUnknownReferencesInDescriptions(t *testing.T) {
	files := naming(northSouth("agents")+"  - source: south\n    target: south\n    may_not_name: [agents]\n", map[string]string{
		"alpha/skills/desc/SKILL.md": "---\nname: desc\ndescription: Review, via `beta:helper`, a thing.\n---\nbody\n",
		"beta/skills/pack/SKILL.md":  "---\nname: pack\ndescription: Asks its own `beta:helper`, not `gamma:aide`.\n---\nbody\n",
		"alpha/agents/stale.md":      "---\nname: stale\ndescription: Uses `alpha:nope`.\n---\nbody\n",
	})
	got := forbidden(t, files)
	if !slices.Contains(got, "alpha/skills/desc/SKILL.md:3 forbidden-reference") {
		t.Errorf("no forbidden-reference for a core description naming a pack agent: %v", got)
	}
	var pack []string
	for _, g := range got {
		if strings.HasPrefix(g, "beta/skills/pack/") {
			pack = append(pack, g)
		}
	}
	if !slices.Equal(pack, []string{"beta/skills/pack/SKILL.md:3 forbidden-reference"}) {
		t.Errorf("want only gamma:aide reported in the pack's description, not its own beta:helper: %v", pack)
	}
	repo := load(t, files)
	if !slices.Contains(places(Lint(Input{Repo: repo})), "alpha/agents/stale.md:3 unknown-reference") {
		t.Errorf("no unknown-reference for a stale description reference")
	}
}
