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

func TestScenarios(t *testing.T) {
	got := buildrun.Scenarios("```gherkin\nFeature: f\n  Scenario: One thing\n    Given x\n  Scenario Outline: Another\n```\n")
	assert.Equal(t, []string{"One thing", "Another"}, got)
}
