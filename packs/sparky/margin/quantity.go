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

// signAtStart is the spaces and signs a value may start with.
var signAtStart = regexp.MustCompile(`^(?:` + anySpace + `|[+\x{b1}\x{2213}]|` + minusChars + `)*`)

const errExpected = "write a number and V, A or ohm, such as 4.5 V or 30 mohm"

// ParseQuantity reads a number and a unit: V, A, ohm or Ω, with an optional
// prefix m, u, µ or k, and an optional leading - (a negative is a rule of the
// check, not of the parser). It is case-sensitive: M isn't milli. Spaces are
// allowed between the parts ("30 mohm", "4.5V", "0.11 V"). Anything else is an
// error: when the text starts, after spaces and a sign, with a number not in the
// one form, it says how to rewrite the number, and otherwise what was expected.
func ParseQuantity(s string) (Quantity, error) {
	m := quantityPattern.FindStringSubmatch(s)
	if m == nil {
		rest := s[len(signAtStart.FindString(s)):]
		if loc := writtenNumber(rest); loc != nil && loc[0] == 0 && !inOneForm(rest[:loc[1]]) {
			return Quantity{}, fmt.Errorf("can't read %q as a quantity: %s", s, howToRewrite(rest[:loc[1]]))
		}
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

// The cell tokeniser's patterns. A unit may follow a number after spaces, with
// a prefix.
var (
	// After a number: a prefix (a word, or one letter where m is milli and M is
	// mega) and one unit, as a word or a symbol. V and A may carry DC or AC.
	cellUnitPattern = regexp.MustCompile(`^\s*(?:(?i:(milli|micro|kilo|kil|mega|meg))|([mMuUkK\x{b5}\x{3bc}]))?\s*(?:((?i:ohms?)|[\x{3a9}\x{2126}])|((?i:volts?)|V(?:DC|AC|dc|ac)?)|((?i:amperes?|amps?)|A(?:DC|AC|dc|ac)?))`)
	// Between two numbers of one range.
	rangePattern = regexp.MustCompile(`^\s*(?:[` + hyphensAndDashes + `]|(?i:to)|\.\.\.?)\s*$`)
	// The spaces, of any kind, before the unit of a number that isn't read.
	leadingSpaces = regexp.MustCompile(`^` + anySpace + `*`)
	// A run of spaces of any kind.
	spaces = regexp.MustCompile(anySpace + `+`)
	// The word minus or to at the end of the text before a number.
	minusOrToAtEnd = regexp.MustCompile(`(?i)(?:^|[^\pL_])(?:minus|to)$`)
)

// The characters a cell writes a sign with. hyphensAndDashes may also be a
// range's dash; the minus sign U+2212, the soft hyphen U+00AD and the
// superscript minus U+207B are only ever a minus.
const (
	hyphensAndDashes = `-\x{2010}-\x{2015}\x{fe63}\x{ff0d}`
	minusChars       = `[` + hyphensAndDashes + `\x{2212}\x{ad}\x{207b}]`
)

var (
	// A plus-or-minus at the end of the text before a number.
	plusMinusAtEnd = regexp.MustCompile(`(?:\x{b1}|\x{2213}|\+/?` + minusChars + `|` + minusChars + `/\+)$`)
	// A minus at the end of the text before a number.
	minusAtEnd = regexp.MustCompile(`(?:` + minusChars + `|(?i:minus))$`)
	// A hyphen or dash alone, spaces aside.
	loneDash = regexp.MustCompile(`^[` + hyphensAndDashes + `]$`)
	// A whole label word at the end of the text before a number.
	labelWordAtEnd = regexp.MustCompile(`(?i)(?:^|[^\pL\pN_])(?:` + labelWords + `)$`)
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
// Number and Value carry the cell's sign; a plus-or-minus number is positive,
// with plusMinus set. ends says what the cell gives of the ends of the number's
// rating. cell is the cell the number is in.
type cellValue struct {
	Quantity
	label     label
	plusMinus bool
	ends      ends
	cell      string
}

// ends is what a cell says of the ends of a number's rating. The bits about two
// negative ends, a negative min, a sure first end and another negative number are
// set only for a negative number.
type ends int

const (
	atNearest       ends = 1 << iota // the cell gives both ends, and this is the one nearest zero
	atFarthest                       // the cell gives both ends, and this is the one farthest from zero
	leftOutMin                       // no two ends, though the cell has a negative number labelled min
	pastFirst                        // no two ends, but the cell surely gives an end nearer zero than this one
	shortOfFirst                     // no two ends, but the cell surely gives an end farther from zero than this one
	negativeEnd                      // the cell has an end below zero in the number's unit (see sidesOf)
	positiveEnd                      // the cell has an end at or above zero in the number's unit
	anotherNegative                  // the cell has another negative number in the number's unit, not a typ or nom
)

// cellNumber is a number with a unit in a cell, as the search for a negative
// rating's two ends reads it.
type cellNumber struct {
	start, stop int // where the number starts and its unit ends in the cell
	unit        Unit
	label       label
	value       float64 // in the base unit; zero when unread
	minus       bool    // written with a minus
	plusMinus   bool
	unread      bool
	ranged      bool // the first end of a range that the next number ends
}

// negative reports whether n is below zero, or may be: it has a minus and isn't read.
func (n cellNumber) negative() bool { return n.minus && (n.unread || n.value < 0) }

// labelBracketedAnywhere is a label word alone in round or square brackets.
var labelBracketedAnywhere = regexp.MustCompile(`(?i)[(\[]\s*(?:` + labelWords + `)\.?\s*[)\]]`)

// bracketedNote is a whole group in round or square brackets.
var bracketedNote = regexp.MustCompile(`\([^()]*\)|\[[^\[\]]*\]`)

// separatorsOnly is text that ties a number to nothing: punctuation, signs,
// label words and the words of a range or a minus.
var separatorsOnly = regexp.MustCompile(`(?i)^(?:` + anySpace + `|[,;./|:<>=+\x{b1}\x{2026}\x{2264}\x{2265}]|` + minusChars + `|(?:` + labelWords + `|to|minus)\b)*$`)

// twoEnds finds the two ends of a negative rating in unit among nums, the
// numbers of cell, and returns them in cell order with how many are surely ends.
// The candidates are one negative number labelled min and one labelled max, or
// the two negative ends of a range with such a label on only one. sure is 0 when
// there are more candidates or fewer, when either is unread, zero or in brackets,
// and, unless the two are the ends of one range, when anything but separators and
// a typ or nom number stands between them or ties the first to what is before it.
// Otherwise it is 2, save that it is 1, only a being surely an end, when the two
// are not one range and something else follows the second outside brackets before
// a ;, which may belong to the second alone.
func twoEnds(cell string, nums []cellNumber, unit Unit) (a, b cellNumber, sure int) {
	var found []int // the negative numbers labelled min or max
	for i, n := range nums {
		if n.unit == unit && n.negative() && (n.label == labelMin || n.label == labelMax) && !inBrackets(cell, n) {
			found = append(found, i)
		}
	}
	var i, j int
	switch {
	case len(found) == 2 && nums[found[0]].label != nums[found[1]].label:
		i, j = found[0], found[1]
	case len(found) == 1 && nums[found[0]].ranged && nums[found[0]+1].label == unlabelled:
		i, j = found[0], found[0]+1
	case len(found) == 1 && found[0] > 0 && nums[found[0]-1].ranged && nums[found[0]-1].label == unlabelled:
		i, j = found[0]-1, found[0]
	default:
		return a, b, 0
	}
	a, b = nums[i], nums[j]
	for _, n := range []cellNumber{a, b} {
		if n.unread || !n.negative() || inBrackets(cell, n) {
			return a, b, 0
		}
	}
	if j == i+1 && a.ranged {
		return a, b, 2
	}
	rest := []byte(cell) // cell with the typ and nom numbers blanked
	for _, n := range nums {
		if n.label == labelTyp || n.label == labelNom {
			for k := n.start; k < n.stop; k++ {
				rest[k] = ' '
			}
		}
	}
	unlabel := func(s []byte) string { return labelBracketedAnywhere.ReplaceAllString(string(s), " ") }
	before := unlabel(rest[:a.start])
	before = before[strings.LastIndexAny(before, ";:")+1:]
	for _, s := range []string{before, unlabel(rest[a.stop:b.start])} {
		if !separatorsOnly.MatchString(s) {
			return a, b, 0
		}
	}
	after, _, _ := strings.Cut(bracketedNote.ReplaceAllString(string(rest[b.stop:]), " "), ";")
	if !separatorsOnly.MatchString(after) {
		return a, b, 1
	}
	return a, b, 2
}

// inBrackets reports whether n stands inside round or square brackets in cell.
func inBrackets(cell string, n cellNumber) bool {
	before := cell[:n.start]
	return strings.Count(before, "(")+strings.Count(before, "[") > strings.Count(before, ")")+strings.Count(before, "]")
}

// conditionWord is a word, or @, that makes what follows it a test condition.
var conditionWord = regexp.MustCompile(`(?i)@|(?:^|[^\pL_])(?:at|with|when|for|if)(?:$|[^\pL_])`)

// isCondition reports whether a condition word stands before n in cell, looking
// back only as far as the number before it or the last comma, semicolon or colon.
func isCondition(cell string, n cellNumber) bool {
	from := 0
	for _, loc := range numberLocations(cell) {
		if loc[0] < n.start {
			from = loc[1]
		}
	}
	before := cell[from:n.start]
	return conditionWord.MatchString(before[strings.LastIndexAny(before, ",;:")+1:])
}

// sidesOf says on which sides of zero nums, the numbers of cell, have an end in
// unit. An end is a number labelled min or max, wherever it stands, or one with
// no label outside brackets that is in a range or isn't a test condition (see
// isCondition); a typ, nom or plus-or-minus number is none. A number that isn't
// read counts by its minus, and zero counts as positive.
func sidesOf(cell string, nums []cellNumber, unit Unit) ends {
	var out ends
	for i, n := range nums {
		inRange := n.ranged || i > 0 && nums[i-1].ranged
		switch {
		case n.unit != unit || n.plusMinus || n.label == labelTyp || n.label == labelNom:
		case n.label == unlabelled && (inBrackets(cell, n) || !inRange && isCondition(cell, n)):
		case n.negative():
			out |= negativeEnd
		default:
			out |= positiveEnd
		}
	}
	return out
}

// endsOf says what nums, the numbers of cell, give of the ends of n's rating.
func endsOf(cell string, nums []cellNumber, n cellNumber) ends {
	out := sidesOf(cell, nums, n.unit)
	if !n.negative() {
		return out
	}
	for _, m := range nums {
		if m.start != n.start && m.unit == n.unit && m.negative() && m.label != labelTyp && m.label != labelNom {
			out |= anotherNegative
		}
	}
	a, b, sure := twoEnds(cell, nums, n.unit)
	if sure == 2 {
		size := math.Abs(n.value)
		if math.Abs(size-min(math.Abs(a.value), math.Abs(b.value))) <= tolerance {
			out |= atNearest
		}
		if math.Abs(size-max(math.Abs(a.value), math.Abs(b.value))) <= tolerance {
			out |= atFarthest
		}
		return out
	}
	if sure == 1 && n.start == b.start {
		switch past := math.Abs(b.value) - math.Abs(a.value); {
		case past > tolerance:
			out |= pastFirst
		case past < -tolerance:
			out |= shortOfFirst
		}
	}
	for _, m := range nums {
		if m.unit == n.unit && m.label == labelMin && m.negative() {
			return out | leftOutMin
		}
	}
	return out
}

// cellRate is a number a rating cell gives per something, such as 13 mΩ/m. It
// is no value of the part's: nothing compares equal to it and it is no end of a
// rating. per is what the cell gives it per, as the cell writes it: m, metre,
// 1000 ft. cell is the cell the number is in.
type cellRate struct {
	Quantity
	plusMinus bool
	per       string
	cell      string
}

// The units a number may be given per, as symbols with prefixes and as words.
// Case is ignored: when in doubt, it is a unit. spanUnits are lengths, areas,
// temperatures and times, which a slash makes a rate with any amount before
// them; otherUnits only with an amount of 1 or none.
const (
	prefixWords = `(?:pico|nano|micro|milli|centi|deci|kilo|kil|mega|meg|giga)?`
	lengthUnits = `[pnu\x{b5}\x{3bc}mcdk]?m|` + prefixWords + `(?:metres?|meters?)|[km]ft|ft|feet|foot|in|inch|inches|mils?|yds?|yards?|mi|miles?`
	spanUnits   = lengthUnits + `|sq|square|sq(?:mm|cm|m|in|ft)` +
		`|[\x{b0}\x{ba}\x{2da}]` + anySpace + `*[cfk]?|\x{2103}|\x{2109}|m?k|c|deg[cfk]?|degs|degrees?|celsius|centigrade|fahrenheit|kelvins?` +
		`|[pnu\x{b5}\x{3bc}m]?(?:s|secs?)|` + prefixWords + `seconds?|min|mins|minutes?|h|hrs?|hours?|d|days?|wks?|weeks?|mo|months?|y|yrs?|years?`
	otherUnits = `[mkg]?hz|` + prefixWords + `hertz|rpm` +
		`|[pnu\x{b5}\x{3bc}mk]?(?:a(?:dc|ac|rms)?|v(?:dc|ac|rms)?|w)|` + prefixWords + `(?:amps?|amperes?|volts?|watts?)` +
		`|[pnu\x{b5}\x{3bc}mkg]?(?:\x{3a9}|\x{2126})|` + prefixWords + `ohms?|[mg]?ohms?`
)

var (
	// What may stand between a number's unit and the slash or per of a rate.
	rateLead = regexp.MustCompile(`(?i)^(?:` + anySpace + `|,|[(\[]|(?:` + labelWords + `)\b\.?[)\]]?)*`)
	// A slash, or the word per, with what may follow it before an amount or unit.
	rateSlash = regexp.MustCompile(`^[/\x{2044}\x{2215}\x{29f8}\x{ff0f}]` + anySpace + `*[(\[]?` + anySpace + `*`)
	ratePer   = regexp.MustCompile(`(?i)^per(?:` + anySpace + `|[-.(\[])+`)
	// The amount of a unit: 10, 1000, 1,000.
	rateAmount = regexp.MustCompile(`^(\d+(?:(?:[.,']|` + anySpace + `)\d+)*)` + anySpace + `*`)
	// A whole word or sign that may be a unit.
	unitToken   = regexp.MustCompile(`^(?:[\x{b0}\x{ba}\x{2da}]` + anySpace + `*)?[\pL\x{2103}\x{2109}]*`)
	spanUnit    = regexp.MustCompile(`(?i)^(?:` + spanUnits + `)$`)
	otherUnit   = regexp.MustCompile(`(?i)^(?:` + otherUnits + `)$`)
	lengthAlone = regexp.MustCompile(`(?i)^(?:` + lengthUnits + `)$`)
	// A word that may stand before a length, as part of the same unit.
	lengthQualifier = regexp.MustCompile(`(?i)^(linear|lin|running|unit)(?:[-.]|` + anySpace + `)+`)
	// A volt or amp said to be DC or AC, with no prefix.
	currentKind = regexp.MustCompile(`(?i)^(?:(v|volts?)|a|amps?|amperes?)` + anySpace + `*(?:dc|ac)(?:$|[^\pL\d])`)
	// The square or cube of a length, after it.
	areaPower = regexp.MustCompile(`^(?:\x{b2}|\x{b3}|\^` + anySpace + `*[23]|[23])`)
	// What may follow degree or sq as part of the same unit.
	degreeScale = regexp.MustCompile(`(?i)^\.?` + anySpace + `*(?:celsius|centigrade|fahrenheit|kelvin|[cfk])\b`)
	squaredUnit = regexp.MustCompile(`^\.?` + anySpace + `*`)
	// What may stand between a number's unit and a unit to a negative power.
	timesBefore = regexp.MustCompile(`^(?:[-.*\x{b7}\x{d7}\x{22c5}\x{2219}\x{2022}]|` + anySpace + `)*`)
	// A power of -1, -2 or -3.
	inversePower = regexp.MustCompile(`^` + anySpace + `*(?:\x{207b}[\x{b9}\x{b2}\x{b3}]|` + powerSign + anySpace + `*[{(]?` + anySpace + `*` + minusChars + anySpace + `*[123]` + anySpace + `*[})]?)`)
	// What may stand between a number's unit and a unit to a power that lost its
	// superscript: no hyphen, comma or bracket.
	lostTimesBefore = regexp.MustCompile(`(?i)^(?:[.*\x{b7}\x{d7}\x{22c5}\x{2219}\x{2022}]|` + anySpace + `|(?:` + labelWords + `)\b\.?)*`)
	// A power of -1, -2 or -3 that lost its superscript, straight after its
	// unit, and what shows that it is none.
	lostInversePower = regexp.MustCompile(`^` + minusChars + `[123]`)
	moreOfAPower     = regexp.MustCompile(`^(?:[.,]?\d|\pL)`)
	// A number after min, which makes it a label and not minutes.
	numberAfterMin = regexp.MustCompile(`^\.?` + anySpace + `*[:=]?(?:` + anySpace + `|[+<>\x{b1}\x{2264}\x{2265}]|` + minusChars + `)*\.?\d`)
	// A whole word.
	wholeWord = regexp.MustCompile(`^[\pL_]+`)
	// What may stand between a slash or per and its amount or word, and between
	// those two.
	wordGap = regexp.MustCompile(`^(?:[-.]|` + anySpace + `)*`)
)

// unitAt reads a unit a number may be given per at the start of s: where it
// ends, the word or sign it starts with, and whether any amount of it after a
// slash makes a rate. A length may have a word such as linear before it, which
// is part of the unit; token is then the length's own word. end is 0 when s
// starts with no such unit.
func unitAt(s string) (end int, token string, span bool) {
	token = unitToken.FindString(s)
	start, unitLength := 0, false
	if q := lengthQualifier.FindStringSubmatch(s); q != nil {
		word := unitToken.FindString(s[len(q[0]):])
		unitLength = strings.EqualFold(q[1], "unit") && strings.EqualFold(word, "length")
		if unitLength || lengthAlone.MatchString(word) {
			start, token = len(q[0]), word
		}
	}
	switch {
	case unitLength || spanUnit.MatchString(token):
		span = true
	case !otherUnit.MatchString(token):
		return 0, "", false
	}
	end = start + len(token)
	switch word := strings.ToLower(token); {
	case word == "deg" || word == "degs" || word == "degree" || word == "degrees":
		end += len(degreeScale.FindString(s[end:]))
	case word == "sq" || word == "square":
		at := end + len(squaredUnit.FindString(s[end:]))
		if next := unitToken.FindString(s[at:]); lengthAlone.MatchString(next) {
			end = at + len(next)
		}
	case lengthAlone.MatchString(token):
		end += len(areaPower.FindString(s[end:]))
	}
	if r, _ := utf8.DecodeRuneInString(s[end:]); unicode.IsLetter(r) || r >= '0' && r <= '9' {
		return 0, "", false
	}
	return end, token, span
}

// rateAt reads what makes a number in unit a rate in s, the text straight after
// its unit. It looks first straight after the unit: a slash or per and a unit,
// with an amount or none, or a unit to a negative power, which may have lost its
// superscript. When there is no rate there, it looks further along s for a slash
// or per and a unit (see laterRate). A slash before the number's own quantity
// said to be DC or AC, as in VAC/VDC, makes none. It returns where the rate ends,
// the closing bracket of one it opened or stands in included when that comes
// straight after the unit, and what the number is per, the last unit alone, as s
// writes it; end is 0 when the number is no rate.
func rateAt(s string, unit Unit) (end int, per string) {
	lead := len(rateLead.FindString(s))
	for _, at := range []int{len(timesBefore.FindString(s)), lead} {
		if n, _, _ := unitAt(s[at:]); n > 0 {
			if p := inversePower.FindString(s[at+n:]); p != "" {
				return closeBrackets(s, s[:at], at+n+len(p)), powerOf(s[at:at+n], p)
			}
		}
	}
	lost := len(lostTimesBefore.FindString(s))
	if n, token, _ := unitAt(s[lost:]); n > 0 && !strings.EqualFold(token, "min") {
		end = lost + n
		if p := lostInversePower.FindString(s[end:]); p != "" && !moreOfAPower.MatchString(s[end+len(p):]) {
			return end + len(p), powerOf(s[lost:end], p)
		}
	}
	if end, per = slashRateAt(s, lead, unit); end > 0 {
		return end, per
	}
	return laterRate(s, 0, len(s), unit, false)
}

// slashRateAt reads a rate of a number in unit at the byte at of s, where its
// slash or per stands. end and per are as rateAt returns them.
func slashRateAt(s string, at int, unit Unit) (end int, per string) {
	slash := true
	mark := rateSlash.FindString(s[at:])
	if mark == "" {
		mark, slash = ratePer.FindString(s[at:]), false
	}
	if mark == "" {
		return 0, ""
	}
	at += len(mark)
	from := at
	amount := ""
	if m := rateAmount.FindStringSubmatch(s[at:]); m != nil {
		amount = m[1]
		at += len(m[0])
	}
	n, token, span := unitAt(s[at:])
	if n == 0 {
		return 0, ""
	}
	if slash && amount != "" && !span {
		if f, err := strconv.ParseFloat(amount, 64); err != nil || f != 1 {
			return 0, ""
		}
	}
	if m := currentKind.FindStringSubmatch(s[at:]); m != nil && slash && amount == "" {
		if m[1] != "" && unit == Volt || m[1] == "" && unit == Amp {
			return 0, ""
		}
	}
	end = at + n
	if slash && amount == "" && strings.EqualFold(token, "min") && numberAfterMin.MatchString(s[end:]) {
		return 0, ""
	}
	per = s[from:end]
	if strings.HasPrefix(s[end:], ".") {
		end++ // the point of an abbreviation: sec.
	}
	return closeBrackets(s, s[:at], end), per
}

// laterRate looks for a rate of a number in unit in s[from:to], past what may
// stand between a number and its slash or per: words and commas; a slash or per
// with no unit to be given per, with its amount and word; a test condition, from
// its condition word to the next comma, bracket, slash or per, with its numbers;
// and a bracketed note, whole, after a look inside it by these same rules. It
// stops at a ; and at any other number, whose own the later slash or per is, and
// outside a note at a number in V, A or ohm in a test condition too. inNote says
// that s[from:to] is the inside of a bracketed note.
func laterRate(s string, from, to int, unit Unit, inNote bool) (end int, per string) {
	condition := false
	number := numberLocationFrom(s, from)
	for at := from; at < to; {
		if number != nil && number[0] < at {
			number = numberLocationFrom(s, at)
		}
		if number != nil && number[0] == at {
			if !condition || !inNote && hasCellUnit(s[number[1]:]) {
				return 0, ""
			}
			at = number[1]
			continue
		}
		r, size := utf8.DecodeRuneInString(s[at:])
		word := wholeWord.FindString(s[at:])
		isSlash := rateSlash.MatchString(s[at:])
		switch {
		case r == ';':
			return 0, ""
		case isSlash || strings.EqualFold(word, "per"):
			condition = false
			if isSlash && afterLoneLetter(s[:at]) {
				break
			}
			if end, per = slashRateAt(s, at, unit); end > 0 {
				return end, per
			}
			at = passOver(s, at+max(size, len(word)))
			continue
		case r == '(' || r == '[':
			condition = false
			if closing := closingBracket(s[:to], at); closing > 0 {
				if end, per = laterRate(s, at+1, closing, unit, true); end > 0 {
					return end, per
				}
				at = closing + 1
				continue
			}
		case r == ')' || r == ']' || r == ',':
			condition = false
		case word != "":
			condition = condition || conditionWord.MatchString(word)
			at += len(word)
			continue
		case r == '@':
			condition = true
		}
		at += size
	}
	return 0, ""
}

// hasCellUnit reports whether s, the text straight after a number, starts with
// V, A or ohm.
func hasCellUnit(s string) bool {
	s = strings.TrimPrefix(s, "?")
	s = s[len(leadingSpaces.FindString(s)):]
	unit := cellUnitPattern.FindString(s)
	r, _ := utf8.DecodeRuneInString(s[len(unit):])
	return unit != "" && !unicode.IsLetter(r)
}

// afterLoneLetter reports whether before, the text ahead of a slash, ends in a
// letter alone that is no number's unit, as in N/A, so that the slash is no
// rate's. The C of 20 °C is a number's unit.
func afterLoneLetter(before string) bool {
	r, size := utf8.DecodeLastRuneInString(before)
	if !unicode.IsLetter(r) {
		return false
	}
	before = before[:len(before)-size]
	if r, _ := utf8.DecodeLastRuneInString(before); unicode.IsLetter(r) {
		return false
	}
	before = strings.TrimRightFunc(before, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("\u00b0\u00ba\u02da", r)
	})
	r, _ = utf8.DecodeLastRuneInString(before)
	return !unicode.IsDigit(r)
}

// passOver returns where to go on from at, straight after a slash or per that
// makes no rate: past its word, and its amount before it, when that word is no
// unit a number may be given per.
func passOver(s string, at int) int {
	at += len(wordGap.FindString(s[at:]))
	start := at
	if amount := rateAmount.FindString(s[start:]); amount != "" {
		start += len(amount)
		start += len(wordGap.FindString(s[start:]))
	}
	word := wholeWord.FindString(s[start:])
	if n, _, _ := unitAt(s[start:]); n > 0 || word == "" || strings.EqualFold(word, "per") {
		return at
	}
	return start + len(word)
}

// closingBracket finds the bracket in s that closes the one at the byte at; 0
// when none does.
func closingBracket(s string, at int) int {
	opener, closer := s[at], byte(')')
	if opener == '[' {
		closer = ']'
	}
	depth := 0
	for i := at; i < len(s); i++ {
		switch s[i] {
		case opener:
			depth++
		case closer:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return 0
}

// powerOf writes what a number is per when its unit has the negative power
// power: an area or volume keeps its square or cube.
func powerOf(unit, power string) string {
	switch {
	case strings.ContainsAny(power, "²2"):
		return unit + "²"
	case strings.ContainsAny(power, "³3"):
		return unit + "³"
	}
	return unit
}

// closeBrackets moves end, where a rate's unit ends in s, past the closing
// brackets straight after it that match ones opened and left open in taken, the
// part of the rate before the unit.
func closeBrackets(s, taken string, end int) int {
	var closers []byte
	for _, r := range taken {
		switch r {
		case '(':
			closers = append(closers, ')')
		case '[':
			closers = append(closers, ']')
		case ')', ']':
			if len(closers) > 0 {
				closers = closers[:len(closers)-1]
			}
		}
	}
	for i := len(closers) - 1; i >= 0 && end < len(s) && s[end] == closers[i]; i-- {
		end++
	}
	return end
}

// negativeRewrites says how to rewrite each negative number in unit that cell
// has and isn't read, a typ or nom one aside.
func negativeRewrites(cell string, unit Unit) []string {
	_, unread, _ := cellValues(cell)
	var out []string
	for _, n := range unread {
		if n.unit == unit && n.minus && n.label != labelTyp && n.label != labelNom {
			out = append(out, n.rewrite())
		}
	}
	return out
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

// unreadNumber is a number with a unit that a rating cell writes in a form
// sparky doesn't read, such as 1,5 V, or marks as unsettled, such as 1.250? V.
// It has no value, so nothing can compare it.
type unreadNumber struct {
	number    string // as the cell writes it, without sign or unit
	unit      Unit
	label     label
	minus     bool // written with a minus
	ambiguous bool // one number, or a name's last digits and a number: VDD1 250
	marked    bool // unsettled: the cell writes a ? straight after its digits
}

// rewrite says how to rewrite the number. An unsettled one is said to be so,
// with no reading of it. An ambiguous one gets both readings, each with what to
// write for it, and neither is picked.
func (n unreadNumber) rewrite() string {
	if n.marked {
		return fmt.Sprintf("\"%s?\" is unsettled, since the datasheet can be read two ways: find out which it means, and write it in the one form, without the \"?\"", n.number)
	}
	if !n.ambiguous {
		return howToRewrite(n.number)
	}
	space := spaces.FindStringIndex(n.number)
	name, rest := n.number[:space[0]], n.number[space[1]:]
	whole, ok := rewritten(n.number)
	if !ok {
		whole = "written in digits, with a point for decimals, nothing between groups of digits and no exponent,"
	} else {
		whole = "written as " + whole
	}
	s := fmt.Sprintf("\"%s\" is either one number, to be %s with a space between it and the name, or a name ending in %s followed by %s, to be parted with a colon, as in \"%s: %s\"",
		n.number, whole, name, rest, name, rest)
	if !inOneForm(rest) {
		s += ", and then " + howToRewrite(rest)
	}
	return s
}

// cellValues reads every number with a unit in a part's Value cell, in
// order: 30 milliohm max, +-25 mA, 4.5 to 5.5 V, 250 VAC. A number given per
// something, such as 13 mΩ/m (see rateAt), is returned in rates and never in
// read. It reads a number only in the one form: digits, or digits, a point and
// digits. A number written in any other way (1,5 V, 1 000 ohm, 1e3 ohm, .5 V)
// is returned in unread, whole, and keeps its place in the cell: what is said below of a number's unit, sign
// and label holds for it too, except rule 4. A ? straight after a number's
// digits marks it as unsettled, one the datasheet can be read two ways: it is
// returned in unread, even in the one form, and its unit, its label and what
// stands between it and the next number are read from after the ?. A ? anywhere
// else changes nothing. A unit is
// a word (ohm, volt, amp, ampere) in any case or a symbol (V, A, Ω), with a
// prefix (milli, m, micro, u, µ, kilo, k, mega, M) that may be spaced from it;
// m and M differ, the rest don't. A number's sign stands just before it, with
// or without spaces between: a plus-or-minus (±, ∓, +-, +/- or -/+), or a minus
// (a hyphen, a dash, a soft hyphen, the minus sign, the superscript minus or the
// word minus), also after a letter or a point. A hyphen or dash that is all
// there is between a number and one before it in the same unit or with none is a
// range's dash, not a sign, unless it has a space before it and none after. A
// number in a range ("4.5 to 5.5 V", "4.5-5.5 V") that has no unit takes its
// partner's. A digit in a name such as VDD1 doesn't start a range: a number
// with no unit of its own directly after a letter or an underscore is no
// range's first end, unless the letter ends a label word ("max4.5-5.5 V"). Any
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
//  2. a comparison sign just before it, with only spaces and a sign between: <
//     and <= give max, > and >= give min;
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
//     4.5 V - 5.5 V, 4.5 V...5.5 V), in the same unit and the same sign
//     (plus-or-minus being a third), when neither has a label: min to the
//     smaller magnitude, max to the other
//     (5.5 V - 4.5 V is 4.5 min, 5.5 max). A range whose ends have different
//     signs (-5 V to 5 V) gets no labels. A range with a label on one end only
//     gives that end its label and the other none (typ 4.5 to 5.5 V, 4.5 to
//     5.5 V max);
//  5. otherwise no label.
//
// The sign that may stand between a word or comparison sign and its number, in
// rules 1 to 3, is only -, +, − or ±. A number with any other sign (max –13 A,
// max minus 13 A, max +/-25 mA) gets no label from what stands before it.
//
// A number that starts at its point (.5) doesn't follow a letter, a digit or a
// point, so "typ.5 V" is 5 V. The unit of a number that isn't read may also
// follow a no-break or thin space.
//
// A rate is part of its number's unit: what is said here of the text after a
// unit is said of the text after the rate. All that stands between the unit and
// the rate's own unit belongs to the rate, so an amount in it, and a number it
// reaches past, such as that of a test condition, is no value, rate or end of
// its own. Both ends of a range are rates when one is. A rate is no end of a
// rating. A number that isn't read is returned in unread, rate or not.
//
// Each number read also holds the cell, and says on which sides of zero the cell
// has an end in its unit (see sidesOf), and one with a minus what the cell gives
// of the other end of its negative rating, as twoEnds finds it, and whether the
// cell has another negative number. Its label stays as the cell prints it.
func cellValues(cell string) (read []cellValue, unread []unreadNumber, rates []cellRate) {
	type token struct {
		q         Quantity
		label     label
		labeled   bool
		unread    bool // not in the one form, or unsettled: q has no value to compare
		marked    bool // a ? stands straight after its digits
		end       int  // where the number ends in cell, its ? included
		hasUnit   bool
		inName    bool // no unit of its own, and part of a name: no range's first end
		neg       bool // written with a minus
		plusMinus bool
		signAt    int    // where the minus starts in cell
		unitEnd   int    // where the text after its unit and rate starts in cell; -1 when it has no unit of its own
		per       string // what a rate is per; "" for a number that is no rate
	}
	var locs [][]int
	var toks []token
	for pos := 0; pos < len(cell); {
		loc := numberLocationFrom(cell, pos)
		if loc == nil {
			break
		}
		pos = loc[1]
		i := len(toks)
		locs, toks = append(locs, loc), append(toks, token{unitEnd: -1})
		number := cell[loc[0]:loc[1]]
		toks[i].end = loc[1]
		if strings.HasPrefix(cell[loc[1]:], "?") {
			toks[i].marked = true
			toks[i].end++
		}
		at := toks[i].end // where the unit is looked for
		n, err := strconv.ParseFloat(number, 64)
		if !toks[i].marked && inOneForm(number) && err == nil {
			toks[i].q.Number = n
		} else {
			toks[i].unread = true
			at += len(leadingSpaces.FindString(cell[at:]))
		}
		m := cellUnitPattern.FindStringSubmatchIndex(cell[at:])
		if m == nil {
			continue
		}
		if r, _ := utf8.DecodeRuneInString(cell[at+m[1]:]); unicode.IsLetter(r) {
			continue
		}
		group := func(g int) string {
			if m[2*g] < 0 {
				return ""
			}
			return cell[at+m[2*g] : at+m[2*g+1]]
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
		toks[i].unitEnd = at + m[1]
		if end, per := rateAt(cell[toks[i].unitEnd:], toks[i].q.Unit); end > 0 {
			toks[i].unitEnd, toks[i].per = toks[i].unitEnd+end, per
			pos = max(pos, toks[i].unitEnd) // the rate's amount and power are no numbers
		}
	}
	for i, loc := range locs {
		before := cell[:loc[0]]
		r, _ := utf8.DecodeLastRuneInString(before)
		toks[i].inName = !toks[i].hasUnit && (unicode.IsLetter(r) || r == '_') && !labelWordAtEnd.MatchString(before)
	}
	// textAfter is where the text after token i starts: after its unit, if any.
	textAfter := func(i int) int {
		if toks[i].unitEnd >= 0 {
			return toks[i].unitEnd
		}
		return toks[i].end
	}
	// gap is what rangePattern reads between where token i ends and the next
	// number, leaving out a minus that is that number's sign.
	gap := func(i, from int) string {
		if toks[i+1].neg {
			return cell[from:toks[i+1].signAt]
		}
		return cell[from:locs[i+1][0]]
	}
	// Signs need every number's unit, to tell a range's dash from a minus.
	for i := range toks {
		before := cell[:locs[i][0]]
		if plusMinusAtEnd.MatchString(strings.TrimRightFunc(before, unicode.IsSpace)) {
			toks[i].plusMinus = true
			continue
		}
		at, ok := negativeBefore(before)
		if !ok {
			continue
		}
		if i > 0 && !toks[i-1].inName && (!toks[i-1].hasUnit || toks[i].hasUnit && toks[i-1].q.Unit == toks[i].q.Unit) &&
			isRangeDash(cell[textAfter(i-1):locs[i][0]]) {
			continue
		}
		toks[i].neg, toks[i].signAt = true, at
		if toks[i].q.Number != 0 {
			toks[i].q.Number = -toks[i].q.Number
		}
	}
	for i := len(toks) - 2; i >= 0; i-- { // a range's number with no unit takes the next one's
		if !toks[i].hasUnit && !toks[i].inName && toks[i+1].hasUnit && rangePattern.MatchString(gap(i, toks[i].end)) {
			toks[i].q.Unit, toks[i].q.Prefix, toks[i].hasUnit = toks[i+1].q.Unit, toks[i+1].q.Prefix, true
		}
	}
	// startsRange reports whether token i and the next are the two ends of a
	// range in one unit, as rule 4 reads it.
	startsRange := func(i int) bool {
		if i+1 >= len(toks) || !toks[i].hasUnit || !toks[i+1].hasUnit || toks[i].q.Unit != toks[i+1].q.Unit {
			return false
		}
		return rangePattern.MatchString(gap(i, textAfter(i)))
	}
	for i := len(toks) - 2; i >= 0; i-- { // a range's two ends are rates alike
		if toks[i].per == "" && startsRange(i) {
			toks[i].per = toks[i+1].per
		}
	}
	for i := 1; i < len(toks); i++ {
		if toks[i].per == "" && startsRange(i-1) {
			toks[i].per = toks[i-1].per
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
		if a.unread || b.unread || a.labeled || b.labeled || a.neg != b.neg || a.plusMinus != b.plusMinus {
			continue
		}
		if startsRange(i) {
			lo, hi := i, i+1
			if math.Abs(scale(b.q.Number, b.q.Prefix)) < math.Abs(scale(a.q.Number, a.q.Prefix)) {
				lo, hi = hi, lo
			}
			toks[lo].label, toks[hi].label = labelMin, labelMax
		}
	}
	var nums []cellNumber
	var at []int          // the token each of nums comes from
	plain := []byte(cell) // cell with the rates blanked, brackets aside, for the ends of ratings
	for i, t := range toks {
		if !t.hasUnit {
			continue
		}
		if t.per != "" && !t.unread {
			for k := locs[i][0]; k < textAfter(i); k++ {
				if !strings.ContainsRune("()[]", rune(plain[k])) {
					plain[k] = ' '
				}
			}
			t.q.Value = scale(t.q.Number, t.q.Prefix)
			rates = append(rates, cellRate{Quantity: t.q, plusMinus: t.plusMinus, per: t.per, cell: cell})
			continue
		}
		n := cellNumber{start: locs[i][0], stop: textAfter(i), unit: t.q.Unit, label: t.label, minus: t.neg, plusMinus: t.plusMinus, unread: t.unread, ranged: startsRange(i)}
		if !t.unread {
			n.value = scale(t.q.Number, t.q.Prefix)
		}
		nums, at = append(nums, n), append(at, i)
	}
	for k, n := range nums {
		t := toks[at[k]]
		if t.unread {
			number := cell[locs[at[k]][0]:locs[at[k]][1]]
			_, ambiguous := withoutName(cell[:n.start], number)
			unread = append(unread, unreadNumber{number, t.q.Unit, t.label, t.neg, ambiguous, t.marked})
			continue
		}
		t.q.Value = n.value
		read = append(read, cellValue{Quantity: t.q, label: t.label, plusMinus: t.plusMinus, ends: endsOf(string(plain), nums, n), cell: cell})
	}
	return read, unread, rates
}

// numberLocations finds where each number starts and ends in cell, whole, in
// whatever form it is written.
func numberLocations(cell string) [][]int {
	var locs [][]int
	for loc := numberLocationFrom(cell, 0); loc != nil; loc = numberLocationFrom(cell, loc[1]) {
		locs = append(locs, loc)
	}
	return locs
}

// numberLocationFrom is numberLocations' first number at or after the byte at;
// nil when there is none.
func numberLocationFrom(cell string, at int) []int {
	loc := writtenNumberFrom(cell, at)
	if loc == nil {
		return nil
	}
	number, _ := withoutName(cell[:loc[0]], cell[loc[0]:loc[1]])
	return []int{loc[0], loc[0] + len(number)}
}

// withoutName cuts number, as writtenNumber finds it after before, at its first
// space when the digits ahead of that space end a name and digits follow it:
// VDD1 3.3 V is 1 and 3.3, while the space of VDD1.5 e3 V is inside one number.
// With exactly three digits after the space (VDD1 250 V) a name's digit can't be
// told from a grouped number, so number stays whole and is reported ambiguous.
// A label word, minus or to is no name.
func withoutName(before, number string) (kept string, ambiguous bool) {
	r, _ := utf8.DecodeLastRuneInString(before)
	if !unicode.IsLetter(r) && r != '_' || labelWordAtEnd.MatchString(before) || minusOrToAtEnd.MatchString(before) {
		return number, false
	}
	space := spaces.FindStringIndex(number)
	if space == nil {
		return number, false
	}
	rest := number[space[1]:]
	next := digitRuns.FindString(rest)
	if next == "" || !strings.HasPrefix(rest, next) {
		return number, false
	}
	if len(next) == 3 {
		return number, true
	}
	return number[:space[0]], false
}

// negativeBefore reports whether the text before a number ends in a minus,
// spaces aside, and where that minus starts.
func negativeBefore(before string) (int, bool) {
	loc := minusAtEnd.FindStringIndex(strings.TrimRightFunc(before, unicode.IsSpace))
	if loc == nil {
		return 0, false
	}
	return loc[0], true
}

// isRangeDash reports whether the text between two numbers is a range's dash: a
// hyphen or dash alone, without a space before it and none after, which is a
// minus.
func isRangeDash(between string) bool {
	if !loneDash.MatchString(strings.TrimFunc(between, unicode.IsSpace)) {
		return false
	}
	spaceBefore := strings.TrimLeftFunc(between, unicode.IsSpace) != between
	spaceAfter := strings.TrimRightFunc(between, unicode.IsSpace) != between
	return spaceAfter || !spaceBefore
}
