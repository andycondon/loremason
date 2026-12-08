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
	Element  Element
	In       *Quantity // the voltage reaching it (a supply's own voltage); nil when it isn't known
	Current  *Quantity // the chain's current, when it parses
	Rating   *Quantity // its current rating, when it has a usable one
	Drop     *Quantity // a series element's drop
	How      string    // the values as written: "30 mohm × 4 A; Contact resistance, part_x", or "stated: <source>"
	Out      *Quantity // the voltage after a series element
	Margin   *Quantity // a load's In less its lowest voltage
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

// Check computes the chain. It reads only records: the chain and the part
// records its elements link to.
func Check(c Chain) Report {
	r := Report{Chain: c}
	r.Problems = notChecked(orderProblems(c))
	cur, problems := currentOf(c)
	r.Problems = append(r.Problems, notChecked(problems)...)
	var in *Quantity // the voltage reaching the next element
	for i := range c.Elements {
		var s Step
		s, in = stepOf(c, i, in, cur)
		r.Steps = append(r.Steps, s)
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
	Load:   {fieldVoltage},
}

// needs says what is missing, not taken or unusable among the element's
// values. An element with no known role has none: the order check names it.
func needs(e Element) []string {
	name := e.Name()
	var out []string
	switch e.Role {
	case Supply, Load:
		if e.Voltage == nil {
			out = append(out, fmt.Sprintf("%s needs `%s`", name, fieldVoltage))
		}
	case Series:
		switch {
		case e.Resistance == nil && e.Drop == nil:
			out = append(out, fmt.Sprintf("%s needs `%s` or `%s`", name, fieldResistance, fieldDrop))
		case e.Resistance != nil && e.Drop != nil:
			out = append(out, fmt.Sprintf("%s has both `%s` and `%s`; give one", name, fieldResistance, fieldDrop))
		}
	}
	for _, c := range e.Given() {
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
	return out
}

// valueProblem says why a value can't be used: it doesn't parse, it is in the
// wrong unit, or it is below zero (or zero, where zero is refused). subject
// names it in the message.
func valueProblem(subject string, c *Cited) string {
	switch {
	case c.Err != nil:
		return fmt.Sprintf("%s: %v", subject, c.Err)
	case c.Quantity.Unit != fieldUnit(c.Field):
		return fmt.Sprintf("%s is %s, not in %s", subject, c.Raw, fieldUnit(c.Field).symbol())
	case c.Quantity.Value < 0:
		return fmt.Sprintf("%s is %s, below zero", subject, c.Raw)
	case c.Quantity.Value == 0 && (c.Field == fieldVoltage || c.Field == fieldCurrentRating || c.Field == fieldCurrent):
		return fmt.Sprintf("%s is %s; it must be above zero", subject, c.Raw)
	}
	return ""
}

// valueSubject names an element's value in a message: "`voltage` of e1 (Adapter)".
func valueSubject(name string, c *Cited) string { return fmt.Sprintf("`%s` of %s", c.Field, name) }

// usable returns the value's quantity when the element's role takes the field
// and the value has no problem and wasn't refused for its label; nil
// otherwise.
func usable(e Element, c *Cited, cites citeSet) *Quantity {
	if c == nil || !slices.Contains(takes[e.Role], c.Field) || unusable(c, cites) {
		return nil
	}
	q := c.Quantity
	return &q
}

// unusable is the one home of "this value can't be used": it has a problem, or
// its label is not the worst case for its use.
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
// which says the cited number's label is not the worst case for its use, so
// the value is not used; or a Warning alone, which doesn't stop the check.
// Refused blocks the voltage after the element, as a missing value does,
// because a wrong label is a known non-worst value. A Problem without Refused
// (a mismatch with the part) doesn't block it: it is likely a typo of a right
// value, and the value is still used.
type citeResult struct {
	Problem, Warning string
	Refused          bool
}

// citeSet is the result for each of an element's values that has one.
type citeSet map[*Cited]citeResult

// worst is the label a cited value must have to be the worst case for its
// field: the highest resistance, drop or current rating, and the lowest
// voltage (a supply's lowest, a load's lowest supply).
func worst(field string) label {
	if field == fieldVoltage {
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
// accepts and value, then the label of the number. It returns one of three
// outcomes: a Problem (the first one found), a Refused Problem (the label is
// not the worst case), or a Warning (the number has no label); the zero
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
	problem, labels := holds(x, v, matching)
	if problem != "" {
		return citeResult{Problem: problem}
	}
	return labelResult(x, subject, v, labels)
}

// labelResult judges the labels a part's cells give a cited number. A number
// that is also labelled with the worst case for its field is fine. If every
// label is missing the number is used, with a warning to check it by hand;
// otherwise it is refused.
func labelResult(x, subject string, v *Cited, labels []label) citeResult {
	need := worst(v.Field)
	if slices.Contains(labels, need) {
		return citeResult{}
	}
	var found []string
	for _, l := range labels {
		if l != unlabelled && !slices.Contains(found, l.String()) {
			found = append(found, l.String())
		}
	}
	if len(found) == 0 {
		return citeResult{Warning: fmt.Sprintf("%s is %s, which %s gives in `%s` with no min, typ or max; the chain needs its %s: if the datasheet labels it %s, add `%s` to the cell (with `mason revise` if the part is sealed); otherwise state the value with `source:`", subject, v.Raw, x, v.Rating, need, need.word(), need.word())}
	}
	return citeResult{Refused: true, Problem: fmt.Sprintf("%s is %s, which %s labels %s in `%s`; the chain needs its %s: cite the cell's %s, or state the value with `source:` saying why", subject, v.Raw, x, strings.Join(found, " and "), v.Rating, need, need)}
}

// holds checks the cited value against the cells of the rows that match: it
// passes when some cell has a number with the value's unit, prefix and size,
// and then returns the labels those cells give it. Otherwise it says which is
// wrong, the most telling first: no value in the unit, the same number in
// another prefix, or no such number.
func holds(x string, v *Cited, matching []Rating) (string, []label) {
	q := v.Quantity
	unit := q.Unit.symbol()
	var inUnit bool      // some cell has a value in the unit
	var written []string // the prefixes the first cell with the number writes it in
	var writtenIn string // that cell
	var labels []label   // the labels of the number, as the cited value has it
	for _, r := range matching {
		var prefixes []string
		for _, t := range cellValues(r.Value) {
			if t.Unit != q.Unit {
				continue
			}
			inUnit = true
			if math.Abs(t.Number) != math.Abs(q.Number) {
				continue
			}
			if t.Prefix == q.Prefix {
				labels = append(labels, t.label)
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
	switch {
	case labels != nil:
		return "", labels
	case !inUnit:
		return fmt.Sprintf("%s's value for `%s` is `%s`, which gives no value in %s", x, v.Rating, matching[0].Value, unit), nil
	case written != nil:
		for i, p := range written {
			written[i] = p + unit
		}
		return fmt.Sprintf("%s's value for `%s` is `%s`, in %s, not %s", x, v.Rating, writtenIn, strings.Join(written, ", "), q.Prefix+unit), nil
	}
	return fmt.Sprintf("%s's value for `%s` is `%s`, which doesn't hold %s %s", x, v.Rating, matching[0].Value, strconv.FormatFloat(q.Number, 'f', -1, 64), q.Prefix+unit), nil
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
// voltage reaching the next element.
func stepOf(c Chain, i int, in, cur *Quantity) (Step, *Quantity) {
	e := c.Elements[i]
	name := e.Name()
	cites := citations(c, e)
	s := Step{Element: e, Current: cur, Problems: notChecked(needs(e)), Rating: usable(e, e.CurrentRating, cites)}
	for _, v := range e.Given() {
		if r := cites[v]; r.Problem != "" {
			s.Problems = append(s.Problems, Problem{NotChecked, r.Problem})
		} else if r.Warning != "" {
			s.Warnings = append(s.Warnings, r.Warning)
		}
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
					out := volts(in.Value - drop.Value)
					s.Out = &out
					next = &out
				}
			}
		}
	case Load:
		s.In = in
		s.How = how(e, e.Voltage, "")
		if in == nil {
			addProblem(NotChecked, fmt.Sprintf("%s can't be checked because the voltage reaching it isn't known", name))
		} else if floor := usable(e, e.Voltage, cites); floor != nil {
			m := volts(in.Value - floor.Value)
			s.Margin = &m
			if Below(m, volts(0)) {
				addProblem(Short, fmt.Sprintf("%s reaches it, below its %s minimum, short by %s", in, floor, volts(-m.Value)))
			}
		}
	}

	if s.Rating != nil {
		switch {
		case cur == nil:
			needCurrent()
		case Below(*s.Rating, *cur):
			addProblem(Short, fmt.Sprintf("%s runs through it, above its %s rating", cur, s.Rating))
		}
	}

	s.Status = statusOf(e.Role == 0, s.Problems)
	return s, next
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
