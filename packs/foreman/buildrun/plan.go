package buildrun

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Check returns every problem that keeps the plan from being built: no
// briefs, two briefs with one ID, two briefs of a wave listing the same file,
// a brief with no test command, a scenario with no test, a symbol's op or a
// test's layer that isn't one, a test above the domain that doesn't say why
// (ScenarioTest.WhyNotDomain), and an open item missing what it needs.
// scenarios are the names of the task's scenarios, each of which needs a test.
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
		} else if t.Layer != Domain && strings.TrimSpace(t.WhyNotDomain) == "" {
			problems = append(problems, fmt.Sprintf("test %s is in the %s layer with no `whyNotDomain`: say what it needs that the domain can't give, or prove it in the domain", t.Test, t.Layer))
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

// Names reports whether the plan names file, a path from the product's folder:
// in a symbol's file or callers, or in a brief's files, callers, readFirst or
// reuse. Steps, tests and open items name nothing. An entry may say more than
// the path (entryNames).
func (p *Plan) Names(file Path) bool {
	var entries []string
	paths := func(all ...Path) {
		for _, e := range all {
			entries = append(entries, string(e))
		}
	}
	for _, s := range p.Symbols {
		paths(s.File)
		paths(s.Callers...)
	}
	for _, b := range p.Briefs {
		paths(b.Files...)
		paths(b.Callers...)
		entries = append(append(entries, b.ReadFirst...), b.Reuse...)
	}
	name := path.Clean(string(file))
	return slices.ContainsFunc(entries, func(e string) bool { return entryNames(e, name) })
}

// filename matches the name a text begins with: up to a slash, a space or a
// mark that sets one path apart from the next.
var filename = regexp.MustCompile(`^[^/\s,():;|"\x60“”«»—–]+`)

// entryNames reports whether an entry of a plan names file. The entry holds
// the whole path, perhaps among other words, such as `a/b.go:12` or
// `a/b.go: Run`; for a file at the top that is its bare name, wherever it
// stands. A file in a folder is also named by its bare name after a path of a
// file directly in that folder, as in `(a/run.go, order.go)`.
func entryNames(entry, file string) bool {
	if len(pathStarts(entry, file)) > 0 {
		return true
	}
	dir, base := path.Split(file)
	if dir == "" {
		return false
	}
	return slices.ContainsFunc(pathStarts(entry, base), func(i int) bool {
		before := entry[:i]
		return slices.ContainsFunc(pathStarts(before, dir), func(j int) bool {
			rest := before[j+len(dir):]
			name := filename.FindString(rest)
			return name != "" && !strings.HasPrefix(rest[len(name):], "/")
		})
	})
}

// pathStarts lists where name stands in text as a path of its own, or as the
// start of one when it is a folder: not as the tail of a longer path, and, for
// a file, not as the head of a longer name. A longer name goes on with a
// character that continues one (continuesName), or with a dot and then such a
// character. A longer path has such a character or a dot before name; "./"
// before it is allowed, where "./" itself starts a path.
func pathStarts(text, name string) []int {
	starts := func(i int) bool {
		r, size := utf8.DecodeLastRuneInString(text[:i])
		return size == 0 || r != '.' && !continuesName(r)
	}
	ends := func(rest string) bool {
		if strings.HasSuffix(name, "/") {
			return true
		}
		r, size := utf8.DecodeRuneInString(rest)
		if r == '.' { // the end of a sentence, unless an extension follows
			r, size = utf8.DecodeRuneInString(rest[size:])
		}
		return size == 0 || !continuesName(r)
	}
	var found []int
	for i := 0; i+len(name) <= len(text); i++ {
		if !strings.HasPrefix(text[i:], name) || !ends(text[i+len(name):]) {
			continue
		}
		if starts(i) || strings.HasSuffix(text[:i], "./") && starts(i-2) {
			found = append(found, i)
		}
	}
	return found
}

// continuesName reports whether r carries a file's name or path on: a letter
// or digit of any script, with the marks written on them, "_", "-" or "/".
func continuesName(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || strings.ContainsRune("_-/", r)
}

// PlannedTests counts the tests of the run's plans by the layer that proves
// them, one for each entry of a plan's tests. It is empty when no task has a
// plan.
func (r *Run) PlannedTests() map[Layer]int {
	counts := map[Layer]int{}
	for _, t := range r.Tasks {
		if t.Plan == nil {
			continue
		}
		for _, test := range t.Plan.Tests {
			counts[test.Layer]++
		}
	}
	return counts
}

// itemProblems are the problems of a list of open items: each needs a source
// and a severity there are, and text.
func itemProblems(items []OpenItem) []string {
	sources := []Source{FromPlan, FromPlanReview, FromOwnCode, FromBrief, FromPlanMisfit, FromCodeReview, FromSlowTests}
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
