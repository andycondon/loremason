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

// Step is one element's result.
type Step struct {
	Element  Element
	In       *Quantity // the voltage reaching it (a supply's own voltage); nil when it isn't known
	Current  *Quantity // the chain's current, when it parses
	Rating   *Quantity // its current rating, when it has one that parses
	Drop     *Quantity // a series element's drop
	How      string    // the values as written: "30 mohm × 4 A; Contact resistance, part_x", or "stated: <source>"
	Out      *Quantity // the voltage after a series element
	Margin   *Quantity // a load's In less its lowest voltage
	Status   Status
	Problems []string // why it is short or not checked, each a sentence
}

// Report is the chain's result.
type Report struct {
	Chain    Chain
	Steps    []Step
	Problems []string // about the chain as a whole: its order, its current
	Result   Status
}

// Check computes the chain. It reads only records: the chain and the part
// records its elements link to.
func Check(c Chain) Report {
	r := Report{Chain: c}
	r.Problems = orderProblems(c)
	cur, problems := currentOf(c)
	r.Problems = append(r.Problems, problems...)
	var in *Quantity // the voltage reaching the next element
	for i := range c.Elements {
		var s Step
		s, in = stepOf(c, i, in, cur)
		r.Steps = append(r.Steps, s)
	}
	r.Result = resultOf(r)
	return r
}

// elementName is how a message names an element: its local ID and title.
func elementName(e Element) string {
	return fmt.Sprintf("%s (%s)", e.Node.Fields.Text("id"), e.Node.Fields.Text("title"))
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
		out = append(out, fmt.Sprintf("the chain must start with a supply, but %s is a %s", elementName(first), first.Role))
	}
	for i, e := range c.Elements {
		switch {
		case e.Role == 0:
			out = append(out, fmt.Sprintf("%s has no known role (supply, series or load)", elementName(e)))
		case e.Role == Supply && i > 0:
			out = append(out, fmt.Sprintf("%s is a supply, but only the first element can be", elementName(e)))
		}
	}
	if last.Role != Load && last.Role != 0 {
		out = append(out, fmt.Sprintf("the chain must end with a load, but %s is a %s", elementName(last), last.Role))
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
	name := elementName(e)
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
		if p := valueProblem(name, c); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// valueProblem says why a value can't be used: it doesn't parse, it is in the
// wrong unit, or it is below zero (or zero, where zero is refused).
func valueProblem(name string, c *Cited) string {
	switch {
	case c.Err != nil:
		return fmt.Sprintf("`%s` of %s: %v", c.Field, name, c.Err)
	case c.Quantity.Unit != fieldUnit(c.Field):
		return fmt.Sprintf("`%s` of %s is %s, not in %s", c.Field, name, c.Raw, fieldUnit(c.Field).symbol())
	case c.Quantity.Value < 0:
		return fmt.Sprintf("`%s` of %s is %s, below zero", c.Field, name, c.Raw)
	case c.Quantity.Value == 0 && (c.Field == fieldVoltage || c.Field == fieldCurrentRating):
		return fmt.Sprintf("`%s` of %s is %s; it must be above zero", c.Field, name, c.Raw)
	}
	return ""
}

// usable returns the value's quantity when the element's role takes the field
// and the value has no problem; nil otherwise.
func usable(e Element, c *Cited) *Quantity {
	if c == nil || !slices.Contains(takes[e.Role], c.Field) || valueProblem("", c) != "" {
		return nil
	}
	q := c.Quantity
	return &q
}

// ---- Citations ----

// collapse evens out a cell's or name's spaces; case is kept.
func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// conditionName writes a condition for a message: "no condition" when empty.
func conditionName(s string) string {
	if s == "" {
		return "no condition"
	}
	return s
}

// citations says what is wrong with how the element's values cite a part's
// ratings or a source: for each value, the first failure only. A value is not
// compared with a part unless it cites a rating, so a stated value never is.
// It is the one home of "exactly one of rating or source".
func citations(c Chain, e Element) []string {
	var out []string
	for _, v := range e.Given() {
		if p := citation(c, e, v); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// citation checks one value, in the order the design gives, and returns the
// first problem, or "" when the value is fine.
func citation(c Chain, e Element, v *Cited) string {
	el := elementName(e)
	subject := fmt.Sprintf("`%s` of %s", v.Field, el)
	switch {
	case (v.Rating == "") == (v.Source == ""):
		return subject + " needs exactly one of `rating` or `source`"
	case v.Condition != "" && v.Rating == "":
		return fmt.Sprintf("`%s` of %s goes with a rating, not a stated value", keyCondition, el)
	case v.Rating == "":
		return ""
	case e.Part == nil:
		return subject + " cites a rating, but has no part record"
	}
	x := e.Part.ID
	rows, ok := ratingsOf(e.Part)
	if !ok {
		return fmt.Sprintf("%s cites a rating, but links to %s, which has no Ratings table", subject, x)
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
		return fmt.Sprintf("%s states no rating `%s`", x, v.Rating)
	}
	if len(matching) == 0 {
		var conds []string
		for _, r := range named {
			conds = append(conds, conditionName(collapse(r.Condition)))
		}
		return fmt.Sprintf("%s gives `%s` only at %s, not at %s", x, v.Rating, strings.Join(conds, ", "), conditionName(condition))
	}
	if condition != "" && !slices.Contains(c.Accepts, condition) {
		accepts := "it accepts none"
		if len(c.Accepts) > 0 {
			accepts = "it accepts: " + strings.Join(c.Accepts, ", ")
		}
		return fmt.Sprintf("%s is rated at %s, which the chain doesn't accept (%s)", subject, condition, accepts)
	}
	if v.Err != nil {
		return "" // the value doesn't parse: the Needs check says so
	}
	var holding []Rating // matching rows that hold the number
	for _, r := range matching {
		for _, n := range CellNumbers(r.Value) {
			if math.Abs(n) == math.Abs(v.Quantity.Number) {
				holding = append(holding, r)
				break
			}
		}
	}
	if len(holding) == 0 {
		return fmt.Sprintf("%s's value for `%s` is `%s`, which doesn't hold %s", x, v.Rating, matching[0].Value, strconv.FormatFloat(v.Quantity.Number, 'f', -1, 64))
	}
	var written []string // the prefixes the first holding row writes
	for _, r := range holding {
		prefixes := CellPrefixes(r.Value, v.Quantity.Unit)
		if prefixes == nil || slices.Contains(prefixes, v.Quantity.Prefix) {
			return ""
		}
		if written == nil {
			written = prefixes
		}
	}
	unit := v.Quantity.Unit.symbol()
	for i, p := range written {
		written[i] = p + unit
	}
	return fmt.Sprintf("%s's value for `%s` is `%s`, in %s, not %s", x, v.Rating, holding[0].Value, strings.Join(written, ", "), v.Quantity.Prefix+unit)
}

// ---- Current ----

// currentOf reads the chain's current: nil, with what is wrong, unless it
// parses as a current above zero.
func currentOf(c Chain) (*Quantity, []string) {
	cur := c.Current
	switch {
	case strings.TrimSpace(cur.Raw) == "":
		return nil, []string{"the chain's `current` is empty: give the current at full load, such as 4 A"}
	case cur.Err != nil:
		return nil, []string{fmt.Sprintf("the chain's `current`: %v", cur.Err)}
	case cur.Quantity.Unit != Amp:
		return nil, []string{fmt.Sprintf("the chain's `current` is %s, not in A", cur.Raw)}
	case cur.Quantity.Value <= 0:
		return nil, []string{fmt.Sprintf("the chain's `current` is %s; it must be above zero", cur.Raw)}
	}
	q := cur.Quantity
	return &q, nil
}

const currentUnknown = "the chain's current isn't known"

// ---- Steps: Drop, Shortfall ----

// stepOf computes element i given the voltage reaching it (nil when unknown)
// and the chain's current (nil when unknown). It returns the step and the
// voltage reaching the next element.
func stepOf(c Chain, i int, in, cur *Quantity) (Step, *Quantity) {
	e := c.Elements[i]
	name := elementName(e)
	s := Step{Element: e, Current: cur, Problems: needs(e)}
	failed := len(s.Problems) > 0 // a Needs failure
	s.Problems = append(s.Problems, citations(c, e)...)
	notChecked := len(s.Problems) > 0 || e.Role == 0
	short := false
	next := in
	// A load changes no voltage after it, so only a supply or series Needs
	// failure leaves the later voltages unknown.
	if (failed && e.Role != Load) || e.Role == 0 {
		next = nil
	}
	if e.CurrentRating != nil && e.CurrentRating.Err == nil {
		q := e.CurrentRating.Quantity
		s.Rating = &q
	}
	needCurrent := func() { // the step needs the current and it isn't known
		if !slices.Contains(s.Problems, currentUnknown) {
			s.Problems = append(s.Problems, currentUnknown)
		}
		notChecked = true
		next = nil
	}

	switch e.Role {
	case Supply:
		s.In = usable(e, e.Voltage)
		s.How = how(e, e.Voltage, "")
		if s.In != nil && i == 0 && !failed {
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
		if !failed {
			var drop *Quantity
			switch {
			case e.Drop != nil:
				drop = usable(e, e.Drop)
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
			s.Problems = append(s.Problems, fmt.Sprintf("%s can't be checked because the voltage reaching it isn't known", name))
			notChecked = true
		} else if floor := usable(e, e.Voltage); floor != nil {
			m := volts(in.Value - floor.Value)
			s.Margin = &m
			if Below(m, volts(0)) {
				short = true
				s.Problems = append(s.Problems, fmt.Sprintf("%s reaches it, below its %s minimum, short by %s", in, floor, volts(-m.Value)))
			}
		}
	}

	if rating := usable(e, e.CurrentRating); rating != nil {
		switch {
		case cur == nil:
			needCurrent()
		case Below(*rating, *cur):
			short = true
			s.Problems = append(s.Problems, fmt.Sprintf("%s runs through it, above its %s rating", cur, rating))
		}
	}

	switch {
	case notChecked:
		s.Status = NotChecked
	case short:
		s.Status = Short
	default:
		s.Status = Pass
	}
	return s, next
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
