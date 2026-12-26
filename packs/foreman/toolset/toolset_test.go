package toolset_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

func TestParseReadsAToolset(t *testing.T) {
	ts := kit(t, "alpha")

	assert.Equal(t, "alpha", ts.Name)
	assert.Equal(t, []string{"*.alpha"}, ts.Files)
	assert.Equal(t, toolset.Command("alpha-install"), ts.Install)
	assert.Equal(t, []toolset.Tool{
		{Name: "format", Role: toolset.RoleGate, Command: "alpha-format", From: toolset.FromToolset},
		{Name: "build", Role: toolset.RoleGate, Command: "alpha-build", From: toolset.FromToolset},
		{Name: "check", Role: toolset.RoleGate, Command: "alpha-check", From: toolset.FromToolset},
		{Name: "api", Role: toolset.RoleGate, Command: "alpha-api", From: toolset.FromToolset},
		{Name: "test", Role: toolset.RoleGate, Command: "alpha-test", From: toolset.FromToolset},
		{Name: "tidy", Role: toolset.RoleFixer, Command: "alpha-tidy", From: toolset.FromToolset},
		{Name: "symbols", Role: toolset.RoleSymbols, Command: "alpha-symbols", From: toolset.FromToolset},
		{Name: "lookup", Role: toolset.RoleLookup, Command: "alpha-lookup", From: toolset.FromToolset},
	}, ts.Tools)

	got, ok := ts.Tool("test")
	require.True(t, ok)
	assert.Equal(t, toolset.Command("alpha-test"), got.Command)
	_, ok = ts.Tool("nope")
	assert.False(t, ok)
}

func TestAToolsetMayHaveAMutationCommand(t *testing.T) {
	ts, err := toolset.Parse([]byte(good + "mutate: m\n"))
	require.NoError(t, err)
	assert.Equal(t, toolset.Tool{Name: "mutate", Role: toolset.RoleMutate, Command: "m", From: toolset.FromToolset}, ts.Tools[len(ts.Tools)-1])
}

func TestAToolsetMayMarkItsCheckAsOnlyWarning(t *testing.T) {
	warnOnly := func(src string) []string {
		ts, err := toolset.Parse([]byte(src))
		require.NoError(t, err)
		var marked []string
		for _, tl := range ts.Tools {
			if tl.WarnOnly {
				marked = append(marked, tl.Name)
			}
		}
		return marked
	}
	assert.Equal(t, []string{"check"}, warnOnly(good+"check_warn_only: true\n"))
	assert.Empty(t, warnOnly(good+"check_warn_only: false\n"))
	assert.Empty(t, warnOnly(good))
}

const good = `name: x
files: ["*.x"]
install: i
gate: {format: f, build: b, check: c, api: a, test: t}
fixers:
  - {name: tidy, run: r}
symbols: s
lookup: l
`

func TestABlankStepCountsAsLeftOut(t *testing.T) {
	src := strings.NewReplacer("api: a", "api: ' '", "symbols: s", "symbols: ''", "lookup: l", "lookup: ' '").Replace(good) + "mutate: ''\n"
	ts, err := toolset.Parse([]byte(src))
	require.NoError(t, err)
	var names []string
	for _, tl := range ts.Tools {
		names = append(names, tl.Name)
	}
	assert.Equal(t, []string{"format", "build", "check", "test", "tidy"}, names)
}

func TestAToolsetWithNoStepsParses(t *testing.T) {
	ts, err := toolset.Parse([]byte("name: x\nfiles: ['*.x']\ninstall: i\ncheck_warn_only: true\n"))
	require.NoError(t, err)
	assert.Empty(t, ts.Tools)
}

func TestAFixerCantTakeTheNameOfAStepTheFileLeavesOut(t *testing.T) {
	for _, step := range []string{"format", "build", "check", "api", "test", "symbols", "lookup", "mutate"} {
		src := "name: x\nfiles: ['*.x']\ninstall: i\nfixers: [{name: " + step + ", run: r}]\n"
		_, err := toolset.Parse([]byte(src))
		assert.EqualError(t, err, "fixers[0]: "+step+" is the name of a step; give the fixer another name")
	}
}

func TestParseRefuses(t *testing.T) {
	cases := []struct{ name, from, to, want string }{
		{"unknown key", "install: i", "install: i\nbogus: 1", "bogus"},
		{"empty name", "name: x", "name: ''", "name"},
		{"no files", `files: ["*.x"]`, "", "files"},
		{"blank pattern", `["*.x"]`, `[""]`, "files[0] is empty"},
		{"second document", "lookup: l\n", "lookup: l\n---\nname: y\n", "one toolset"},
		{"bad pattern", `["*.x"]`, `["[a"]`, "files[0]"},
		{"slash in pattern", `["*.x"]`, `["src/*.x"]`, "files[0]"},
		{"empty install", "install: i", "install: ''", "install"},
		{"unknown gate step", "test: t}", "test: t, lint: z}", "gate.lint"},
		{"first unknown gate step by name", "test: t}", "test: t, zz: z, lint: z, vet: v}", "gate.lint"},
		{"fixer without name", "name: tidy", "name: ''", "fixers[0]"},
		{"fixer without run", "run: r", "run: ''", "fixers[0]"},
		{"fixer named like a step", "name: tidy", "name: format", "fixers[0]: format is the name of a step; give the fixer another name"},
		{"fixer named symbols", "name: tidy", "name: symbols", "fixers[0]: symbols is the name of a step; give the fixer another name"},
		{"fixer named lookup", "name: tidy", "name: lookup", "fixers[0]: lookup is the name of a step; give the fixer another name"},
		{"no_tests without some", "install: i", "install: i\nno_tests: {none: a}", "no_tests: `some` is missing"},
		{"no_tests without none", "install: i", "install: i\nno_tests: {some: a}", "no_tests: `none` is missing"},
		{"bad no_tests pattern", "install: i", "install: i\nno_tests: {none: '(', some: a}", "no_tests.none: "},
		{"two fixers alike", "  - {name: tidy, run: r}", "  - {name: tidy, run: r}\n  - {name: tidy, run: r2}", "fixers[1]: x already has a tool named tidy"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Contains(t, good, c.from)
			_, err := toolset.Parse([]byte(strings.Replace(good, c.from, c.to, 1)))
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
		})
	}
}

func TestNewCatalogueRefusesTwoWithOneName(t *testing.T) {
	_, err := toolset.NewCatalogue(kit(t, "alpha"), kit(t, "alpha"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "two toolsets are named alpha")

	c, err := toolset.NewCatalogue(kit(t, "beta"), kit(t, "alpha"))
	require.NoError(t, err)
	assert.Equal(t, []string{"alpha", "beta"}, c.Names())
	got, ok := c.Lookup("beta")
	require.True(t, ok)
	assert.Equal(t, "beta", got.Name)
	_, ok = c.Lookup("gamma")
	assert.False(t, ok)
}

func TestFromFSParsesEachFileAndNamesABadOne(t *testing.T) {
	good := "name: x\nfiles: ['*.x']\ninstall: i\ngate: {format: a, build: a, check: a, api: a, test: a}\nsymbols: s\nlookup: l\n"
	c, err := toolset.FromFS(fstest.MapFS{"toolsets/x.yaml": {Data: []byte(good)}})
	require.NoError(t, err)
	assert.Equal(t, []string{"x"}, c.Names())

	_, err = toolset.FromFS(fstest.MapFS{
		"toolsets/x.yaml":   {Data: []byte(good)},
		"toolsets/bad.yaml": {Data: []byte("name: y\n")},
	})
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "toolsets/bad.yaml: "), err.Error())
}

func TestShippedHasTheGoToolset(t *testing.T) {
	c, err := toolset.Shipped()
	require.NoError(t, err)
	assert.Contains(t, c.Names(), "go")
	ts, ok := c.Lookup("go")
	require.True(t, ok)

	symbols, ok := ts.Tool("symbols")
	require.True(t, ok)
	assert.Equal(t, toolset.Command("foreman go-symbols ./..."), symbols.Command)
	lookup, ok := ts.Tool("lookup")
	require.True(t, ok)
	assert.Equal(t, toolset.Command("foreman lookup --allow go_search,go_symbol_references,go_package_api,go_diagnostics -- gopls mcp"), lookup.Command)
}

func TestShippedGoGivesEachGateStepAndItsFixers(t *testing.T) {
	c, err := toolset.Shipped()
	require.NoError(t, err)
	ts, ok := c.Lookup("go")
	require.True(t, ok)

	var names []string
	for _, tl := range ts.Tools {
		names = append(names, tl.Name)
		assert.NotContains(t, string(tl.Command), "staticcheck", tl.Name)
	}
	assert.Equal(t, []string{"format", "build", "check", "api", "test", "gofmt", "tidy", "symbols", "lookup", "mutate"}, names)
	assert.Equal(t, toolset.GateSteps, names[:5])
	for _, tl := range ts.Tools[:5] {
		assert.Equal(t, toolset.RoleGate, tl.Role, tl.Name)
		assert.NotEmpty(t, strings.TrimSpace(string(tl.Command)), tl.Name)
	}
	for name, cmd := range map[string]string{"gofmt": "go fmt ./...", "tidy": "go mod tidy"} {
		tl, ok := ts.Tool(name)
		require.True(t, ok, name)
		assert.Equal(t, toolset.RoleFixer, tl.Role, name)
		assert.Equal(t, toolset.Command(cmd), tl.Command, name)
	}
}

func TestShippedGoTellsWhenNoTestRan(t *testing.T) {
	c, err := toolset.Shipped()
	require.NoError(t, err)
	golang, ok := c.Lookup("go")
	require.True(t, ok)

	for name, tc := range map[string]struct {
		output string // as go test prints it
		want   bool
	}{
		"no test of that name":       {"ok  \tx/a\t0.005s [no tests to run]\n", true},
		"the same, cached":           {"ok  \tx/a\t(cached) [no tests to run]\n", true},
		"the same, verbose":          {"testing: warning: no tests to run\nPASS\nok  \tx/a\t0.003s [no tests to run]\n", true},
		"a package with no tests":    {"?   \tx/c\t[no test files]\n", true},
		"none in any package":        {"ok  \tx/a\t0.005s [no tests to run]\n?   \tx/c\t[no test files]\n", true},
		"some in one package":        {"ok  \tx/a\t0.005s\nok  \tx/b\t0.008s [no tests to run]\n?   \tx/c\t[no test files]\n", false},
		"some, listed last":          {"?   \tx/c\t[no test files]\nok  \tx/d\t0.005s\n", false},
		"some, with coverage":        {"ok  \tx/a\t0.004s\tcoverage: [no statements]\n", false},
		"nothing about any test run": {"checked 3 scripts\n", false},
		"nothing printed":            {"", false},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, golang.RanNoTest(tc.output))
		})
	}
}

func TestAToolsetWithoutNoTestsNeverTellsThatNoneRan(t *testing.T) {
	assert.False(t, kit(t, "alpha").RanNoTest("ok  \tx/a\t0.005s [no tests to run]\n"))
}

func TestShippedMarkdownHasTheDocsCheckItsFixerAndSymbols(t *testing.T) {
	c, err := toolset.Shipped()
	require.NoError(t, err)
	p, err := toolset.ForProduct("iot", []workspace.ToolsetUse{{Toolset: "markdown", Paths: []string{"."}}}, c)
	require.NoError(t, err)
	use, covered, err := p.Pick([]string{"docs/guide.md"})
	require.NoError(t, err)
	require.True(t, covered)
	assert.Equal(t, "markdown", use.Toolset.Name)

	tools := map[string]toolset.Tool{}
	for _, tl := range use.Tools() {
		tools[tl.Name] = tl
	}
	assert.Equal(t, toolset.Tool{Name: "check", Role: toolset.RoleGate, Command: "foreman docs check", From: toolset.FromToolset, WarnOnly: true}, tools["check"])
	assert.Equal(t, toolset.Tool{Name: "symbols", Role: toolset.RoleSymbols, Command: "foreman markdown-symbols", From: toolset.FromToolset}, tools["symbols"])
	require.Contains(t, tools, "rumdl")
	assert.Equal(t, toolset.RoleFixer, tools["rumdl"].Role)
	assert.Equal(t, toolset.FromToolset, tools["rumdl"].From)
	for _, name := range []string{"format", "build", "api", "test", "lookup", "mutate"} {
		assert.NotContains(t, tools, name)
	}

	_, covered, err = p.Pick([]string{"main.go"})
	require.NoError(t, err)
	assert.False(t, covered)
}

func TestShippedJavaScriptHasOnlySymbols(t *testing.T) {
	c, err := toolset.Shipped()
	require.NoError(t, err)
	p, err := toolset.ForProduct("iot", []workspace.ToolsetUse{{Toolset: "javascript", Paths: []string{"."}}}, c)
	require.NoError(t, err)

	for _, file := range []string{"web/app.js", "web/app.mjs"} {
		use, covered, err := p.Pick([]string{file})
		require.NoError(t, err)
		require.True(t, covered, file)
		assert.Equal(t, "javascript", use.Toolset.Name, file)
		assert.Equal(t, []toolset.Tool{{Name: "symbols", Role: toolset.RoleSymbols, Command: "foreman javascript-symbols", From: toolset.FromToolset}}, use.Tools(), file)
	}

	_, covered, err := p.Pick([]string{"web/app.ts"})
	require.NoError(t, err)
	assert.False(t, covered)
}

func TestForFilePicksTheToolsetByTheFilesName(t *testing.T) {
	c, err := toolset.NewCatalogue(
		toolset.Toolset{Name: "beta", Files: []string{"*.x", "*.b"}},
		toolset.Toolset{Name: "alpha", Files: []string{"*.x"}},
	)
	require.NoError(t, err)
	for file, want := range map[string]string{
		"dir/a.x": "alpha", // both match: the first by name
		"a.b":     "beta",
		"x.b/a.c": "", // no toolset covers it, whatever the folder is named
	} {
		got, ok := c.ForFile(file)
		assert.Equal(t, want, got.Name, file)
		assert.Equal(t, want != "", ok, file)
	}
}
