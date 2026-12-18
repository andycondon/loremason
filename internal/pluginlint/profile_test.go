package pluginlint

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/andycondon/loremason/internal/diag"
)

// ---- Refusal ----

func TestRefusalString(t *testing.T) {
	r := Refusal{Pos: diag.Pos{Path: ProfilePath, Line: 3}, Kind: RefusedSchema, Msg: "m"}
	if got, want := r.String(), ".mason-lint.yaml:3: m"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

// ---- ProfileError ----

func TestProfileErrorString(t *testing.T) {
	a := Refusal{Pos: diag.Pos{Path: ProfilePath, Line: 2}, Kind: RefusedSchema, Msg: "a"}
	b := Refusal{Pos: diag.Pos{Path: ProfilePath, Line: 5}, Kind: RefusedSchema, Msg: "b"}
	e := &ProfileError{Refusals: []Refusal{a, b}}
	if got, want := e.Error(), a.String()+"\n"+b.String(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

// ---- LoadProfile ----

func TestLoadProfilePassesOnReadErrors(t *testing.T) {
	files := shipping([]string{"alpha"}, nil)
	if _, err := loadProfile(t, files); !errors.Is(err, ErrNoProfile) {
		t.Errorf("err = %v, want ErrNoProfile", err)
	}
	files[ProfilePath] = "version: 2\n"
	_, err := loadProfile(t, files)
	rs := refusalsOf(t, err)
	if len(rs) != 1 || rs[0].Kind != RefusedVersion {
		t.Errorf("refusals = %+v, want one RefusedVersion", rs)
	}
}

func TestLoadProfileCopiesScanNotPluginsAndTables(t *testing.T) {
	p, err := loadProfile(t, shipping([]string{"alpha", "beta", "gamma"}, map[string]string{
		ProfilePath:                 fullProfile,
		"alpha/skills/one/SKILL.md": "x",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if want := []ScanEntry{{"README.md", 3}, {"docs/**/*.md", 4}}; !slices.Equal(p.Scan, want) {
		t.Errorf("Scan = %v, want %v", p.Scan, want)
	}
	if want := []string{"file"}; !slices.Equal(p.NotPlugins, want) {
		t.Errorf("NotPlugins = %v, want %v", p.NotPlugins, want)
	}
	want := []Table{{File: "README.md", Header: "Plugin", Lists: TableOfPlugins, Line: 17}}
	if !slices.Equal(p.Tables, want) {
		t.Errorf("Tables = %+v, want %+v", p.Tables, want)
	}
}

const groupsProfile = "version: 1\ngroups:\n  %s: [beta, alpha]\n  %s: rest\n  %s: []\n"

func TestGroupsAreTheirListsOrRest(t *testing.T) {
	p, err := loadProfile(t, shipping([]string{"alpha", "beta", "gamma", "delta"}, map[string]string{
		ProfilePath: fmt.Sprintf(groupsProfile, "north", "south", "east"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"north: beta alpha", "south: gamma delta", "east: "}; !slices.Equal(groupPlugins(p), want) {
		t.Errorf("groups = %q, want %q", groupPlugins(p), want)
	}
	south := p.Group("south")
	if south == nil || !south.Rest || south != p.Groups[1] {
		t.Errorf("Group(south) = %+v, want the rest group", south)
	}
	if p.Group("nowhere") != nil {
		t.Error("Group(nowhere) is not nil")
	}
	north := p.Group("north")
	if !north.Has("alpha") || north.Has("gamma") {
		t.Errorf("north.Has: alpha %v, gamma %v", north.Has("alpha"), north.Has("gamma"))
	}
}

func TestGroupNamesMeanNothing(t *testing.T) {
	plugins := func(a, b, c string) [][]string {
		p, err := loadProfile(t, shipping([]string{"alpha", "beta", "gamma", "delta"}, map[string]string{
			ProfilePath: fmt.Sprintf(groupsProfile, a, b, c),
		}))
		if err != nil {
			t.Fatal(err)
		}
		var out [][]string
		for _, g := range p.Groups {
			out = append(out, pluginNames(g))
		}
		return out
	}
	named, neutral := plugins("core", "packs", "extras"), plugins("x", "y", "z")
	if !slices.EqualFunc(named, neutral, slices.Equal[[]string]) {
		t.Errorf("core/packs/extras gave %v, x/y/z gave %v", named, neutral)
	}
}

func TestNoRestGroupLeavesPluginsUngrouped(t *testing.T) {
	p, err := loadProfile(t, shipping([]string{"alpha", "gamma"}, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  north: [alpha]\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range p.Groups {
		if g.Has("gamma") {
			t.Errorf("group %s holds gamma", g.Name)
		}
	}
}

func TestGroupMayListABrokenListedPlugin(t *testing.T) {
	files := shipping([]string{"alpha", "broken"}, map[string]string{
		ProfilePath:        "version: 1\ngroups:\n  north: [alpha, broken]\n",
		"broken/README.md": "x",
	})
	delete(files, "broken/.claude-plugin/plugin.json")
	p, err := loadProfile(t, files)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"alpha"}; !slices.Equal(pluginNames(p.Group("north")), want) {
		t.Errorf("north = %v, want %v", pluginNames(p.Group("north")), want)
	}
}

// ---- resolveGroups ----

func TestLoadProfileRefusesAnUnlistedPluginInAGroup(t *testing.T) {
	_, err := loadProfile(t, shipping([]string{"alpha"}, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  north:\n    - alpha\n    - ghost\n",
	}))
	rs := refusalsOf(t, err)
	if len(rs) != 1 {
		t.Fatalf("refusals = %+v, want one", rs)
	}
	if r := rs[0]; r.Kind != RefusedUnlistedPlugin || r.Group != "north" || r.Plugin != "ghost" || r.Line != 5 {
		t.Errorf("refusal = %+v", r)
	}
}

func TestLoadProfileRefusesAPluginInTwoGroups(t *testing.T) {
	names := []string{"alpha", "beta"}
	_, err := loadProfile(t, shipping(names, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  north: [alpha]\n  south: [beta, alpha]\n",
	}))
	rs := refusalsOf(t, err)
	if len(rs) != 1 {
		t.Fatalf("refusals = %+v, want one", rs)
	}
	if r := rs[0]; r.Kind != RefusedPluginInTwoGroups || r.Plugin != "alpha" || !slices.Equal(r.Groups, []string{"north", "south"}) || r.Line != 4 {
		t.Errorf("refusal = %+v", r)
	}

	_, err = loadProfile(t, shipping(names, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  north: [alpha]\n  south: [alpha]\n  west: [alpha]\n",
	}))
	rs = refusalsOf(t, err)
	if len(rs) != 1 || !slices.Equal(rs[0].Groups, []string{"north", "south", "west"}) {
		t.Errorf("refusals = %+v, want one listing north south west", rs)
	}

	p, err := loadProfile(t, shipping(names, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  north: [alpha]\n  south: rest\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if p.Group("south").Has("alpha") {
		t.Error("the rest group holds alpha, which north lists")
	}
}

func TestLoadProfileRefusesTwoRestGroups(t *testing.T) {
	_, err := loadProfile(t, shipping([]string{"alpha"}, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  north: rest\n  south: rest\n",
	}))
	rs := refusalsOf(t, err)
	if len(rs) != 1 {
		t.Fatalf("refusals = %+v, want one", rs)
	}
	if r := rs[0]; r.Kind != RefusedTwoRestGroups || !slices.Equal(r.Groups, []string{"north", "south"}) || r.Line != 4 {
		t.Errorf("refusal = %+v", r)
	}
}

func TestLoadProfileReportsEveryRefusalByLine(t *testing.T) {
	_, err := loadProfile(t, shipping([]string{"alpha", "beta"}, map[string]string{
		ProfilePath: "version: 1\ngroups:\n  north: [alpha]\n  south: [alpha]\n  west: [ghost]\n",
	}))
	rs := refusalsOf(t, err)
	if len(rs) != 2 || rs[0].Kind != RefusedPluginInTwoGroups || rs[1].Kind != RefusedUnlistedPlugin || rs[0].Line >= rs[1].Line {
		t.Errorf("refusals = %+v, want a plugin in two groups then an unlisted plugin, by line", rs)
	}
}

// ---- resolveRules ----

// ruleItems is the files of a repo shipping alpha and beta with a skill, an agent and a name both share.
var ruleItems = map[string]string{
	"alpha/skills/one/SKILL.md":  "x",
	"alpha/agents/two.md":        "x",
	"alpha/skills/both/SKILL.md": "x",
	"alpha/agents/both.md":       "x",
}

// withProfile is ruleItems plus the profile text.
func withProfile(profile string) map[string]string {
	files := map[string]string{ProfilePath: profile}
	for k, v := range ruleItems {
		files[k] = v
	}
	return files
}

func TestRulesResolveTheirSourceAndTarget(t *testing.T) {
	p, err := loadProfile(t, shipping([]string{"alpha", "beta"}, withProfile(`version: 1
groups:
  north: [alpha]
  south: rest
rules:
  - source: north
    target: south
    may_not_name: [agents]
  - source: alpha:one
    target: south
    may_not_name: [skills]
  - source: alpha:two
    target: north
    may_not_name: [skills, agents]
  - source: alpha:both
    target: south
    may_not_name: [agents]
`)))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rules) != 4 {
		t.Fatalf("Rules = %d, want 4", len(p.Rules))
	}
	wantLines := []int{6, 9, 12, 15}
	wantWritten := []string{"north", "alpha:one", "alpha:two", "alpha:both"}
	wantTarget := []string{"south", "south", "north", "south"}
	wantKinds := []ItemKinds{{Agents: true}, {Skills: true}, {Skills: true, Agents: true}, {Agents: true}}
	for i, r := range p.Rules {
		if r.Number != i+1 || r.Line != wantLines[i] || r.Source.Written != wantWritten[i] || r.MayNotName != wantKinds[i] {
			t.Errorf("rule %d = %+v", i+1, r)
		}
		if r.Target != p.Group(wantTarget[i]) || r.Target == nil {
			t.Errorf("rule %d target = %v, want the group %s", i+1, r.Target, wantTarget[i])
		}
	}
	if r := p.Rules[0]; r.Source.Group != p.Group("north") || r.Source.Item != (Resolved{}) {
		t.Errorf("rule 1 source = %+v, want the group north", r.Source)
	}
	if s := p.Rules[1].Source; s.Group != nil || s.Item.Skill == nil || s.Item.Skill.Name != "one" || s.Item.Agent != nil {
		t.Errorf("rule 2 source = %+v, want the skill one", s)
	}
	if s := p.Rules[2].Source; s.Group != nil || s.Item.Agent == nil || s.Item.Agent.Name != "two" || s.Item.Skill != nil {
		t.Errorf("rule 3 source = %+v, want the agent two", s)
	}
	if s := p.Rules[3].Source; s.Item.Skill == nil || s.Item.Agent == nil {
		t.Errorf("rule 4 source = %+v, want a skill and an agent", s)
	}
}

func TestFullProfileLoads(t *testing.T) {
	p, err := loadProfile(t, shipping([]string{"alpha", "beta", "gamma"}, map[string]string{
		ProfilePath:                 fullProfile,
		"alpha/skills/one/SKILL.md": "x",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rules) != 2 {
		t.Errorf("Rules = %d, want 2", len(p.Rules))
	}
}

func TestLoadProfileRefusesAnUndefinedGroup(t *testing.T) {
	_, err := loadProfile(t, shipping([]string{"alpha", "beta"}, withProfile(`version: 1
groups:
  north: [alpha]
rules:
  - source: nowhere
    target: north
    may_not_name: [agents]
  - source: north
    target: nowhere
    may_not_name: [agents]
  - source: alpha
    target: north
    may_not_name: [agents]
`)))
	rs := refusalsOf(t, err)
	if len(rs) != 3 {
		t.Fatalf("refusals = %+v, want 3", rs)
	}
	want := []struct {
		rule  int
		group string
		line  int
	}{{1, "nowhere", 5}, {2, "nowhere", 9}, {3, "alpha", 11}}
	for i, w := range want {
		if r := rs[i]; r.Kind != RefusedUndefinedGroup || r.Rule != w.rule || r.Group != w.group || r.Line != w.line {
			t.Errorf("refusal %d = %+v, want %+v", i, r, w)
		}
	}
}

func TestLoadProfileRefusesARuleOnAnUnlistedPlugin(t *testing.T) {
	_, err := loadProfile(t, shipping([]string{"alpha"}, withProfile(`version: 1
groups:
  north: [alpha]
rules:
  - source: ghost:one
    target: north
    may_not_name: [agents]
`)))
	rs := refusalsOf(t, err)
	if len(rs) != 1 {
		t.Fatalf("refusals = %+v, want 1", rs)
	}
	if r := rs[0]; r.Kind != RefusedUnlistedPlugin || r.Rule != 1 || r.Plugin != "ghost" || r.Item != (Ref{"ghost", "one"}) || r.Line != 5 {
		t.Errorf("refusal = %+v", r)
	}
}

func TestLoadProfileRefusesAnUnknownItem(t *testing.T) {
	files := shipping([]string{"alpha"}, withProfile(`version: 1
groups:
  north: [alpha]
rules:
  - source: alpha:missing
    target: north
    may_not_name: [agents]
  - source: broken:one
    target: north
    may_not_name: [agents]
`))
	files[MarketplacePath] = marketplace(entry("alpha", "./alpha"), entry("broken", "./broken"))
	files["broken/README.md"] = "x"
	_, err := loadProfile(t, files)
	rs := refusalsOf(t, err)
	if len(rs) != 2 {
		t.Fatalf("refusals = %+v, want 2", rs)
	}
	if r := rs[0]; r.Kind != RefusedUnknownItem || r.Rule != 1 || r.Plugin != "alpha" || r.Item != (Ref{"alpha", "missing"}) || r.Line != 5 {
		t.Errorf("refusal 1 = %+v", r)
	}
	if r := rs[1]; r.Kind != RefusedUnknownItem || r.Rule != 2 || r.Plugin != "broken" || r.Item != (Ref{"broken", "one"}) {
		t.Errorf("refusal 2 = %+v", r)
	}
}

func TestLoadProfileRefusesScanEntries(t *testing.T) {
	_, err := loadProfile(t, shipping([]string{"alpha"}, map[string]string{
		ProfilePath: "version: 1\nscan:\n  - README.md\n  - ../x.md\n  - docs/[.md\n  - a/../../y.md\n",
	}))
	rs := refusalsOf(t, err)
	if len(rs) != 3 {
		t.Fatalf("refusals = %+v, want 3", rs)
	}
	for i, want := range []struct {
		line int
		msg  string
	}{
		{4, `the scan entry "../x.md" is outside the repo`},
		{5, `the scan entry "docs/[.md" isn't a valid glob`},
		{6, `the scan entry "a/../../y.md" is outside the repo`},
	} {
		if r := rs[i]; r.Kind != RefusedScanEntry || r.Line != want.line || r.Msg != want.msg {
			t.Errorf("refusal %d = %+v, want line %d %q", i, r, want.line, want.msg)
		}
	}
}

func TestLoadProfileReportsEveryRuleRefusal(t *testing.T) {
	_, err := loadProfile(t, shipping([]string{"alpha"}, withProfile(`version: 1
groups:
  north: [alpha, ghost]
rules:
  - source: nowhere
    target: north
    may_not_name: [agents]
  - source: ghost:one
    target: north
    may_not_name: [agents]
  - source: alpha:missing
    target: north
    may_not_name: [agents]
`)))
	rs := refusalsOf(t, err)
	if len(rs) != 4 {
		t.Fatalf("refusals = %+v, want 4", rs)
	}
	for i := 1; i < len(rs); i++ {
		if rs[i-1].Line >= rs[i].Line {
			t.Errorf("refusals not by ascending line: %+v", rs)
		}
	}
	if rs[0].Rule != 0 || rs[1].Rule != 1 || rs[2].Rule != 2 || rs[3].Rule != 3 {
		t.Errorf("rule numbers = %d %d %d %d, want 0 1 2 3", rs[0].Rule, rs[1].Rule, rs[2].Rule, rs[3].Rule)
	}
}

// ---- RuleSource.Covers ----

func TestRuleSourceCovers(t *testing.T) {
	files := shipping([]string{"alpha", "beta"}, map[string]string{ProfilePath: `version: 1
groups:
  north: [alpha]
  south: rest
rules:
  - source: north
    target: south
    may_not_name: [agents]
  - source: alpha:pair
    target: south
    may_not_name: [skills]
`})
	files["alpha/skills/pair/SKILL.md"] = "body"
	files["alpha/agents/pair.md"] = "body"
	files["alpha/skills/other/SKILL.md"] = "body"
	files["beta/skills/tool/SKILL.md"] = "body"
	files["beta/skills/pair/SKILL.md"] = "body"
	repo := load(t, files)
	prof, err := LoadProfile(tree(files), repo)
	if err != nil {
		t.Fatal(err)
	}
	alpha, beta := repo.Plugin("alpha"), repo.Plugin("beta")
	again := load(t, files)
	group, single := prof.Rules[0].Source, prof.Rules[1].Source
	for name, c := range map[string]struct {
		got, want bool
	}{
		"group, alpha pair skill":  {group.Covers(alpha, alpha.Skill("pair")), true},
		"group, alpha other skill": {group.Covers(alpha, alpha.Skill("other")), true},
		"group, alpha agent":       {group.Covers(alpha, alpha.Agent("pair")), true},
		"group, beta tool skill":   {group.Covers(beta, beta.Skill("tool")), false},
		"single, pair skill":       {single.Covers(alpha, alpha.Skill("pair")), true},
		"single, pair agent":       {single.Covers(alpha, alpha.Agent("pair")), true},
		"single, other skill":      {single.Covers(alpha, alpha.Skill("other")), false},
		"single, beta tool skill":  {single.Covers(beta, beta.Skill("tool")), false},
		"single, beta pair skill":  {single.Covers(beta, beta.Skill("pair")), false},
		"single, nil item":         {single.Covers(alpha, nil), false},
		"single, second load":      {single.Covers(again.Plugin("alpha"), again.Plugin("alpha").Skill("pair")), true},
	} {
		if c.got != c.want {
			t.Errorf("%s: Covers = %v, want %v", name, c.got, c.want)
		}
	}
}

func TestLoadProfileRefusesATableFileOutsideTheRepo(t *testing.T) {
	_, err := loadProfile(t, shipping([]string{"alpha"}, map[string]string{
		ProfilePath: "version: 1\ntables:\n  - file: README.md\n    header: A\n    lists: skills\n  - file: ../x.md\n    header: A\n    lists: skills\n  - file: a/../../y.md\n    header: A\n    lists: skills\n",
	}))
	rs := refusalsOf(t, err)
	if len(rs) != 2 {
		t.Fatalf("refusals = %+v, want 2", rs)
	}
	for i, want := range []struct {
		line int
		msg  string
	}{
		{6, `the table file "../x.md" is outside the repo`},
		{9, `the table file "a/../../y.md" is outside the repo`},
	} {
		if r := rs[i]; r.Kind != RefusedTableFile || r.Line != want.line || r.Msg != want.msg {
			t.Errorf("refusal %d = %+v, want line %d %q", i, r, want.line, want.msg)
		}
	}
}
