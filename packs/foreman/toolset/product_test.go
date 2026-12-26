package toolset_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

func catalogue(t *testing.T, ts ...toolset.Toolset) toolset.Catalogue {
	t.Helper()
	c, err := toolset.NewCatalogue(ts...)
	require.NoError(t, err)
	return c
}

func productOf(t *testing.T, listed []workspace.ToolsetUse, ts ...toolset.Toolset) toolset.Product {
	t.Helper()
	p, err := toolset.ForProduct("iot", listed, catalogue(t, ts...))
	require.NoError(t, err)
	return p
}

func TestCoversNeedsAPathAndAFilePattern(t *testing.T) {
	ts := kit(t, "alpha", "*.al")
	tests := []struct {
		name  string
		paths []string
		file  string
		want  bool
	}{
		{"under a folder and matching", []string{"server"}, "server/a/x.al", true},
		{"under a folder, wrong pattern", []string{"server"}, "server/x.md", false},
		{"right pattern, outside the folder", []string{"server"}, "client/x.al", false},
		{"a folder is not a name prefix", []string{"server"}, "server2/x.al", false},
		{"dot covers everything", []string{"."}, "deep/er/x.al", true},
		{"the exact file path", []string{"server/x.al"}, "server/x.al", true},
		{"exact path, wrong pattern", []string{"server/x.md"}, "server/x.md", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, toolset.Use{Toolset: ts, Paths: tc.paths}.Covers(tc.file))
		})
	}
}

func TestUseToolsAddsTheConfigsOwnFixers(t *testing.T) {
	p := productOf(t, []workspace.ToolsetUse{{
		Toolset: "alpha", Paths: []string{"."},
		Fixers: []workspace.FixerUse{{Name: "lint-fix", Run: "make lint-fix"}},
	}}, kit(t, "alpha"))
	var names []string
	for _, tl := range p.Uses[0].Tools() {
		names = append(names, tl.Name)
	}
	require.Equal(t, []string{"format", "build", "check", "api", "test", "tidy", "lint-fix", "symbols", "lookup"}, names)
	added := p.Uses[0].Tools()[6]
	require.Equal(t, toolset.RoleFixer, added.Role)
	require.Equal(t, toolset.FromConfig, added.From)
	require.Equal(t, toolset.Command("make lint-fix"), added.Command)
}

// toolsOf is the names of what `mason toolset` prints for a file of the
// toolset x that the source gives.
func toolsOf(t *testing.T, src string, use workspace.ToolsetUse) []string {
	t.Helper()
	ts, err := toolset.Parse([]byte(src))
	require.NoError(t, err)
	use.Toolset, use.Paths = "x", []string{"."}
	got, covered, err := productOf(t, []workspace.ToolsetUse{use}, ts).Pick([]string{"a.x"})
	require.NoError(t, err)
	require.True(t, covered)
	var names []string
	for _, tl := range got.Tools() {
		names = append(names, tl.Name)
	}
	return names
}

func TestAToolsetMayLeaveOutAnyStep(t *testing.T) {
	full := good + "mutate: m\n"
	all := []string{"format", "build", "check", "api", "test", "tidy", "symbols", "lookup", "mutate"}
	for _, row := range []struct{ name, line, tool string }{
		{"format", "format: f, ", "format"},
		{"build", "build: b, ", "build"},
		{"check", "check: c, ", "check"},
		{"api", "api: a, ", "api"},
		{"test", ", test: t", "test"},
		{"fixers", "fixers:\n  - {name: tidy, run: r}\n", "tidy"},
		{"symbols", "symbols: s\n", "symbols"},
		{"lookup", "lookup: l\n", "lookup"},
		{"mutate", "mutate: m\n", "mutate"},
	} {
		t.Run(row.name, func(t *testing.T) {
			require.Contains(t, full, row.line)
			want := slices.DeleteFunc(slices.Clone(all), func(n string) bool { return n == row.tool })
			require.Equal(t, want, toolsOf(t, strings.Replace(full, row.line, "", 1), workspace.ToolsetUse{}))
		})
	}
}

func TestAConfigsOwnFixerStaysWhateverTheToolsetLeavesOut(t *testing.T) {
	use := workspace.ToolsetUse{Fixers: []workspace.FixerUse{{Name: "lint-fix", Run: "make lint-fix"}}}
	noSymbols := strings.Replace(good, "symbols: s\n", "", 1) + "mutate: m\n"
	require.Equal(t, []string{"format", "build", "check", "api", "test", "tidy", "lint-fix", "lookup", "mutate"}, toolsOf(t, noSymbols, use))
	onlyCheck := "name: x\nfiles: ['*.x']\ninstall: i\ngate: {check: c}\n"
	require.Equal(t, []string{"check", "lint-fix"}, toolsOf(t, onlyCheck, use))
}

func TestAConfigsFixerCantTakeTheNameOfAStepTheToolsetLeavesOut(t *testing.T) {
	ts, err := toolset.Parse([]byte("name: x\nfiles: ['*.x']\ninstall: i\n"))
	require.NoError(t, err)
	c := catalogue(t, ts)
	for _, step := range []string{"format", "build", "check", "api", "test", "symbols", "lookup", "mutate"} {
		use := workspace.ToolsetUse{Toolset: "x", Fixers: []workspace.FixerUse{{Name: "lint-fix", Run: "l"}, {Name: step, Run: "r"}}}
		_, err := toolset.ForProduct("iot", []workspace.ToolsetUse{use}, c)
		require.EqualError(t, err, "toolsets.iot[0].fixers[1]: "+step+" is the name of a step; give the fixer another name")
	}
}

func TestAnOverriddenCheckKeepsItsWarnOnlyMark(t *testing.T) {
	alpha, err := toolset.Parse([]byte(strings.ReplaceAll(good, "name: x", "name: alpha") + "check_warn_only: true\n"))
	require.NoError(t, err)
	p := productOf(t, []workspace.ToolsetUse{{Toolset: "alpha", Paths: []string{"."}, Commands: map[string]string{"check": "mine"}}}, alpha)
	tools := p.Uses[0].Tools()
	i := slices.IndexFunc(tools, func(tl toolset.Tool) bool { return tl.Name == "check" })
	require.GreaterOrEqual(t, i, 0)
	require.Equal(t, toolset.Tool{Name: "check", Role: toolset.RoleGate, Command: "mine", From: toolset.FromConfig, WarnOnly: true}, tools[i])
}

func TestToolsEndsWithTheMeasure(t *testing.T) {
	names := func(u toolset.Use) []string {
		var out []string
		for _, tl := range u.Tools() {
			out = append(out, tl.Name)
		}
		return out
	}
	p := productOf(t, []workspace.ToolsetUse{{Toolset: "alpha", Paths: []string{"."}, Measure: "go test -run Mutate ./..."}}, kit(t, "alpha"))
	got := names(p.Uses[0])
	require.Equal(t, "measure", got[len(got)-1])
	last := p.Uses[0].Tools()[len(got)-1]
	require.Equal(t, toolset.RoleMeasure, last.Role)
	require.Equal(t, toolset.FromConfig, last.From)
	require.Equal(t, toolset.Command("go test -run Mutate ./..."), last.Command)

	p = productOf(t, []workspace.ToolsetUse{{Toolset: "alpha", Paths: []string{"."}}}, kit(t, "alpha"))
	require.NotContains(t, names(p.Uses[0]), "measure")
}

func TestASkippedMutationCommandIsLeftOut(t *testing.T) {
	alpha, err := toolset.Parse([]byte(strings.ReplaceAll(good, "name: x", "name: alpha") + "mutate: m\n"))
	require.NoError(t, err)
	has := func(u toolset.Use) bool {
		return slices.ContainsFunc(u.Tools(), func(tl toolset.Tool) bool { return tl.Role == toolset.RoleMutate })
	}
	require.True(t, has(productOf(t, []workspace.ToolsetUse{{Toolset: "alpha", Paths: []string{"."}}}, alpha).Uses[0]))
	require.False(t, has(productOf(t, []workspace.ToolsetUse{{Toolset: "alpha", Paths: []string{"."}, Skip: []string{"mutate"}}}, alpha).Uses[0]))
}

func TestForProductRefusesAnUnknownToolsetAndAnUnknownOverride(t *testing.T) {
	c := catalogue(t, kit(t, "alpha"))
	tests := []struct {
		name   string
		listed []workspace.ToolsetUse
		want   string
	}{
		{"unknown toolset", []workspace.ToolsetUse{{Toolset: "alpha", Paths: []string{"a"}}, {Toolset: "zeta", Paths: []string{"b"}}},
			"toolsets.iot[1]: foreman ships no toolset named zeta; it ships: alpha"},
		{"unknown override", []workspace.ToolsetUse{{Toolset: "alpha", Commands: map[string]string{"deploy": "x"}}},
			"toolsets.iot[0].commands.deploy: alpha has no tool named deploy; its tools are format, build, check, api, test, tidy, symbols, lookup"},
		{"skipping a gate step", []workspace.ToolsetUse{{Toolset: "alpha", Skip: []string{"mutate", "test"}}},
			"toolsets.iot[0].skip[1]: test can't be skipped; only mutate can"},
		{"config fixer named like a tool", []workspace.ToolsetUse{{Toolset: "alpha", Fixers: []workspace.FixerUse{{Name: "format", Run: "x"}}}},
			"toolsets.iot[0].fixers[0]: alpha already has a tool named format; to replace it, give its command under commands"},
		{"config fixer named measure beside a measure", []workspace.ToolsetUse{{Toolset: "alpha", Measure: "m", Fixers: []workspace.FixerUse{{Name: "measure", Run: "x"}}}},
			"toolsets.iot[0].fixers[0]: the entry lists a measure, which is a tool named measure; give the fixer another name"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := toolset.ForProduct("iot", tc.listed, c)
			require.EqualError(t, err, tc.want)
		})
	}
	t.Run("unknown toolset is typed", func(t *testing.T) {
		_, err := toolset.ForProduct("iot", tests[0].listed, c)
		var u *toolset.UnknownError
		require.True(t, errors.As(err, &u))
		require.Equal(t, "zeta", u.Toolset)
	})
	t.Run("none shipped", func(t *testing.T) {
		_, err := toolset.ForProduct("iot", []workspace.ToolsetUse{{Toolset: "alpha"}}, catalogue(t))
		require.ErrorContains(t, err, "it ships none yet")
	})
	t.Run("none listed", func(t *testing.T) {
		p, err := toolset.ForProduct("iot", nil, c)
		require.NoError(t, err)
		require.Equal(t, "iot", p.ID)
		require.Empty(t, p.Uses)
	})
}

func TestResolveReportsEveryFaultWhateverTheOrder(t *testing.T) {
	c := catalogue(t, kit(t, "alpha"))
	unknown := workspace.ToolsetUse{Toolset: "nope", Paths: []string{"a"}}
	bad := workspace.ToolsetUse{Toolset: "alpha", Paths: []string{"b"}, Commands: map[string]string{"deploy": "x"}}
	for _, listed := range [][]workspace.ToolsetUse{{unknown, bad}, {bad, unknown}} {
		p, faults := toolset.Resolve("iot", listed, c)
		require.Len(t, faults, 2)
		require.Len(t, p.Unknown, 1)
		require.Equal(t, "nope", p.Unknown[0].Toolset)
		require.Empty(t, p.Uses)
	}
}

func twoToolsets(t *testing.T, over map[string]string) toolset.Product {
	t.Helper()
	return productOf(t, []workspace.ToolsetUse{
		{Toolset: "alpha", Paths: []string{"a"}, Commands: over},
		{Toolset: "beta", Paths: []string{"b"}},
	}, kit(t, "alpha", "*.al"), kit(t, "beta", "*.be"))
}

func TestPickTakesTheToolsetWhosePathsTheFilesAreUnder(t *testing.T) {
	use, ok, err := twoToolsets(t, nil).Pick([]string{"b/x.be", "b/y.be"})
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "beta", use.Toolset.Name)
	for _, tl := range use.Tools() {
		require.True(t, strings.HasPrefix(string(tl.Command), "beta-"), tl.Command)
		require.False(t, strings.HasPrefix(string(tl.Command), "alpha-"), tl.Command)
	}
}

func TestPickGivesEveryToolOfTheCoveringToolset(t *testing.T) {
	use, ok, err := twoToolsets(t, nil).Pick([]string{"a/x.al"})
	require.NoError(t, err)
	require.True(t, ok)
	tools := use.Tools()
	var names []string
	for _, tl := range tools {
		names = append(names, tl.Name)
	}
	require.Equal(t, []string{"format", "build", "check", "api", "test", "tidy", "symbols", "lookup"}, names)
	for _, tl := range tools {
		require.Equal(t, toolset.Command("alpha-"+tl.Name), tl.Command)
		require.Equal(t, toolset.FromToolset, tl.From)
	}
}

func TestPickTakesTheToolsetCoveringAChangeContractsFiles(t *testing.T) {
	p := twoToolsets(t, nil)
	use, ok, err := p.Pick([]string{"a/x.al", "a/testdata/x.golden", "a/docs/x.md"})
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "alpha", use.Toolset.Name)

	_, ok, err = p.Pick([]string{"a/testdata/x.golden", "a/docs/x.md"})
	require.NoError(t, err)
	require.False(t, ok)
}

func TestPickTakesTheConfigsCommandForAnOverriddenTool(t *testing.T) {
	use, ok, err := twoToolsets(t, map[string]string{"test": "make test"}).Pick([]string{"a/x.al"})
	require.NoError(t, err)
	require.True(t, ok)
	for _, tl := range use.Tools() {
		if tl.Name == "test" {
			require.Equal(t, toolset.Command("make test"), tl.Command)
			require.Equal(t, toolset.FromConfig, tl.From)
			continue
		}
		require.Equal(t, toolset.Command("alpha-"+tl.Name), tl.Command)
		require.Equal(t, toolset.FromToolset, tl.From)
	}
}

func TestPickRefusesTwoCoveringToolsetsAndAPathOutsideTheCheckout(t *testing.T) {
	p := twoToolsets(t, nil)
	_, _, err := p.Pick([]string{"a/x.al", "b/y.be", "b/z.be"})
	var o *toolset.OverlapError
	require.True(t, errors.As(err, &o))
	require.Equal(t, map[string][]string{"alpha": {"a/x.al"}, "beta": {"b/y.be", "b/z.be"}}, o.Covering)
	require.EqualError(t, err, "2 toolsets cover these files: alpha covers a/x.al; beta covers b/y.be, b/z.be; give a brief one toolset's files")

	for file, want := range map[string]string{
		"/tmp/x":    "file: /tmp/x is absolute; write a path inside the product's checkout, such as server",
		"../x":      "file: ../x leaves the product's checkout",
		"a/../../x": "file: a/../../x leaves the product's checkout",
		"./a/x":     "file: ./a/x isn't in clean form; write a/x",
		"":          "file is empty; give a folder or file inside the product's checkout",
	} {
		_, _, err := p.Pick([]string{"a/x.al", file})
		require.EqualError(t, err, want)
	}
}

// goAndMarkdown is a product that lists the shipped toolsets named, each for
// its whole checkout, in the order given.
func goAndMarkdown(t *testing.T, names ...string) toolset.Product {
	t.Helper()
	shipped, err := toolset.Shipped()
	require.NoError(t, err)
	var listed []workspace.ToolsetUse
	var all []toolset.Toolset
	for _, n := range names {
		ts, ok := shipped.Lookup(n)
		require.True(t, ok)
		all = append(all, ts)
		listed = append(listed, workspace.ToolsetUse{Toolset: n, Paths: []string{"."}})
	}
	return productOf(t, listed, all...)
}

func TestPickTakesTheMarkdownToolsetOnlyWhenNoOtherCoversAFile(t *testing.T) {
	p := goAndMarkdown(t, "go", "markdown")
	for _, row := range []struct {
		name  string
		files []string
		want  string
	}{
		{"a Go file and a Markdown file", []string{"a.go", "notes.md"}, "go"},
		{"a Markdown file and then a Go file", []string{"notes.md", "a.go"}, "go"},
		{"a Go file", []string{"a.go"}, "go"},
		{"a Markdown file", []string{"notes.md"}, "markdown"},
		{"a Markdown file and a file neither covers", []string{"notes.md", "a.txt"}, "markdown"},
	} {
		t.Run(row.name, func(t *testing.T) {
			use, ok, err := p.Pick(row.files)
			require.NoError(t, err)
			require.True(t, ok)
			require.Equal(t, row.want, use.Toolset.Name)
		})
	}
}

func TestPickLetsMarkdownGiveWayWhateverTheConfigsOrder(t *testing.T) {
	use, ok, err := goAndMarkdown(t, "markdown", "go").Pick([]string{"a.go", "notes.md"})
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "go", use.Toolset.Name)
}

func TestPickRefusesTwoCodeToolsetsBesideMarkdown(t *testing.T) {
	p := productOf(t, []workspace.ToolsetUse{
		{Toolset: "markdown", Paths: []string{"."}},
		{Toolset: "alpha", Paths: []string{"."}},
		{Toolset: "beta", Paths: []string{"."}},
	}, kit(t, "markdown", "*.md"), kit(t, "alpha", "*.al"), kit(t, "beta", "*.be"))
	_, _, err := p.Pick([]string{"notes.md", "x.al", "y.be"})
	var o *toolset.OverlapError
	require.True(t, errors.As(err, &o))
	require.Equal(t, map[string][]string{"alpha": {"x.al"}, "beta": {"y.be"}}, o.Covering)
}
