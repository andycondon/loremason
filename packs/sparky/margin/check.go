package margin

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Status is how one element, or the whole chain, came out. The zero value is
// NotChecked, so nothing passes by default.
type Status int

const (
	NotChecked Status = iota
	Short
	Pass
)

// String writes the status as the report prints it.
func (s Status) String() string {
	switch s {
	case Pass:
		return "pass"
	case Short:
		return "short"
	}
	return "not checked"
}

// Problem is one reason a step or chain isn't a pass: Short for a shortfall or
// an over-current, NotChecked for anything else.
type Problem struct {
	Status Status
	Text   string // a sentence
}

// notChecked makes a NotChecked problem of each text.
func notChecked(texts []string) []Problem {
	var out []Problem
	for _, t := range texts {
		out = append(out, Problem{NotChecked, t})
	}
	return out
}

// Step is one element's result.
type Step struct {
	Element     Element
	In          *Quantity // the voltage reaching it (a supply's own voltage); nil when it isn't known
	Current     *Quantity // the chain's current, when it parses
	Rating      *Quantity // its current rating, when it has a usable one, with the sign the chain gives
	Drop        *Quantity // a series element's drop, with the sign the chain gives
	How         string    // the values as written: "30 mohm × 4 A; Contact resistance, part_x", or "stated: <source>"
	Out         *Quantity // the voltage after a series element: In brought closer to zero by the drop, never past it
	Margin      *Quantity // the size of a load's In less the size of its lowest voltage: spare is positive on either rail
	Total       *Quantity // what reaches the part on both rails, added by size; nil when not added up
	TotalMargin *Quantity // Total less what the part needs; nil when Total is
	TotalHow    string    // where the needed total comes from, written as How is

	Status   Status    // NotChecked when any problem is, or the role is unknown; else Short when any is; else Pass
	Problems []Problem // why it is short or not checked
	Warnings []string  // what to check by hand; a warning never changes the status
}

// Report is the chain's result.
type Report struct {
	Chain    Chain
	Steps    []Step
	Problems []Problem // about the chain as a whole: its order, its current
	Result   Status
}

// Warnings counts the warnings of every step.
func (r Report) Warnings() int {
	n := 0
	for _, s := range r.Steps {
		n += len(s.Warnings)
	}
	return n
}

// Check computes the chain. It reads only records: the chain, the part records
// its elements link to, and the chains in Linked.
func Check(c Chain) Report { return checkWith(c, true) }

// checkWith is Check. totals false judges the chain as the other rail's (see
// total.go): every load's total is left out of its problems and figures, but not
// out of its warnings, and no warning is added about the chains its loads link
// to. Those loads usually link back to the chain Check was asked about, and a
// chain's own warnings don't come back to it through the other rail.
func checkWith(c Chain, totals bool) Report {
	r := Report{Chain: c}
	r.Problems = notChecked(orderProblems(c))
	cur, problems := currentOf(c)
	r.Problems = append(r.Problems, notChecked(problems)...)
	var in *Quantity // the voltage reaching the next element
	for i := range c.Elements {
		var s Step
		s, in = stepOf(c, i, in, cur, totals)
		r.Steps = append(r.Steps, s)
	}
	if totals {
		warnOfOtherRails(c, r.Steps)
	}
	r.Result = resultOf(r)
	return r
}

// volts is a computed voltage.
func volts(v float64) Quantity { return Quantity{Value: v, Unit: Volt, Number: v} }

// ---- Order ----

// orderProblems says what is wrong with the shape of the chain: a supply
// first and only first, a load last, every role known.
func orderProblems(c Chain) []string {
	if len(c.Elements) == 0 {
		return []string{"the chain has no elements"}
	}
	var out []string
	first, last := c.Elements[0], c.Elements[len(c.Elements)-1]
	if first.Role != Supply && first.Role != 0 {
		out = append(out, fmt.Sprintf("the chain must start with a supply, but %s is a %s", first.Name(), first.Role))
	}
	for i, e := range c.Elements {
		switch {
		case e.Role == 0:
			out = append(out, fmt.Sprintf("%s has no known role (supply, series or load)", e.Name()))
		case e.Role == Supply && i > 0:
			out = append(out, fmt.Sprintf("%s is a supply, but only the first element can be", e.Name()))
		}
	}
	if last.Role != Load && last.Role != 0 {
		out = append(out, fmt.Sprintf("the chain must end with a load, but %s is a %s", last.Name(), last.Role))
	}
	return out
}

// ---- Needs ----

// takes are the fields each role takes.
var takes = map[Role][]string{
	Supply: {fieldVoltage, fieldCurrentRating},
	Series: {fieldResistance, fieldDrop, fieldCurrentRating},
	Load:   {fieldVoltage, fieldTotal},
}

// needs says what is missing, not taken or unusable among the element's
// values. An element with no known role has none: the order check names it.
// totals false leaves a load's total unjudged, though it still counts as given.
func needs(e Element, totals bool) []string {
	name := e.Name()
	var out []string
	switch e.Role {
	case Supply:
		if e.Voltage == nil {
			out = append(out, fmt.Sprintf("%s needs `%s`", name, fieldVoltage))
		}
	case Load:
		if e.Voltage == nil && e.Total == nil {
			out = append(out, fmt.Sprintf("%s needs `%s` or `%s`", name, fieldVoltage, fieldTotal))
		}
	case Series:
		switch {
		case e.Resistance == nil && e.Drop == nil:
			out = append(out, fmt.Sprintf("%s needs `%s` or `%s`", name, fieldResistance, fieldDrop))
		case e.Resistance != nil && e.Drop != nil:
			out = append(out, fmt.Sprintf("%s has both `%s` and `%s`; give one", name, fieldResistance, fieldDrop))
		}
	}
	for _, c := range judged(e, totals) {
		if !slices.Contains(takes[e.Role], c.Field) {
			if e.Role != 0 {
				out = append(out, fmt.Sprintf("%s is a %s, which takes no `%s`", name, e.Role, c.Field))
			}
			continue
		}
		if p := valueProblem(valueSubject(name, c), c); p != "" {
			out = append(out, p)
		}
	}
	if e.OtherRail != nil && e.Role != Load && e.Role != 0 {
		out = append(out, fmt.Sprintf("%s is a %s, which takes no `%s`", name, e.Role, fieldOtherRail))
	}
	return out
}

// judged returns the values of e to judge, in the order of Given: all of them,
// but a load's total only when totals is true. It doesn't bound the warnings,
// which stepOf takes from every value.
func judged(e Element, totals bool) []*Cited {
	given := e.Given()
	if totals || e.Role != Load {
		return given
	}
	return slices.DeleteFunc(given, func(c *Cited) bool { return c == e.Total })
}

// valueProblem says why a value can't be used: it doesn't parse, it is in the
// wrong unit, it is a resistance, total or the chain's current below zero, or it
// is zero where zero is refused. A voltage, drop or current rating may be
// negative. subject names it in the message.
func valueProblem(subject string, c *Cited) string {
	switch {
	case c.Err != nil:
		return fmt.Sprintf("%s: %v", subject, c.Err)
	case c.Quantity.Unit != fieldUnit(c.Field):
		return fmt.Sprintf("%s is %s, not in %s", subject, c.Raw, fieldUnit(c.Field).symbol())
	case c.Quantity.Value < 0 && (c.Field == fieldResistance || c.Field == fieldCurrent):
		return fmt.Sprintf("%s is %s, below zero", subject, c.Raw)
	case c.Quantity.Value <= 0 && (c.Field == fieldCurrent || c.Field == fieldTotal):
		return fmt.Sprintf("%s is %s; it must be above zero", subject, c.Raw)
	case c.Quantity.Value == 0 && (c.Field == fieldVoltage || c.Field == fieldCurrentRating):
		return fmt.Sprintf("%s is %s; it can't be zero", subject, c.Raw)
	}
	return ""
}

// valueSubject names an element's value in a message: "`voltage` of e1 (Adapter)".
func valueSubject(name string, c *Cited) string { return fmt.Sprintf("`%s` of %s", c.Field, name) }

// usable returns the value's quantity when the element's role takes the field
// and the value has no problem and wasn't refused; nil otherwise.
func usable(e Element, c *Cited, cites citeSet) *Quantity {
	if c == nil || !slices.Contains(takes[e.Role], c.Field) || unusable(c, cites) {
		return nil
	}
	q := c.Quantity
	return &q
}

// unusable is the one home of "this value can't be used": it has a problem, or
// its citation was refused.
func unusable(c *Cited, cites citeSet) bool {
	return valueProblem("", c) != "" || cites[c].Refused
}

// ---- Citations ----

// conditionName writes a condition for a message: "no condition" when empty.
func conditionName(s string) string {
	if s == "" {
		return "no condition"
	}
	return s
}

// citeResult is what checking one value's citation found. It is one of: a
// Problem alone, which leaves the element not checked; a Problem with Refused,
// which says the cited number is not fit for its use (its label is not the
// worst case, it is the wrong end by size of a negative rating, or it is a
// total from a cell that also gives limits for each rail or has a voltage that
// isn't read and may be a limit), so the value is not used; or a Warning alone,
// which says the number may not be the worst case and doesn't stop the check.
// Refused blocks the voltage after the element, as a missing value does, because
// the cited number is known not to be the worst case or, for a total, can't be
// told from one rail's limit. A Problem without Refused (a
// mismatch with the part) doesn't block it: it is likely a typo of a right
// value, and the value is still used.
type citeResult struct {
	Problem, Warning string
	Refused          bool
}

// citeSet is the result for each of an element's values that has one.
type citeSet map[*Cited]citeResult

// worst is the label a cited value must have to be the worst case for its
// field, by size (the distance from zero): the highest resistance, drop or
// current rating, and the lowest voltage (a supply's lowest, a load's lowest
// supply, on one rail or in total). A negative rating whose cell gives both its
// ends is judged by size, whatever its labels say, and a drop or current rating
// from a cell with ends on both sides of zero may not be it (see labelResult).
func worst(field string) label {
	if field == fieldVoltage || field == fieldTotal {
		return labelMin
	}
	return labelMax
}

// citations says what is wrong with how the element's values cite a part's
// ratings or a source: for each value, the first failure only. A value is not
// compared with a part unless it cites a rating, so a stated value never is.
// It is the one home of "exactly one of rating or source".
func citations(c Chain, e Element) citeSet {
	out := citeSet{}
	for _, v := range e.Given() {
		if r := citation(c, e, v); r != (citeResult{}) {
			out[v] = r
		}
	}
	return out
}

// citation checks one value: rating or source, then the part's row, condition,
// accepts and value, then, for a total, the cell it comes from, then whether the
// number is the worst case. It returns one of three outcomes: a Problem (the first one
// found), a Refused Problem (a total's cell gives limits for each rail or has a
// voltage that isn't read and may be a limit, or the number isn't the worst
// case), or a Warning (the number may not be the worst case); the zero
// citeResult when the value is fine.
func citation(c Chain, e Element, v *Cited) citeResult {
	el := e.Name()
	subject := valueSubject(el, v)
	switch {
	case (v.Rating == "") == (v.Source == ""):
		return citeResult{Problem: subject + " needs exactly one of `rating` or `source`"}
	case v.Condition != "" && v.Rating == "":
		return citeResult{Problem: fmt.Sprintf("`%s` of %s goes with a rating, not a stated value", keyCondition, el)}
	case v.Rating == "":
		return citeResult{}
	case e.Part == nil:
		return citeResult{Problem: subject + " cites a rating, but has no part record"}
	}
	x := e.Part.ID
	rows, ok, err := ratingsOf(e.Part)
	if !ok {
		return citeResult{Problem: fmt.Sprintf("%s cites a rating, but links to %s, which has no Ratings table", subject, x)}
	}
	if err != nil {
		return citeResult{Problem: err.Error()}
	}
	item, condition := collapse(v.Rating), collapse(v.Condition)
	var named, matching []Rating // rows of the item; those also at the condition
	for _, r := range rows {
		if collapse(r.Item) != item {
			continue
		}
		named = append(named, r)
		if collapse(r.Condition) == condition {
			matching = append(matching, r)
		}
	}
	if len(named) == 0 {
		return citeResult{Problem: fmt.Sprintf("%s states no rating `%s`", x, v.Rating)}
	}
	if len(matching) == 0 {
		var conds []string
		for _, r := range named {
			conds = append(conds, conditionName(collapse(r.Condition)))
		}
		return citeResult{Problem: fmt.Sprintf("%s gives `%s` only at %s, not at %s", x, v.Rating, strings.Join(conds, ", "), conditionName(condition))}
	}
	if condition != "" && !slices.Contains(c.Accepts, condition) {
		accepts := "it accepts none"
		if len(c.Accepts) > 0 {
			accepts = "it accepts: " + strings.Join(c.Accepts, ", ")
		}
		return citeResult{Problem: fmt.Sprintf("%s is rated at %s, which the chain doesn't accept (%s)", subject, condition, accepts)}
	}
	if v.Err != nil {
		return citeResult{} // the value doesn't parse: the Needs check says so
	}
	problem, found := holds(x, v, matching)
	if problem != "" {
		return citeResult{Problem: problem}
	}
	if v.Field == fieldTotal {
		if r := totalCellResult(x, subject, v, matching); r.Refused {
			return r
		}
	}
	return labelResult(x, subject, v, found)
}

// verdictKind is what one cell says of a cited number. The kinds are declared in
// the order that decides when several cells hold the number: the first one any
// cell gives wins. So a number some cell surely gives as the worst case is fine;
// else one with ends of mixed signs, or else in doubt, is warned of; else a cell
// that says it isn't the worst case gets it refused; and only a number with no
// label in every cell is used with a warning to check it by hand.
type verdictKind int

const (
	sure        verdictKind = iota // the worst case for its field
	mixedSigns                     // a cell with ends of mixed signs: either end may be the limit
	inDoubt                        // it may not be the worst case
	wrongBySize                    // the other end of a negative rating
	wrongLabel                     // labelled as something else
	noLabel
)

// verdict is one cellValue judged for a field.
type verdict struct {
	kind  verdictKind
	label label  // what the number is instead, when wrongBySize or wrongLabel
	other bool   // inDoubt or noLabel because of another negative number in the cell, so labelling this one can't settle it
	cell  string // the cell that says so
}

// judge says what t's cell says of it as the cited number of field. A drop or
// current rating from a cell with a negative and a positive end is mixedSigns,
// whatever its label, unless it is a typ or nom. Elsewhere, where a cell gives
// both ends of a negative rating, size decides which the number is, whatever its
// label: the end nearest zero is the minimum, the other the maximum. Where only
// the first of two ends is sure, the second is wrong by size when it is the wrong
// end beside the first. Otherwise, where it gives no second end, a negative
// voltage labelled min or max is in doubt, and so is a negative drop or current
// rating labelled max in a cell with a negative min that isn't taken as its other
// end. Otherwise the label decides.
func judge(field string, cited float64, t cellValue) verdict {
	need := worst(field)
	// the end that is the worst case, what the other one is, and what says by
	// size alone that a number isn't the worst case
	wanted, other, beyond := atNearest, labelMax, pastFirst
	if need == labelMax {
		wanted, other, beyond = atFarthest, labelMin, shortOfFirst
	}
	otherSide := negativeEnd
	if cited < 0 {
		otherSide = positiveEnd
	}
	l, minus := t.label, t.Number < 0
	of := func(kind verdictKind) verdict { return verdict{kind: kind, cell: t.cell} }
	insteadOf := func(kind verdictKind, l label) verdict { return verdict{kind: kind, label: l, cell: t.cell} }
	another := func(kind verdictKind, has bool) verdict { return verdict{kind: kind, other: has, cell: t.cell} }
	switch {
	case (field == fieldDrop || field == fieldCurrentRating) && t.ends&otherSide != 0:
		if l != labelTyp && l != labelNom {
			return of(mixedSigns)
		}
		return insteadOf(wrongLabel, l)
	case t.ends&(atNearest|atFarthest) != 0:
		if t.ends&wanted != 0 {
			return of(sure)
		}
		return insteadOf(wrongBySize, other)
	case t.ends&beyond != 0:
		return insteadOf(wrongBySize, other)
	case minus && field == fieldVoltage && (l == labelMin || l == labelMax):
		return another(inDoubt, t.ends&anotherNegative != 0)
	case t.ends&leftOutMin != 0 && l == labelMax && need == labelMax:
		return another(inDoubt, true)
	case l == need:
		return of(sure)
	case l != unlabelled:
		return insteadOf(wrongLabel, l)
	case field == fieldVoltage:
		return another(noLabel, t.ends&anotherNegative != 0)
	}
	return another(noLabel, need == labelMax && t.ends&leftOutMin != 0)
}

// labelResult judges a cited number by what each cell that holds it says of it
// (see judge), and words the verdict that decides (see verdictKind). A refusal
// for a label names every label found.
func labelResult(x, subject string, v *Cited, found []cellValue) citeResult {
	need := worst(v.Field)
	decides := verdict{kind: noLabel}
	var labels []string // what the number is instead of the worst case
	var negative bool
	for _, t := range found {
		negative = negative || t.Number < 0
		got := judge(v.Field, v.Quantity.Number, t)
		// Of two alike, the one that tells of another negative number is worded.
		if got.kind < decides.kind || got.kind == decides.kind && !decides.other {
			decides = got
		}
		if (got.kind == wrongBySize || got.kind == wrongLabel) && !slices.Contains(labels, got.label.String()) {
			labels = append(labels, got.label.String())
		}
	}
	end := "nearest zero"
	if need == labelMax {
		end = "farthest from zero"
	}
	warning := func(format string, args ...any) citeResult {
		head := fmt.Sprintf("%s is %s, which %s gives in `%s`", subject, v.Raw, x, v.Rating)
		return citeResult{Warning: head + fmt.Sprintf(format, args...)}
	}
	refusal := func(format string, args ...any) citeResult {
		head := fmt.Sprintf("%s is %s, which ", subject, v.Raw)
		return citeResult{Refused: true, Problem: head + fmt.Sprintf(format, args...)}
	}
	switch {
	case decides.kind == sure:
		return citeResult{}
	case decides.kind == mixedSigns:
		return warning(" as `%s`, a cell with ends of mixed signs, so the other end may be the worst case: check the datasheet, then state the value with `source:`, or give each direction a row of its own, its limit labelled max, and cite that row (with `mason revise` if the part is sealed)", decides.cell)
	case decides.other && (decides.kind == inDoubt || decides.kind == noLabel):
		var rewrites string
		if r := negativeRewrites(decides.cell, v.Quantity.Unit); r != nil {
			rewrites = "; the cell has a number that isn't read: " + strings.Join(r, "; ")
		}
		return warning(" as `%s`, a cell with another negative number that isn't read as the rating's other end, so it may not be the rating's %s by size, the end %s: check the datasheet, and if it gives both ends, write the two alone as min and max, in the form `min -5.5 V, max -4.5 V`, with any condition in brackets after both (with `mason revise` if the part is sealed); otherwise state the value with `source:`%s", decides.cell, need, end, rewrites)
	case decides.kind == inDoubt:
		return warning(" with no second negative end, so it may not be the rating's %s by size, the end %s: check the datasheet, and if it gives both ends, write both in the cell, as min and max (with `mason revise` if the part is sealed); otherwise state the value with `source:`", need, end)
	case decides.kind == noLabel && negative && v.Field == fieldVoltage:
		return warning(" with no min, typ or max; the chain needs its %s by size, the end %s: if the datasheet gives both ends, write both in the cell, as min and max (with `mason revise` if the part is sealed); otherwise state the value with `source:`", need, end)
	case decides.kind == noLabel:
		return warning(" with no min, typ or max; the chain needs its %s: if the datasheet labels it %s, add `%s` to the cell (with `mason revise` if the part is sealed); otherwise state the value with `source:`", need, need.Word(), need.Word())
	case decides.kind == wrongBySize:
		return refusal("is the %s by size of the negative rating %s gives in `%s`; the chain needs its %s: cite the end %s, or state the value with `source:` saying why", decides.label, x, v.Rating, need, end)
	}
	return refusal("%s labels %s in `%s`; the chain needs its %s: cite the cell's %s, or state the value with `source:` saying why", x, strings.Join(labels, " and "), v.Rating, need, need)
}

// isCited reports whether the cell's value t is the cited number q: the same
// unit, prefix, size and sign. A plus-or-minus number has either sign, and zero
// none.
func isCited(t cellValue, q Quantity) bool {
	return t.Unit == q.Unit && t.Prefix == q.Prefix && math.Abs(t.Number) == math.Abs(q.Number) && (t.plusMinus || t.Number == q.Number)
}

// holds checks the cited value against the cells of the rows that match: it
// passes when some cell has the cited number, as isCited reads it, and then
// returns those numbers, each with what its own cell says of it. Otherwise it
// says which is wrong, the most telling first: no value in the unit, the other
// sign, the same number in another prefix, or no such number. A number a cell
// has only as a rate doesn't pass, and it says so first. When a cell has a
// number in the unit that isn't read, it never says there is no value in the
// unit, and it also says how to rewrite that number, or that it is unsettled.
func holds(x string, v *Cited, matching []Rating) (string, []cellValue) {
	q := v.Quantity
	unit := q.Unit.symbol()
	var inUnit bool          // some cell has a value in the unit
	var written []string     // the prefixes the first cell with the number writes it in
	var writtenIn string     // that cell
	var found []cellValue    // the number, as the cited value has it
	var otherSign string     // the number with the other sign, as the first such cell has it
	var signIn string        // that cell
	var rate *cellRate       // the first rate that has the cited number
	var unreadCells []string // each cell with a number in the unit that isn't read, and how to rewrite it
	for _, r := range matching {
		var prefixes []string
		read, unread, rates := cellValues(r.Value)
		for _, t := range rates {
			if t.Unit != q.Unit {
				continue
			}
			inUnit = true
			if rate == nil && isCited(cellValue{Quantity: t.Quantity, plusMinus: t.plusMinus}, q) {
				rate = &t
			}
		}
		var rewrites []string
		for _, n := range unread {
			if n.unit == q.Unit {
				rewrites = append(rewrites, n.rewrite())
			}
		}
		if rewrites != nil {
			unreadCells = append(unreadCells, fmt.Sprintf("`%s` has a number that isn't read: %s", r.Value, strings.Join(rewrites, "; ")))
		}
		for _, t := range read {
			if t.Unit != q.Unit {
				continue
			}
			inUnit = true
			if math.Abs(t.Number) != math.Abs(q.Number) {
				continue
			}
			if t.Prefix == q.Prefix {
				switch {
				case isCited(t, q):
					found = append(found, t)
				case otherSign == "":
					otherSign, signIn = strconv.FormatFloat(t.Number, 'f', -1, 64), r.Value
				}
				continue
			}
			if !slices.Contains(prefixes, t.Prefix) {
				prefixes = append(prefixes, t.Prefix)
			}
		}
		if written == nil && prefixes != nil {
			written, writtenIn = prefixes, r.Value
		}
	}
	if found != nil {
		return "", found
	}
	var problem string
	switch {
	case rate != nil:
		problem = fmt.Sprintf("%s's value for `%s` is `%s`, where %s %s is a rate, per %s: work out the value for the design and state it with `source:`, or, if it isn't a rate, write the two apart in the part record (with `mason revise` if it is sealed)",
			x, v.Rating, rate.cell, strconv.FormatFloat(rate.Number, 'f', -1, 64), rate.Prefix+unit, rate.per)
	case !inUnit && unreadCells == nil:
		problem = fmt.Sprintf("%s's value for `%s` is `%s`, which gives no value in %s", x, v.Rating, matching[0].Value, unit)
	case otherSign != "":
		problem = fmt.Sprintf("%s's value for `%s` is `%s`, where the sign differs: it gives %s %s, not %s %s", x, v.Rating, signIn, otherSign, q.Prefix+unit, strconv.FormatFloat(q.Number, 'f', -1, 64), q.Prefix+unit)
	case written != nil:
		for i, p := range written {
			written[i] = p + unit
		}
		problem = fmt.Sprintf("%s's value for `%s` is `%s`, in %s, not %s", x, v.Rating, writtenIn, strings.Join(written, ", "), q.Prefix+unit)
	default:
		problem = fmt.Sprintf("%s's value for `%s` is `%s`, which doesn't hold %s %s", x, v.Rating, matching[0].Value, strconv.FormatFloat(q.Number, 'f', -1, 64), q.Prefix+unit)
	}
	if unreadCells != nil {
		problem += "; " + strings.Join(unreadCells, "; ") + ", in the part record (with `mason revise` if it is sealed)"
	}
	return problem, nil
}

// ---- Current ----

// currentOf reads the chain's current: nil, with what is wrong, unless it
// parses as a current above zero.
func currentOf(c Chain) (*Quantity, []string) {
	cur := c.Current
	if strings.TrimSpace(cur.Raw) == "" {
		return nil, []string{"the chain's `current` is empty: give the current at full load, such as 4 A"}
	}
	if p := valueProblem("the chain's `"+fieldCurrent+"`", &cur); p != "" {
		return nil, []string{p}
	}
	q := cur.Quantity
	return &q, nil
}

const currentUnknown = "the chain's current isn't known"

// ---- Steps: Drop, Shortfall ----

// blocksVoltage reports whether the element's own values leave the voltage
// after it unknown: a supply's `voltage`, or a series element's `resistance` or
// `drop`, is missing, given twice, unusable or refused for its label. Nothing
// else does: not a `current_rating` problem, and not a load's.
func blocksVoltage(e Element, cites citeSet) bool {
	bad := func(c *Cited) bool { return c != nil && unusable(c, cites) }
	switch e.Role {
	case Supply:
		return e.Voltage == nil || bad(e.Voltage)
	case Series:
		return (e.Resistance == nil) == (e.Drop == nil) || bad(e.Resistance) || bad(e.Drop)
	}
	return e.Role == 0
}

// stepOf computes element i given the voltage reaching it (nil when unknown)
// and the chain's current (nil when unknown). It returns the step and the
// voltage reaching the next element. totals is as for checkWith.
func stepOf(c Chain, i int, in, cur *Quantity, totals bool) (Step, *Quantity) {
	e := c.Elements[i]
	name := e.Name()
	cites := citations(c, e)
	s := Step{Element: e, Current: cur, Problems: notChecked(needs(e, totals)), Rating: usable(e, e.CurrentRating, cites)}
	for _, v := range judged(e, totals) {
		if r := cites[v]; r.Problem != "" {
			s.Problems = append(s.Problems, Problem{NotChecked, r.Problem})
		}
	}
	// Every value's warning is kept, a total's even when it is left unjudged, since a
	// total on the other rail rests on it.
	for _, v := range e.Given() {
		if r := cites[v]; r.Warning != "" {
			s.Warnings = append(s.Warnings, r.Warning)
		}
	}
	if e.Role == Load && e.Total != nil && e.Voltage == nil {
		s.Warnings = append(s.Warnings, fmt.Sprintf("%s gives only `%s`, so nothing checked each rail's own limit: if the part has one, give it as the load's `%s`", name, fieldTotal, fieldVoltage))
	}
	blocked := blocksVoltage(e, cites)
	next := in
	if blocked {
		next = nil
	}
	addProblem := func(status Status, text string) {
		for _, p := range s.Problems {
			if p.Text == text {
				return
			}
		}
		s.Problems = append(s.Problems, Problem{status, text})
	}
	needCurrent := func() { // the step needs the current and it isn't known
		addProblem(NotChecked, currentUnknown)
		next = nil
	}

	switch e.Role {
	case Supply:
		s.In = usable(e, e.Voltage, cites)
		s.How = how(e, e.Voltage, "")
		if s.In != nil && i == 0 && !blocked {
			next = s.In
		}
	case Series:
		s.In = in
		switch {
		case e.Drop != nil:
			s.How = how(e, e.Drop, "")
		case e.Resistance != nil:
			s.How = how(e, e.Resistance, c.Current.Raw)
		}
		if !blocked {
			var drop *Quantity
			switch {
			case e.Drop != nil:
				drop = usable(e, e.Drop, cites)
			case cur == nil:
				needCurrent()
			default:
				d := volts(e.Resistance.Quantity.Value * cur.Value)
				drop = &d
			}
			if drop != nil {
				s.Drop = drop
				next = nil
				if in != nil {
					out, ranOut := towardZero(*in, *drop)
					if ranOut {
						addProblem(Short, fmt.Sprintf("its drop of %s is bigger in size than the %s reaching it, so the voltage runs out and leaves 0 V", size(*drop), in))
					}
					s.Out = &out
					next = &out
				}
			}
		}
	case Load:
		s.In = in
		s.How = how(e, e.Voltage, "")
		floor, supply := usable(e, e.Voltage, cites), supplyVoltage(c)
		otherSide := floor != nil && supply != nil && (floor.Value < 0) != (supply.Value < 0)
		if otherSide {
			addProblem(NotChecked, fmt.Sprintf("%s needs %s, but the supply gives %s: their signs differ", name, floor, supply))
		}
		if in == nil {
			addProblem(NotChecked, fmt.Sprintf("%s can't be checked because the voltage reaching it isn't known", name))
		} else if floor != nil && !otherSide {
			m := volts(math.Abs(in.Value) - math.Abs(floor.Value))
			s.Margin = &m
			if Below(m, volts(0)) {
				short := "%s reaches it, below its %s minimum, short by %s"
				if floor.Value < 0 { // "below" would read backwards
					short = "%s reaches it, closer to zero than the %s it needs, short by %s"
				}
				addProblem(Short, fmt.Sprintf(short, in, floor, volts(-m.Value)))
			}
		}
		if totals && e.Total != nil {
			checkTotal(c, &s, cites, addProblem)
		}
	}

	if s.Rating != nil {
		switch {
		case cur == nil:
			needCurrent()
		case Below(size(*s.Rating), *cur):
			addProblem(Short, fmt.Sprintf("%s runs through it, above its %s rating", cur, size(*s.Rating)))
		}
	}

	s.Status = statusOf(e.Role == 0, s.Problems)
	return s, next
}

// size is q's distance from zero, which is what sums and comparisons go by.
func size(q Quantity) Quantity {
	q.Value, q.Number = math.Abs(q.Value), math.Abs(q.Number)
	return q
}

// towardZero is the voltage left after a drop of either sign: in brought closer
// to zero by the drop's size. It never crosses zero. ranOut says the drop is
// bigger than a voltage that wasn't already zero.
func towardZero(in, drop Quantity) (out Quantity, ranOut bool) {
	left := size(in).Value - size(drop).Value
	if left <= tolerance {
		return volts(0), in.Value != 0 && left < -tolerance
	}
	return volts(math.Copysign(left, in.Value)), false
}

// supplyVoltage is the voltage of the supply that starts the chain; nil when
// there is none that can be used.
func supplyVoltage(c Chain) *Quantity {
	if len(c.Elements) == 0 || c.Elements[0].Role != Supply {
		return nil
	}
	e := c.Elements[0]
	return usable(e, e.Voltage, citations(c, e))
}

// statusOf is NotChecked when any problem is, or the role is unknown; else
// Short when any problem is; else Pass.
func statusOf(unknownRole bool, problems []Problem) Status {
	status := Pass
	if unknownRole {
		status = NotChecked
	}
	for _, p := range problems {
		if p.Status == NotChecked || (p.Status == Short && status == Pass) {
			status = p.Status
		}
	}
	return status
}

// how writes a value as the chain gives it: a stated value with its source, a
// cited one with the row's item and the part's ID. A resistance comes with the
// current it is multiplied by.
func how(e Element, c *Cited, current string) string {
	if c == nil {
		return ""
	}
	var parts []string
	if c.Field == fieldResistance && current != "" {
		parts = append(parts, c.Raw+" × "+current)
	}
	switch {
	case c.Rating != "" && e.Part != nil:
		parts = append(parts, c.Rating+", "+e.Part.ID)
	case c.Rating != "":
		parts = append(parts, c.Rating)
	case c.Source != "":
		parts = append(parts, "stated: "+c.Source)
	}
	return strings.Join(parts, "; ")
}

// ---- Result ----

// resultOf is Short when any step is short; otherwise Pass only when nothing is
// wrong with the chain, it has a load, and every step passes.
func resultOf(r Report) Status {
	loads := 0
	pass := len(r.Problems) == 0
	for _, s := range r.Steps {
		if s.Status == Short {
			return Short
		}
		pass = pass && s.Status == Pass
		if s.Element.Role == Load {
			loads++
		}
	}
	if pass && loads > 0 {
		return Pass
	}
	return NotChecked
}
