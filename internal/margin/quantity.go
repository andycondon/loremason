package margin

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Unit is what a quantity measures.
type Unit int

const (
	Volt Unit = iota + 1
	Amp
	Ohm
)

// symbol is how a unit is written in a quantity.
func (u Unit) symbol() string {
	switch u {
	case Volt:
		return "V"
	case Amp:
		return "A"
	case Ohm:
		return "ohm"
	}
	return "?"
}

// Quantity is a value in a base unit (volts, amps or ohms), and the prefix it
// was written with.
type Quantity struct {
	Value  float64 // in the base unit
	Unit   Unit
	Prefix string  // "", "m", "u" or "k", as written (µ is read as u); a part's cell may also have "M"
	Number float64 // the number as written, before the prefix
}

// tolerance is the difference, in the base unit, that Below counts as equal.
const tolerance = 1e-9

// scale converts a number written with a chain value's prefix to the base
// unit. Division by a power of ten keeps 25 uA equal to 25e-6.
func scale(number float64, prefix string) float64 {
	switch prefix {
	case "m":
		return number / 1e3
	case "u":
		return number / 1e6
	case "k":
		return number * 1e3
	case "M":
		return number * 1e6
	}
	return number
}

// quantityPattern is a number, then an optional prefix and a unit. The micro
// sign comes in two code points (U+00B5 and U+03BC), the ohm sign in two
// (U+03A9 and U+2126).
var quantityPattern = regexp.MustCompile(`^\s*(-?\d+(?:\.\d+)?)\s*([muk\x{b5}\x{3bc}]?)(V|A|ohm|\x{03a9}|\x{2126})\s*$`)

const errExpected = "write a number and V, A or ohm, such as 4.5 V or 30 mohm"

// ParseQuantity reads a number and a unit: V, A, ohm or Ω, with an optional
// prefix m, u, µ or k, and an optional leading - (a negative is a rule of the
// check, not of the parser). It is case-sensitive: M isn't milli. Spaces are
// allowed between the parts ("30 mohm", "4.5V", "0.11 V"). Anything else is an
// error that says what was expected.
func ParseQuantity(s string) (Quantity, error) {
	m := quantityPattern.FindStringSubmatch(s)
	if m == nil {
		return Quantity{}, fmt.Errorf("can't read %q as a quantity: %s", s, errExpected)
	}
	number, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return Quantity{}, fmt.Errorf("can't read %q as a quantity: %s", s, errExpected)
	}
	prefix := m[2]
	if prefix == "\u00b5" || prefix == "\u03bc" {
		prefix = "u"
	}
	unit := Volt
	switch m[3] {
	case "A":
		unit = Amp
	case "ohm", "\u03a9", "\u2126":
		unit = Ohm
	}
	return Quantity{Value: scale(number, prefix), Unit: unit, Prefix: prefix, Number: number}, nil
}

// Below reports whether a is below b, counting a difference within 1e-9 of the
// base unit as equal, so a margin that is zero on paper passes.
func Below(a, b Quantity) bool { return b.Value-a.Value > tolerance }

// String writes the quantity with the prefix that puts its number between 1
// and 1000 where a prefix allows, to four significant figures with trailing zeros dropped: 14.8 mohm,
// 59.2 mV, 4.361 V, 4 A. Zero is "0 V", "0 A" or "0 ohm".
func (q Quantity) String() string {
	if q.Value == 0 {
		return "0 " + q.Unit.symbol()
	}
	steps := []struct {
		prefix string
		scale  float64
	}{{"u", 1e-6}, {"m", 1e-3}, {"", 1}, {"k", 1e3}}
	i := 0 // the smallest prefix, unless the number is big enough for a larger one
	for i+1 < len(steps) && math.Abs(q.Value) >= steps[i+1].scale {
		i++
	}
	round := func(i int) float64 {
		f, _ := strconv.ParseFloat(strconv.FormatFloat(q.Value/steps[i].scale, 'g', 4, 64), 64)
		return f
	}
	n := round(i)
	if math.Abs(n) >= 1000 && i+1 < len(steps) { // 999.96 mV rounds to 1000
		i++
		n = round(i)
	}
	return strconv.FormatFloat(n, 'f', -1, 64) + " " + steps[i].prefix + q.Unit.symbol()
}

// The cell tokeniser's patterns. A number may carry thousands separators or
// start at its point; a unit may follow it after spaces, with a prefix.
var (
	numberPattern = regexp.MustCompile(`\d{1,3}(?:,\d{3})+(?:\.\d+)?|\d+(?:\.\d+)?|\.\d+`)
	// After a number: a prefix (a word, or one letter where m is milli and M is
	// mega) and one unit, as a word or a symbol. V and A may carry DC or AC.
	cellUnitPattern = regexp.MustCompile(`^\s*(?:(?i:(milli|micro|kilo|kil|mega|meg))|([mMuUkK\x{b5}\x{3bc}]))?\s*(?:((?i:ohms?)|[\x{3a9}\x{2126}])|((?i:volts?)|V(?:DC|AC|dc|ac)?)|((?i:amperes?|amps?)|A(?:DC|AC|dc|ac)?))`)
	// Between two numbers of one range.
	rangePattern = regexp.MustCompile(`^\s*(?:-|\x{2013}|\x{2014}|(?i:to)|\.\.\.?)\s*$`)
)

// prefixNames maps what a cell writes before a unit to a prefix as
// ParseQuantity writes it, with M for mega.
var prefixNames = map[string]string{
	"milli": "m", "m": "m", "micro": "u", "u": "u", "\u00b5": "u", "\u03bc": "u",
	"kilo": "k", "kil": "k", "k": "k", "K": "k", "U": "u", "mega": "M", "meg": "M", "M": "M",
}

// label says which bound or kind of value a rating cell gives a number: the
// word written beside it (min, typ, nom, max), or a sign such as < or >.
// unlabelled, the zero value, is a number with none.
type label int

const (
	unlabelled label = iota
	labelMin
	labelTyp
	labelNom
	labelMax
)

// String writes the label as a message says it: "maximum".
func (l label) String() string {
	switch l {
	case labelMin:
		return "minimum"
	case labelTyp:
		return "typical"
	case labelNom:
		return "nominal"
	case labelMax:
		return "maximum"
	}
	return "no label"
}

// word is the short word a cell writes for the label: "max".
func (l label) word() string {
	switch l {
	case labelMin:
		return "min"
	case labelTyp:
		return "typ"
	case labelNom:
		return "nom"
	case labelMax:
		return "max"
	}
	return ""
}

// cellValue is a quantity a rating cell holds, with the label the cell gives it.
type cellValue struct {
	Quantity
	label label
}

// The patterns that read a label. labelWords is every word that labels a
// number, longest first so that "minimum" isn't read as "min".
const labelWords = `minimum|min|typical|typ|nominal|nom|maximum|max|unlabelled`

var (
	// A label word, with an optional . or : after it, then only spaces and a
	// sign, at the end of the text before a number.
	labelBefore = regexp.MustCompile(`(?i)\b(` + labelWords + `)\b\.?:?\s*[-+\x{2212}\x{b1}]{0,2}\s*$`)
	// A label word, with an optional ., alone in round or square brackets, then
	// only spaces and a sign, at the end of the text before a number.
	labelBracketedBefore = regexp.MustCompile(`(?i)[(\[]\s*(` + labelWords + `)\.?\s*[)\]]\s*[-+\x{2212}\x{b1}]{0,2}\s*$`)
	// A comparison sign, then only spaces and a sign, at the end of the text before a number.
	signBefore = regexp.MustCompile(`(<=|>=|<|>|\x{2264}|\x{2265})\s*[-+\x{2212}\x{b1}]{0,2}\s*$`)
	// A label word, with an optional ., alone in round or square brackets, at
	// the start of the text after a unit.
	labelBracketed = regexp.MustCompile(`(?i)^\s*[(\[]\s*(` + labelWords + `)\.?\s*[)\]]`)
	// A label word at the start of the text after a unit.
	labelAfter = regexp.MustCompile(`(?i)^\s*(` + labelWords + `)\b`)
	// What may sit between a label word and the number it labels by rule 1.
	wordThenNumber = regexp.MustCompile(`^\.?:?\s*[-+\x{2212}\x{b1}]{0,2}\s*$`)
)

// labelNames maps a label word, in lower case, to its label.
var labelNames = map[string]label{
	"min": labelMin, "minimum": labelMin, "typ": labelTyp, "typical": labelTyp, "nom": labelNom, "nominal": labelNom,
	"max": labelMax, "maximum": labelMax, "unlabelled": unlabelled,
}

// cellValues reads every number with a unit in a part's Value cell, in
// order: 30 milliohm max, +-25 mA, 4.5 to 5.5 V, 1,000 ohm, 250 VAC. A unit is
// a word (ohm, volt, amp, ampere) in any case or a symbol (V, A, Ω), with a
// prefix (milli, m, micro, u, µ, kilo, k, mega, M) that may be spaced from it;
// m and M differ, the rest don't. A number's sign is dropped: Number is as
// written without it, and a chain value is never negative. A number in a range
// ("4.5 to 5.5 V", "4.5-5.5 V") that has no unit takes its partner's. Any
// other number with no unit gives nothing, nor does a unit with a letter
// after it (25 C, 5 mAh). Value is in the base unit; Prefix may be M, which a
// chain value never has.
//
// Each number also gets a label, by the first rule that applies, reading the
// cell left to right:
//  1. a label word just before it, with only spaces, an optional . and :, and
//     a sign between, or the word alone in round or square brackets (min 4.5 V,
//     Max. 5 A, Typ.: 5 V, typ: 11.8 mΩ, (max) 5 A, max -3 V). A word that
//     rule 3 gave to the number before it isn't read again;
//  2. a comparison sign just before it: < and <= give max, > and >= give min;
//  3. a label word just after its unit, bare or alone in round or square
//     brackets, with an optional . (30 milliohm max, 11.8 mΩ (typ.), 5 mΩ [max]).
//     A bare word with only spaces between it and the unit belongs to that
//     number unless the number got a label by rule 1 or 2, or a number with a
//     unit follows the word directly (only spaces, an optional . or :, and a
//     sign between), and then it belongs to that number by rule 1, unless that
//     number has a label word of its own after its unit or starts a range, and then to the first.
//     A word counts as that number's own when no number follows it directly,
//     or the number that does has its own word in turn, so "4.5 V min 5 V typ
//     5.5 V max" is minimum, typical, maximum. A cell that writes each label after
//     its number must label the last number too: "4.5 V min 5 V typ 5.5 V" is no
//     label, minimum 5 V, typical 5.5 V. A word after a comma or
//     semicolon belongs to the number after it. A number with no unit after
//     the word doesn't change that, so "5 V typ 1 % accuracy" is 5 V typical.
//     Examples: "4.5 V max 5.5 V" is 4.5 with no label and 5.5 maximum; "4.5 V
//     min 5.5 V max" is minimum then maximum; "4.5 V max 5.5 V typ" is maximum
//     then typical; "11.8 mΩ typ 14.8 mΩ max" is typical then maximum; "at 4 A
//     typ 11.8 mΩ max 14.8 mΩ" gives 4 A none, 11.8 typical and 14.8 maximum;
//     "30 mΩ max 2 A" is 30 none and 2 maximum;
//  4. the two numbers of a range with units on both ends or one (4.5 to 5.5 V,
//     4.5 V - 5.5 V, 4.5 V...5.5 V), in the same unit and the same sign, when
//     neither has a label: min to the smaller magnitude, max to the other
//     (5.5 V - 4.5 V is 4.5 min, 5.5 max). A range whose ends have different
//     signs (-5 V to 5 V) gets no labels. A range with a label on one end only
//     gives that end its label and the other none (typ 4.5 to 5.5 V, 4.5 to
//     5.5 V max);
//  5. otherwise no label.
//
// A number that starts at its point (.5) doesn't follow a letter, a digit or a
// point, so "typ.5 V" is 5 V.
func cellValues(cell string) []cellValue {
	type token struct {
		q       Quantity
		label   label
		labeled bool
		skip    bool
		hasUnit bool
		neg     bool // written with a - or − just before it, not as a range's dash
		unitEnd int  // where the text after its unit starts in cell; -1 when it has no unit of its own
	}
	locs := numberLocations(cell)
	toks := make([]token, len(locs))
	for i, loc := range locs {
		toks[i].unitEnd = -1
		n, err := strconv.ParseFloat(strings.ReplaceAll(cell[loc[0]:loc[1]], ",", ""), 64)
		if err != nil {
			toks[i].skip = true
			continue
		}
		toks[i].q.Number = n
		toks[i].neg = negativeBefore(cell[:loc[0]])
		m := cellUnitPattern.FindStringSubmatchIndex(cell[loc[1]:])
		if m == nil {
			continue
		}
		if r, _ := utf8.DecodeRuneInString(cell[loc[1]+m[1]:]); unicode.IsLetter(r) {
			continue
		}
		group := func(g int) string {
			if m[2*g] < 0 {
				return ""
			}
			return cell[loc[1]+m[2*g] : loc[1]+m[2*g+1]]
		}
		if w := group(1); w != "" {
			toks[i].q.Prefix = prefixNames[strings.ToLower(w)]
		} else {
			toks[i].q.Prefix = prefixNames[group(2)]
		}
		switch {
		case m[2*3] >= 0:
			toks[i].q.Unit = Ohm
		case m[2*4] >= 0:
			toks[i].q.Unit = Volt
		default:
			toks[i].q.Unit = Amp
		}
		toks[i].hasUnit = true
		toks[i].unitEnd = loc[1] + m[1]
	}
	for i := len(toks) - 2; i >= 0; i-- { // a range's number with no unit takes the next one's
		if !toks[i].hasUnit && !toks[i].skip && toks[i+1].hasUnit && rangePattern.MatchString(rangeGap(cell, locs[i][1], locs[i+1][0], toks[i+1].neg)) {
			toks[i].q.Unit, toks[i].q.Prefix, toks[i].hasUnit = toks[i+1].q.Unit, toks[i+1].q.Prefix, true
		}
	}
	// wordBeforeNumber finds the number with a unit that follows directly after
	// a bare word ending at wordEnd, after token i, with only what rule 1 allows between.
	wordBeforeNumber := func(i, wordEnd int) (int, bool) {
		if i+1 < len(toks) && toks[i+1].hasUnit && wordThenNumber.MatchString(cell[wordEnd:locs[i+1][0]]) {
			return i + 1, true
		}
		return 0, false
	}
	// startsRange reports whether token i and the next are the two ends of a
	// range in one unit, as rule 4 reads it.
	startsRange := func(i int) bool {
		if i+1 >= len(toks) || !toks[i].hasUnit || !toks[i+1].hasUnit || toks[i].q.Unit != toks[i+1].q.Unit {
			return false
		}
		from := locs[i][1]
		if toks[i].unitEnd >= 0 {
			from = toks[i].unitEnd
		}
		return rangePattern.MatchString(rangeGap(cell, from, locs[i+1][0], toks[i+1].neg))
	}
	// ownsTrailing reports whether token i has a label word after its unit that
	// is its own: a bracketed word always is, and so is a range's first end; a
	// bare word is unless a number follows it directly and that number has no
	// word of its own after its unit.
	var ownsTrailing func(i int) bool
	ownsTrailing = func(i int) bool {
		if startsRange(i) {
			return true // a range labels its own ends, by rule 4
		}
		if toks[i].unitEnd < 0 {
			return false
		}
		after := cell[toks[i].unitEnd:]
		if labelBracketed.MatchString(after) {
			return true
		}
		m := labelAfter.FindStringIndex(after)
		if m == nil {
			return false
		}
		next, ok := wordBeforeNumber(i, toks[i].unitEnd+m[1])
		return !ok || ownsTrailing(next)
	}
	claimed := -1            // where in cell the label word that rule 3 gave the number before starts
	for i, t := range toks { // rules 1 to 3
		if !t.hasUnit {
			continue
		}
		set := func(l label) { toks[i].label, toks[i].labeled = l, true }
		before := cell[:locs[i][0]]
		m := labelBefore.FindStringSubmatchIndex(before)
		if m == nil {
			m = labelBracketedBefore.FindStringSubmatchIndex(before)
		}
		if m != nil && m[2] != claimed {
			set(labelNames[strings.ToLower(before[m[2]:m[3]])])
			continue
		}
		if m := signBefore.FindStringSubmatch(before); m != nil {
			switch m[1] {
			case "<", "<=", "\u2264":
				set(labelMax)
			default:
				set(labelMin)
			}
			continue
		}
		if t.unitEnd < 0 {
			continue
		}
		after := cell[t.unitEnd:]
		if m := labelBracketed.FindStringSubmatchIndex(after); m != nil {
			set(labelNames[strings.ToLower(after[m[2]:m[3]])])
			claimed = t.unitEnd + m[2]
		} else if m := labelAfter.FindStringSubmatchIndex(after); m != nil {
			if next, ok := wordBeforeNumber(i, t.unitEnd+m[1]); ok && !ownsTrailing(next) {
				continue // a word just before a number labels that number, by rule 1
			}
			set(labelNames[strings.ToLower(after[m[2]:m[3]])])
			claimed = t.unitEnd + m[2]
		}
	}
	for i := 0; i+1 < len(toks); i++ { // rule 4
		a, b := toks[i], toks[i+1]
		if a.labeled || b.labeled || a.neg != b.neg {
			continue
		}
		if startsRange(i) {
			lo, hi := i, i+1
			if scale(b.q.Number, b.q.Prefix) < scale(a.q.Number, a.q.Prefix) {
				lo, hi = hi, lo
			}
			toks[lo].label, toks[hi].label = labelMin, labelMax
		}
	}
	var out []cellValue
	for _, t := range toks {
		if t.hasUnit {
			t.q.Value = scale(t.q.Number, t.q.Prefix)
			out = append(out, cellValue{t.q, t.label})
		}
	}
	return out
}

// numberLocations finds where each number starts and ends in cell. A number
// that starts at its point (.5) doesn't follow a letter, a digit or another
// point, so 4.5 V...5.5 V has 5.5 where "typ.5 V" has 5.
func numberLocations(cell string) [][]int {
	var locs [][]int
	for pos := 0; pos < len(cell); {
		loc := numberPattern.FindStringIndex(cell[pos:])
		if loc == nil {
			break
		}
		start, end := pos+loc[0], pos+loc[1]
		if cell[start] == '.' && start > 0 {
			if r, _ := utf8.DecodeLastRuneInString(cell[:start]); r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r) {
				pos = start + 1
				continue
			}
		}
		locs = append(locs, []int{start, end})
		pos = end
	}
	return locs
}

// negativeBefore reports whether the text before a number ends in a minus
// sign that belongs to the number: next to it, and not after a digit, letter
// or point, where it would be a range's dash.
func negativeBefore(before string) bool {
	r, size := utf8.DecodeLastRuneInString(before)
	if r != '-' && r != '\u2212' {
		return false
	}
	p, _ := utf8.DecodeLastRuneInString(before[:len(before)-size])
	return !(unicode.IsLetter(p) || unicode.IsDigit(p) || p == '.')
}

// rangeGap is the text between two numbers where a range's dash or word
// would be, leaving out a minus that is the second number's sign.
func rangeGap(cell string, from, next int, nextNeg bool) string {
	between := cell[from:next]
	if nextNeg {
		_, size := utf8.DecodeLastRuneInString(between)
		between = between[:len(between)-size]
	}
	return between
}
