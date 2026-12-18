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
	if want := []string{"README.md", "docs/**/*.md"}; !slices.Equal(p.Scan, want) {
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
