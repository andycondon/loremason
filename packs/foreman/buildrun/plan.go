package buildrun

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// Check returns every problem that keeps the plan from being built: no
// briefs, two briefs with one ID, two briefs of a wave listing the same file,
// a brief with no test command, a scenario with no test, a symbol's op or a
// test's layer that isn't one, and an open item missing what it needs. scenarios are the names of the task's
// scenarios, each of which needs a test.
func (p *Plan) Check(scenarios []string) []string {
	var problems []string
	if len(p.Briefs) == 0 {
		problems = append(problems, "the plan has no briefs")
	}
	problems = append(problems, briefProblems(p.Briefs, nil)...)
	for _, s := range p.Symbols {
		if !slices.Contains([]Op{Add, ChangeBody, ChangeSignature, Remove}, s.Op) {
			problems = append(problems, fmt.Sprintf("symbol %s has no known op: %q", s.Name, s.Op))
		}
	}
	tested := map[string]bool{}
	for _, t := range p.Tests {
		name := scenarioName(t.Scenario)
		if strings.TrimSpace(t.Test) == "" {
			problems = append(problems, fmt.Sprintf("scenario %q has no test", name))
		} else if !slices.Contains([]Layer{Domain, CommandTest, UserJourney}, t.Layer) {
			problems = append(problems, fmt.Sprintf("test %s has no known layer: %q", t.Test, t.Layer))
		}
		tested[name] = true
	}
	for _, s := range scenarios {
		if !tested[scenarioName(s)] {
			problems = append(problems, fmt.Sprintf("scenario %q has no test", scenarioName(s)))
		}
	}
	return append(problems, itemProblems(p.Open)...)
}

// itemProblems are the problems of a list of open items: each needs a source
// and a severity there are, and text.
func itemProblems(items []OpenItem) []string {
	sources := []Source{FromPlan, FromPlanReview, FromBrief, FromPlanMisfit, FromCodeReview, FromSlowTests}
	severities := []Severity{High, Medium, Low}
	var problems []string
	for _, o := range items {
		if !slices.Contains(sources, o.From) {
			problems = append(problems, fmt.Sprintf("open item %q: `from` is %q; give one of %s", o.Text, o.From, joined(sources)))
		}
		if !slices.Contains(severities, o.Severity) {
			problems = append(problems, fmt.Sprintf("open item %q: `severity` is %q; give one of %s", o.Text, o.Severity, joined(severities)))
		}
		if strings.TrimSpace(o.Text) == "" {
			problems = append(problems, "an open item has no text")
		}
	}
	return problems
}

// briefProblems are the problems of a set of briefs built together. taken
// are briefs built earlier, whose IDs they may not reuse.
func briefProblems(briefs, taken []Brief) []string {
	var problems []string
	ids := map[BriefID]bool{}
	for _, b := range taken {
		ids[b.ID] = true
	}
	type place struct {
		wave int
		file string
	}
	owner := map[place]BriefID{}
	for _, b := range briefs {
		switch {
		case b.ID == "":
			problems = append(problems, fmt.Sprintf("a brief has no id: %q", b.Title))
		case ids[b.ID]:
			problems = append(problems, fmt.Sprintf("two briefs have the id %s", b.ID))
		}
		ids[b.ID] = true
		if strings.TrimSpace(string(b.Test)) == "" {
			problems = append(problems, fmt.Sprintf("brief %s has no test command", b.ID))
		}
		for _, f := range b.Files {
			at := place{b.Wave, path.Clean(string(f))}
			if first, ok := owner[at]; ok && first != b.ID {
				problems = append(problems, fmt.Sprintf("briefs %s and %s of wave %d both list %s", first, b.ID, b.Wave, at.file))
				continue
			}
			owner[at] = b.ID
		}
	}
	return problems
}

// scenarioName is a scenario's name alone, whether or not it was written with
// its Gherkin keyword.
func scenarioName(s string) string {
	s = strings.TrimSpace(s)
	for _, keyword := range []string{"Scenario Outline:", "Scenario:"} {
		if rest, ok := strings.CutPrefix(s, keyword); ok {
			return strings.TrimSpace(rest)
		}
	}
	return s
}

// Scenarios returns the names of the scenarios a task's acceptance criteria
// hold, from their Gherkin lines.
func Scenarios(criteria string) []string {
	var names []string
	for _, line := range strings.Split(criteria, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Scenario:") || strings.HasPrefix(line, "Scenario Outline:") {
			names = append(names, scenarioName(line))
		}
	}
	return names
}

// list joins problems into one message, each on its own line.
func list(problems []string) string {
	return "\n  " + strings.Join(problems, "\n  ")
}

func joined[S ~string](values []S) string {
	words := make([]string, len(values))
	for i, v := range values {
		words[i] = string(v)
	}
	return strings.Join(words, ", ")
}
