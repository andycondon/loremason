package margin

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
)

// This file is the rule for a load's total, what its part needs from the
// negative rail to the positive one. What reaches the part on this rail and on
// the other, added by size, must not be below it. The other rail's chain is
// judged on everything but its loads' totals, so two chains never wait for each
// other. A total rests on the other rail's numbers, so warnings there are warned
// of here, once, by the chain's name.

// checkTotal checks the total of the load s, whose In is already set: it sets
// s's total figures and gives addProblem why the total is short or not checked.
func checkTotal(c Chain, s *Step, cites citeSet, addProblem func(Status, string)) {
	e := s.Element
	s.TotalHow = how(e, e.Total, "")
	need := usable(e, e.Total, cites)
	other, reasons := otherRail(c, e, need)
	for _, r := range reasons {
		addProblem(NotChecked, e.Name()+": "+r)
	}
	// A total or voltage that isn't known already has its own problem.
	if len(reasons) > 0 || need == nil || s.In == nil {
		return
	}
	sum := volts(size(*s.In).Value + size(*other).Value)
	margin := volts(sum.Value - need.Value)
	s.Total, s.TotalMargin = &sum, &margin
	if Below(sum, *need) {
		addProblem(Short, fmt.Sprintf("%s: %s in total reaches it, below the %s it needs in total, short by %s", e.Name(), sum, need, volts(-margin.Value)))
	}
}

// warnOfOtherRails adds one warning for each other rail's chain that a total
// rests on and that has warnings of its own, on the first load in steps that
// gives a total and links there. It repeats and counts none of them: that
// chain's own report can show one more, about this chain.
func warnOfOtherRails(c Chain, steps []Step) {
	seen := map[string]bool{}
	for i, s := range steps {
		e := s.Element
		if e.Role != Load || e.Total == nil || e.OtherRail == nil || seen[e.OtherRail.ID] {
			continue
		}
		id := e.OtherRail.ID
		seen[id] = true
		if linked, ok := c.Linked[id]; ok && linked.Err == nil && checkWith(linked.Chain, false).Warnings() > 0 {
			steps[i].Warnings = append(steps[i].Warnings, fmt.Sprintf("%s: the other rail's chain, %s, has warnings, and this total rests on its numbers: look at them with `sparky margin %s`", e.Name(), id, id))
		}
	}
}

// totalCellResult refuses a total cited from a cell that also gives limits for
// each rail, since such a number can be below what the part needs in total: a
// cell, among the matching rows' that hold the cited number, which gives it as
// a plus-or-minus number, gives more than one minimum, has a plus-or-minus
// sign that belongs to no number, as one before a whole range does, or has a
// voltage that isn't read and may be a limit. It is the zero citeResult when no
// cell does.
func totalCellResult(x, subject string, v *Cited, matching []Rating) citeResult {
	for _, r := range matching {
		values, unread, _ := cellValues(r.Value)
		cited := func(t cellValue) bool { return isCited(t, v.Quantity) }
		if !slices.ContainsFunc(values, cited) {
			continue
		}
		var why string
		switch {
		case slices.ContainsFunc(values, func(t cellValue) bool { return cited(t) && t.plusMinus }):
			why = whyEachRail
		case minimums(values) > 1:
			why = "the cell gives more than one minimum"
		case hasStrayPlusMinus(r.Value):
			why = whyEachRail
		case len(unreadLimits(unread)) > 0:
			return citeResult{Refused: true, Problem: fmt.Sprintf("%s is %s, which %s gives in `%s` as `%s`; the cell has a voltage that isn't read, which may be a second minimum or a rail's limit: %s, in the part record (with `mason revise` if the part is sealed)", subject, v.Raw, x, v.Rating, r.Value, strings.Join(unreadLimits(unread), "; "))}
		default:
			continue
		}
		return citeResult{Refused: true, Problem: fmt.Sprintf("%s is %s, which %s gives in `%s` as `%s`; %s: give the total and each rail's limits rows of their own in the part record (with `mason revise` if the part is sealed)", subject, v.Raw, x, v.Rating, r.Value, why)}
	}
	return citeResult{}
}

// unreadLimits gives the rewrite clause of each voltage that isn't read and may
// be a minimum or a rail's limit. That is every one not labelled typ, nom or
// max. For an unsettled one, the clause says that it is unsettled.
func unreadLimits(unread []unreadNumber) []string {
	var rewrites []string
	for _, n := range unread {
		if n.unit == Volt && n.label != labelTyp && n.label != labelNom && n.label != labelMax {
			rewrites = append(rewrites, n.rewrite())
		}
	}
	return rewrites
}

// whyEachRail is why a total is refused from a cell with a plus-or-minus sign.
const whyEachRail = "a `±` number is a limit for each rail"

// hasStrayPlusMinus reports whether cell has a plus-or-minus sign that belongs
// to no number: something other than spaces stands between it and the start of
// the next number, or no number follows it.
func hasStrayPlusMinus(cell string) bool {
	owned := map[int]bool{} // where the text before a number ends, spaces aside
	for _, loc := range numberLocations(cell) {
		owned[len(strings.TrimRightFunc(cell[:loc[0]], unicode.IsSpace))] = true
	}
	for end := 1; end <= len(cell); end++ {
		if !owned[end] && plusMinusAtEnd.MatchString(cell[:end]) {
			return true
		}
	}
	return false
}

// minimums counts the different voltages among a cell's values that may be a
// minimum: those labelled min, and the plus-or-minus ones with no label, since
// each of those may be a rail's.
func minimums(values []cellValue) int {
	var found []float64
	for _, t := range values {
		may := t.label == labelMin || (t.plusMinus && t.label == unlabelled)
		if t.Unit == Volt && may && !slices.ContainsFunc(found, func(f float64) bool { return math.Abs(f-t.Value) <= tolerance }) {
			found = append(found, t.Value)
		}
	}
	return len(found)
}

// otherRail finds what reaches e's part on the other rail: the voltage at the
// load there that is the same part and links back, the smallest by size when
// several do. A load there that links to a third chain is left out, but one that
// is the same part and has no link keeps the total from being checked, when
// another there links back: it may be the one to add. reasons says everything
// that keeps e's total from being checked; the voltage is nil when there is any.
// need is e's total, nil when it can't be used.
func otherRail(c Chain, e Element, need *Quantity) (in *Quantity, reasons []string) {
	if e.OtherRail == nil {
		reasons = append(reasons, fmt.Sprintf("the total needs a link to the other rail's chain, given as `%s`", fieldOtherRail))
	}
	if e.Part == nil {
		reasons = append(reasons, fmt.Sprintf("the total needs a `%s`, to find the same part's load on the other rail", fieldPart))
	}
	if e.OtherRail == nil {
		return nil, reasons
	}
	id := e.OtherRail.ID
	say := func(format string, args ...any) {
		reasons = append(reasons, "the other rail's chain, "+id+", "+fmt.Sprintf(format, args...))
	}
	linked, ok := c.Linked[id]
	switch {
	case !ok:
		say("wasn't read")
		return nil, reasons
	case linked.Err != nil:
		say("can't be read: %v", linked.Err)
		return nil, reasons
	}
	other := linked.Chain
	report := checkWith(other, false)

	var back []int        // the loads there that are e's part and link to this chain
	var unlinked []string // the names of those that are e's part and link to none
	samePart := false
	for i, o := range other.Elements {
		if o.Role != Load || e.Part == nil || o.Part == nil || o.Part.ID != e.Part.ID {
			continue
		}
		samePart = true
		switch {
		case o.OtherRail == nil:
			unlinked = append(unlinked, o.Name())
		case o.OtherRail.ID == c.Node.ID:
			back = append(back, i)
		}
	}
	switch {
	case e.Part == nil: // already said: there is no part to look for
	case !samePart:
		say("has no load of the same part")
	case back == nil:
		say("is no match: its load doesn't link back to %s", c.Node.ID)
	default:
		for _, name := range unlinked {
			say("has a load of the same part with no `%s`: %s", fieldOtherRail, name)
		}
	}

	here, there := supplyVoltage(c), supplyVoltage(other)
	if here != nil && there != nil && (here.Value < 0) == (there.Value < 0) {
		say("starts at %s and this one at %s: the two supplies have the same sign", there, here)
	}

	noTotal := false
	for _, i := range back {
		o := other.Elements[i]
		cites := citations(other, o)
		total := usable(o, o.Total, cites)
		switch {
		case total == nil || cites[o.Total].Problem != "":
			noTotal = true
		case need != nil && math.Abs(total.Value-need.Value) > tolerance:
			say("needs %s in total and this one %s: the two loads give different totals", total, need)
		}
		if v := report.Steps[i].In; v != nil && (in == nil || math.Abs(v.Value) < math.Abs(in.Value)) {
			in = v
		}
	}
	if noTotal {
		say("has a load that gives no total that can be used")
	}
	if report.Result != Pass {
		say("doesn't pass, leaving its totals aside: it is %s", report.Result)
	}
	if reasons != nil || in == nil {
		return nil, reasons
	}
	return in, nil
}
