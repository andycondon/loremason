package buildrun

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
)

// words are what a person reads for a stop reason or an open item's source.
var words = map[string]string{
	string(ContradictsAccepted): "it contradicts an accepted record",
	string(PastScope):           "it goes past the PRD's scope",
	string(PublicInterface):     "it changes a public interface the PRD doesn't call for",
	string(CodeBroken):          "the code is broken",
	string(StepFailedTwice):     "a step failed twice",
	string(FromPlan):            "plan",
	string(FromPlanReview):      "plan review",
	string(FromOwnCode):         "own code",
	string(FromBrief):           "brief",
	string(FromPlanMisfit):      "plan misfit",
	string(FromCodeReview):      "code review",
	string(FromSlowTests):       "slow tests",
}

// endList writes, as Markdown for a person, how the run's tasks stand, how
// many tests its plans put in each layer, where the run wrote its own code in
// place of a tool the PRD names, which tasks stopped and why, what they hold
// back, what each task left open, and the decisions still to make.
func (r *Run) endList(records *graph.Graph) (string, error) {
	blockers := r.BlockersOf(records)
	tasks, err := r.InOrder(blockers)
	if err != nil {
		return "", err
	}
	held, err := r.HeldBack(blockers)
	if err != nil {
		return "", err
	}
	name := func(id RecordID) string {
		if n := records.Node(string(id)); n != nil {
			if title := n.Fields.Text("title"); title != "" {
				return fmt.Sprintf("%s (%s)", title, id)
			}
		}
		return string(id)
	}

	finished, stopped, notBuilt := r.count()
	var b strings.Builder
	fmt.Fprintf(&b, "# End of run %s\n\n%d of %d tasks finished, %d stopped, %d not built.\n", r.ID, finished, len(r.Tasks), stopped, notBuilt)
	if n := r.PlannedTests(); len(n) > 0 {
		fmt.Fprintf(&b, "\nPlanned tests: %d in the domain, %d in commands, %d over a whole journey.\n", n[Domain], n[CommandTest], n[UserJourney])
	}

	var own []string
	for _, t := range tasks {
		if t.Plan == nil {
			continue
		}
		for _, o := range t.Plan.Open {
			if o.From == FromOwnCode {
				own = append(own, fmt.Sprintf("- %s: %s\n", name(t.Task), oneLine(o.Text)))
			}
		}
	}
	if len(own) > 0 {
		b.WriteString("\n## Own code in place of a tool the PRD names\n\n" + strings.Join(own, ""))
	}

	if stopped > 0 {
		b.WriteString("\n## Stopped\n\n")
		for _, t := range tasks {
			if t.Status != Stopped || t.Stopped == nil {
				continue
			}
			fmt.Fprintf(&b, "- %s: %s, while %s.", name(t.Task), words[string(t.Stopped.Reason)], during(t.Stopped.During))
			if d := oneLine(t.Stopped.Detail); d != "" {
				fmt.Fprintf(&b, " %s", d)
			}
			b.WriteString("\n")
		}
	}
	if len(held) > 0 {
		b.WriteString("\n## Held back\n\n")
		for _, h := range held {
			by := make([]string, len(h.By))
			for i, id := range h.By {
				by[i] = name(id)
			}
			fmt.Fprintf(&b, "- %s: waiting on %s\n", name(h.Task), strings.Join(by, ", "))
		}
	}

	var open strings.Builder
	for _, t := range tasks {
		if items := t.leftOpen(); len(items) > 0 {
			fmt.Fprintf(&open, "\n### %s\n\n", name(t.Task))
			for _, item := range items {
				fmt.Fprintf(&open, "- %s\n", item)
			}
		}
	}
	decisions := proposedDecisions(records, r.PRD)
	if open.Len() > 0 {
		b.WriteString("\n## Left open\n" + open.String())
	}
	if len(decisions) > 0 {
		b.WriteString("\n## Decisions to make\n\n")
		for _, id := range decisions {
			fmt.Fprintf(&b, "- %s\n", name(id))
		}
	}
	if stopped == 0 && len(own) == 0 && open.Len() == 0 && len(decisions) == 0 {
		b.WriteString("\nNothing was left open.\n")
	}
	return b.String(), nil
}

// proposedDecisions lists, by ID, the proposed decisions that bear on one of
// the PRD's requirements, whoever recorded them.
func proposedDecisions(records *graph.Graph, prd RecordID) []RecordID {
	var ids []RecordID
	n := records.Node(string(prd))
	if n == nil {
		return nil
	}
	for _, part := range n.Incoming {
		if part.Name != "part_of" || part.From.Type().Name != "requirement" {
			continue
		}
		for _, bears := range part.From.Incoming {
			if d := bears.From; bears.Name == "bears_on" && d.Type().Name == "decision" && d.Status() == "proposed" {
				ids = append(ids, RecordID(d.ID))
			}
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// during is what a person reads for the status a task stopped in.
func during(s Status) string {
	switch s {
	case InReview:
		return "in review"
	case Planned:
		return "waiting to be built"
	}
	return string(s)
}

// leftOpen lists what the task left open, a line each, saying where it came
// from: its plan's items, the briefs that failed for good, the reports that
// the plan didn't fit, its code review's items, then its own.
func (t *TaskState) leftOpen() []string {
	var lines []string
	items := func(open []OpenItem) {
		for _, o := range open {
			lines = append(lines, fmt.Sprintf("%s, %s: %s", words[string(o.From)], o.Severity, oneLine(o.Text)))
		}
	}
	if t.Plan != nil {
		// Own code in place of a tool has a list of its own.
		items(slices.DeleteFunc(slices.Clone(t.Plan.Open), func(o OpenItem) bool { return o.From == FromOwnCode }))
	}
	for _, r := range t.Briefs {
		if r.Final() && !r.Passed {
			lines = append(lines, fmt.Sprintf("%s: %s failed twice: %s", words[string(FromBrief)], r.Brief, firstLine(r.Failure)))
		}
	}
	for _, r := range t.Briefs {
		if r.PlanMisfit != "" {
			lines = append(lines, fmt.Sprintf("%s: %s: %s", words[string(FromPlanMisfit)], r.Brief, oneLine(r.PlanMisfit)))
		}
	}
	if t.Review != nil {
		items(t.Review.Open)
	}
	items(t.OpenItems)
	return lines
}

// oneLine joins text onto one line.
func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// firstLine is the first line of why a brief failed. A line that only
// introduces the output, such as "test failed:", takes the next one with it.
func firstLine(failure string) string {
	var first string
	for _, line := range strings.Split(failure, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if first != "" {
			return first + " " + line
		}
		if !strings.HasSuffix(line, ":") {
			return line
		}
		first = line
	}
	return first
}
