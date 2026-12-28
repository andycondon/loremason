package buildrun_test

import (
	"testing"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPlanThatCantBeBuiltIsRefused(t *testing.T) {
	cases := []struct {
		name   string
		change func(*buildrun.Plan)
		want   string
	}{
		{"two briefs of a wave change one file", func(p *buildrun.Plan) { p.Briefs[1].Files = []buildrun.Path{"./a.go"} }, "briefs b1 and b2 of wave 1 both list a.go"},
		{"a scenario left out", func(p *buildrun.Plan) { p.Tests = p.Tests[:1] }, `scenario "Two" has no test`},
		{"a scenario with an empty test", func(p *buildrun.Plan) { p.Tests[0].Test = " " }, `scenario "One" has no test`},
		{"a brief with no test command", func(p *buildrun.Plan) { p.Briefs[0].Test = "" }, "brief b1 has no test command"},
		{"no briefs", func(p *buildrun.Plan) { p.Briefs = nil }, "the plan has no briefs"},
		{"a repeated id", func(p *buildrun.Plan) { p.Briefs[1].ID = "b1" }, "two briefs have the id b1"},
		{"no id", func(p *buildrun.Plan) { p.Briefs[1].ID = "" }, "a brief has no id"},
		{"an unknown op", func(p *buildrun.Plan) { p.Symbols = []buildrun.Symbol{{Name: "F", Op: "rename"}} }, "symbol F has no known op"},
		{"an unknown layer", func(p *buildrun.Plan) { p.Tests[0].Layer = "unit" }, "test TestOne has no known layer"},
		{"a command test with no reason", func(p *buildrun.Plan) { p.Tests[1].WhyNotDomain = "" }, "test TestTwo is in the command layer with no `whyNotDomain`"},
		{"a command test with a blank reason", func(p *buildrun.Plan) { p.Tests[1].WhyNotDomain = "  " }, "test TestTwo is in the command layer with no `whyNotDomain`"},
		{"a user journey with no reason", func(p *buildrun.Plan) { p.Tests[0].Layer = buildrun.UserJourney }, "test TestOne is in the user_journey layer with no `whyNotDomain`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := plan()
			c.change(p)
			ts := stateIn(t, buildrun.Planning)
			assert.ErrorContains(t, ts.SavePlan(p, scenarios), c.want)
			assert.Equal(t, buildrun.Planning, ts.Status)
			assert.Nil(t, ts.Plan)
		})
	}
}

func TestEveryProblemOfAPlanIsNamed(t *testing.T) {
	p := plan()
	p.Briefs[0].Test, p.Briefs[1].Files, p.Tests = "", []buildrun.Path{"a.go"}, p.Tests[:1]
	assert.Len(t, p.Check(scenarios), 3)
	assert.Empty(t, plan().Check(scenarios))
}

func TestATestAboveTheDomainIsTakenWithAReason(t *testing.T) {
	p := plan()
	p.Tests[0].Layer, p.Tests[0].WhyNotDomain = buildrun.UserJourney, "two commands in turn"
	assert.Empty(t, p.Check(scenarios))
}

func TestBriefsOfDifferentWavesMayShareAFile(t *testing.T) {
	p := plan()
	p.Briefs[1].Wave, p.Briefs[1].Files = 2, []buildrun.Path{"a.go"}
	assert.Empty(t, p.Check(scenarios))
}

func TestAReviewsFixesAreHeldToTheBriefRules(t *testing.T) {
	ts := stateIn(t, buildrun.InReview)
	err := ts.SaveReview(buildrun.CodeReview{Findings: 1, Fixes: []buildrun.Brief{{ID: "b1"}}})
	assert.ErrorContains(t, err, "two briefs have the id b1")
	assert.ErrorContains(t, err, "brief b1 has no test command")
	require.NoError(t, ts.SaveReview(buildrun.CodeReview{}))
	assert.ErrorContains(t, ts.SaveReview(buildrun.CodeReview{}), "it has one already")
}

func TestAPlanNamesTheFilesInItsEntries(t *testing.T) {
	read := func(entry string) buildrun.Plan {
		return buildrun.Plan{Briefs: []buildrun.Brief{{ReadFirst: []string{entry}}}}
	}
	group := "Run.head, Run.store (a/run.go, order.go)"
	path := []buildrun.Path{"a/b.go"}
	cases := []struct {
		name string
		plan buildrun.Plan
		file buildrun.Path
		want bool
	}{
		{"a symbol's file", buildrun.Plan{Symbols: []buildrun.Symbol{{File: "a/b.go"}}}, "a/b.go", true},
		{"a symbol's caller", buildrun.Plan{Symbols: []buildrun.Symbol{{Callers: []buildrun.Path{"a/b.go:12"}}}}, "a/b.go", true},
		{"a brief's file", buildrun.Plan{Briefs: []buildrun.Brief{{Files: path}}}, "a/b.go", true},
		{"a brief's caller", buildrun.Plan{Briefs: []buildrun.Brief{{Callers: path}}}, "a/b.go", true},
		{"a brief's reading", read("a/b.go"), "a/b.go", true},
		{"a brief's reuse", buildrun.Plan{Briefs: []buildrun.Brief{{Reuse: []string{"a/b.go"}}}}, "a/b.go", true},
		{"a line", read("a/b.go:12"), "a/b.go", true},
		{"symbols after it", read("a/b.go: Run, Stop"), "a/b.go", true},
		{"a path in brackets", read(group), "a/run.go", true},
		{"a bare name after a path", read(group), "a/order.go", true},
		{"the top file of a bare name after a path too", read(group), "order.go", true},
		{"a bare name alone", read("order.go: Sort"), "order.go", true},
		{"a bare name alone is at the top", read("order.go"), "a/order.go", false},
		{"a longer path", read("x/a/b.go"), "a/b.go", false},
		{"a longer name", read("a/b.go.txt"), "a/b.go", false},
		{"a space in the path", read("the docs/a b.md: all"), "the docs/a b.md", true},
		{"brackets in the path", read("app/(shop)/[id].tsx:3"), "app/(shop)/[id].tsx", true},
		{"a top file after a path in a folder", read("docs/x.md, README.md"), "README.md", true},
		{"a top file, also in that folder", read("docs/x.md, README.md"), "docs/README.md", true},
		{"a top file after what is said of a path", read("docs/x.md: how, README.md: what"), "README.md", true},
		{"a top file after words, also in the folder", read("docs/x.md: how, README.md: what"), "docs/README.md", true},
		{"a bare name after a file with no extension", read("Run (a/Makefile, run.go)"), "a/run.go", true},
		{"a bare name in the folder of a deeper file", read("a/b/c.go, run.go"), "a/b/run.go", true},
		{"a bare name not in a folder further up", read("a/b/c.go, run.go"), "a/run.go", false},
		{"a call after it", read("a/b.go(Run)"), "a/b.go", true},
		{"a call before it", read("Run(a/b.go)"), "a/b.go", true},
		{"curly quotes", read("“a/b.go”"), "a/b.go", true},
		{"bars", read("Run|a/b.go|Stop"), "a/b.go", true},
		{"long dashes", read("Run—a/b.go—the loop"), "a/b.go", true},
		{"a letter of another script after it", read("a/b.goé"), "a/b.go", false},
		{"a letter of another script before it", read("éa/b.go"), "a/b.go", false},
		{"dot slash at the start", read("./a/b.go"), "a/b.go", true},
		{"dot slash after a word", read("see ./a/b.go"), "a/b.go", true},
		{"a folder above", read("../a/b.go"), "a/b.go", false},
		{"the end of a sentence", read("See a/b.go."), "a/b.go", true},
		{"a sentence before another", read("See a/b.go. Then stop."), "a/b.go", true},
		{"steps, tests and open items", buildrun.Plan{
			Tests:  []buildrun.ScenarioTest{{Test: "a/b.go"}},
			Briefs: []buildrun.Brief{{Steps: "Change a/b.go", Test: "go test a/b.go"}},
			Open:   []buildrun.OpenItem{{Text: "a/b.go"}},
		}, "a/b.go", false},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, c.plan.Names(c.file), c.name)
	}
}

func TestScenarios(t *testing.T) {
	got := buildrun.Scenarios("```gherkin\nFeature: f\n  Scenario: One thing\n    Given x\n  Scenario Outline: Another\n```\n")
	assert.Equal(t, []string{"One thing", "Another"}, got)
}
