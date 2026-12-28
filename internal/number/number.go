// Package number finds a number in text, in whatever form it is written, and
// reads it. A number is in the one form when it is digits, or digits, a point
// and digits, with no sign, unit, grouping or exponent. This is the home of
// that rule: other code asks here rather than match numbers itself.
package number

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The parts of the patterns that a caller's own patterns build on.
const (
	// AnySpace is any space: plain, no-break, thin, narrow no-break,
	// zero-width.
	AnySpace = `[\s\x{0b}\x{85}\p{Z}\x{200b}-\x{200d}\x{2060}\x{feff}]`
	// HyphensAndDashes is what a character class holds to match a hyphen or a
	// dash, each of which may be a minus or join the ends of a range.
	HyphensAndDashes = `-\x{2010}-\x{2015}\x{fe63}\x{ff0d}`
	// MinusChars is a minus: a hyphen or dash, or the minus sign U+2212, the
	// soft hyphen U+00AD and the superscript minus U+207B, which are only ever
	// a minus.
	MinusChars = `[` + HyphensAndDashes + `\x{2212}\x{ad}\x{207b}]`
	// PowerSign is the sign of a power: ^ or **.
	PowerSign = `(?:\^|\*\*)`
)

// The patterns below find a number in whatever form it is written, so that no
// part of a longer one is taken for a number.
const (
	// What joins digits to digits: a comma, point, middle dot, apostrophe or
	// underscore, one of their look-alikes, or space alone.
	joinMarks = `,.\x{b7}\x{22c5}'\x{2018}\x{2019}_` + lookAlikes
	joiners   = `(?:[` + joinMarks + `]|` + AnySpace + `+)`
	// An acute accent, grave accent, prime, full-width comma, low quote, bullet
	// operator, bullet, full-width apostrophe, modifier apostrophe, reversed
	// quote and full-width point.
	lookAlikes = `\x{b4}\x{60}\x{2032}\x{ff0c}\x{201a}\x{2219}\x{2022}\x{ff07}\x{2bc}\x{201b}\x{ff0e}`
	// The exponent of a power of ten: ^-3, **3, ^{-3} or superscripts.
	caretPower = PowerSign + AnySpace + `*[{(]?` + AnySpace + `*(?:\+|` + MinusChars + `)?` + AnySpace + `*\d+[})]?`
	superPower = `[\x{207a}\x{207b}]?[\x{b2}\x{b3}\x{b9}\x{2070}\x{2074}-\x{2079}]+`
	power      = AnySpace + `*(?:` + caretPower + `|` + superPower + `)`
	times      = AnySpace + `*[\x{d7}xX*\x{b7}\x{22c5}\x{2219}\x{2022}]` + AnySpace + `*`
	// An e exponent: e3, E-3.
	ePower = AnySpace + `*[eE]` + AnySpace + `*(?:(?:\+|` + MinusChars + `)` + AnySpace + `*)?\d+`
	// A power of ten that lost its superscript (10-3, 103). Space may stand
	// before the minus only when none follows it.
	lostPower = AnySpace + `*` + MinusChars + `\d+|[1-9]`
	// An exponent after digits: e3, ^3, a superscript, or a times power of ten.
	exponent = `(?:` + ePower + `|` + power + `|` + times + `10(?:` + power + `|` + ePower + `|` + lostPower + `))`
)

var (
	// A number in any form. An exponent comes before a joiner, so that the
	// middle dot of 1.5·10^-3 multiplies.
	anyNumber = regexp.MustCompile(`\.?\d+(?:` + exponent + `|` + joiners + `\d+)*`)
	oneForm   = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	// A number with an e exponent: the mantissa, the sign and the digits.
	eForm = regexp.MustCompile(`^(.+?)` + AnySpace + `*[eE]` + AnySpace + `*(\+|` + MinusChars + `)?` + AnySpace + `*(\d+)$`)
	// A power of ten, alone or after a mantissa and a times sign.
	tenForm = regexp.MustCompile(`^(?:(.+?)` + times + `)?10(` + power + `)$`)
	// The sign and digits of a power.
	powerParts = regexp.MustCompile(`^` + AnySpace + `*(?:` + PowerSign + AnySpace + `*[{(]?)?` + AnySpace + `*(\+|\x{207a}|` + MinusChars + `)?` + AnySpace + `*([^})]+)[})]?$`)
	spaceRun   = regexp.MustCompile(`^` + AnySpace + `+$`)
)

// DigitRuns matches each run of digits.
var DigitRuns = regexp.MustCompile(`\d+`)

// Find gives the start and end of the first number in s from the byte from,
// whole, in whatever form it is written, without a sign before it or a unit
// after it; nil when there is none. What stands before from still counts: a
// point starts a number (.5) unless it follows a letter, a digit or another
// point, so 4.5 V...5.5 V has 5.5 where "typ.5 V" has 5.
func Find(s string, from int) []int {
	loc := anyNumber.FindStringIndex(s[from:])
	if loc == nil {
		return nil
	}
	start, end := from+loc[0], from+loc[1]
	if s[start] == '.' {
		if r, _ := utf8.DecodeLastRuneInString(s[:start]); r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return Find(s, start+1)
		}
	}
	return []int{start, end}
}

// InOneForm reports whether a number, as Find gives it, is in the one form:
// digits, or digits, a point and digits.
func InOneForm(number string) bool { return oneForm.MatchString(number) }

// BothReadings gives the two numbers that one such as 1,250 could be: its comma
// marks the decimals, or groups thousands. ok is false for any other.
func BothReadings(number string) (decimal, grouped string, ok bool) {
	whole, rest, found := strings.Cut(number, ",")
	if !found || !leadsThousands(whole) || len(rest) != 3 || !oneForm.MatchString(rest) || strings.Contains(rest, ".") {
		return "", "", false
	}
	return whole + "." + rest, whole + rest, true
}

// leadsThousands reports whether digits can be the first group of a grouped number.
func leadsThousands(digits string) bool {
	return len(digits) >= 1 && len(digits) <= 3 && digits[0] != '0' && oneForm.MatchString(digits) && !strings.Contains(digits, ".")
}

// A rewriting is given for a number up to longest bytes, and an exponent up to
// largestPower.
const longest, largestPower = 30, 12

// Rewritten is number, as Find gives it, in the one form; ok is false when it
// can't be read in only one way, or is too long or large to write out.
func Rewritten(number string) (string, bool) {
	if m := eForm.FindStringSubmatch(number); m != nil {
		return shifted(m[1], m[2], m[3])
	}
	if m := tenForm.FindStringSubmatch(number); m != nil {
		p := powerParts.FindStringSubmatch(m[2])
		if p == nil {
			return "", false
		}
		mantissa := m[1]
		if mantissa == "" {
			mantissa = "1"
		}
		return shifted(mantissa, p[1], strings.Map(plainDigit, p[2]))
	}
	return plainReading(number)
}

// plainDigit turns a superscript digit into a plain one.
func plainDigit(r rune) rune {
	if i := slices.Index([]rune("⁰¹²³⁴⁵⁶⁷⁸⁹"), r); i >= 0 {
		return rune('0' + i)
	}
	return r
}

// shifted is mantissa times ten to the power, written out.
func shifted(mantissa, sign, power string) (string, bool) {
	if !InOneForm(mantissa) {
		var ok bool
		if _, _, two := BothReadings(mantissa); two {
			return "", false
		}
		if mantissa, ok = plainReading(mantissa); !ok {
			return "", false
		}
	}
	n, err := strconv.Atoi(power)
	if err != nil || n > largestPower || len(mantissa) > longest {
		return "", false
	}
	if sign != "" && sign != "+" && sign != "\u207a" {
		n = -n
	}
	whole, frac, _ := strings.Cut(mantissa, ".")
	digits, point := whole+frac, len(whole)+n
	if point <= 0 {
		digits, point = strings.Repeat("0", 1-point)+digits, 1
	}
	if point > len(digits) {
		digits += strings.Repeat("0", point-len(digits))
	}
	whole, frac = strings.TrimLeft(digits[:point], "0"), digits[point:]
	if whole == "" {
		whole = "0"
	}
	if frac != "" {
		whole += "." + frac
	}
	return whole, true
}

// plainReading reads a number with no exponent, when there is only one way to:
// a decimal comma, or thousands in groups of three, with or without decimals.
func plainReading(number string) (string, bool) {
	if len(number) > longest {
		return "", false
	}
	if rest, ok := strings.CutPrefix(number, "."); ok {
		return "0." + rest, InOneForm("0." + rest)
	}
	at := DigitRuns.FindAllStringIndex(number, -1)
	var groups, seps []string
	for i, loc := range at {
		groups = append(groups, number[loc[0]:loc[1]])
		if i == 0 {
			continue
		}
		sep := number[at[i-1][1]:loc[0]]
		switch {
		case spaceRun.MatchString(sep):
			sep = " "
		case sep == "\u2018" || sep == "\u2019":
			sep = "'"
		}
		seps = append(seps, sep)
	}
	if len(seps) == 0 {
		return "", false
	}
	if len(groups) == 2 && seps[0] == "," {
		if _, _, two := BothReadings(number); two {
			return "", false
		}
		return groups[0] + "." + groups[1], true
	}
	decimals := ""
	if last := seps[len(seps)-1]; last != seps[0] && (last == "," || last == ".") {
		decimals = "." + groups[len(groups)-1]
		groups, seps = groups[:len(groups)-1], seps[:len(seps)-1]
	}
	switch seps[0] {
	case ",", ".", " ", "'", "_":
	default:
		return "", false
	}
	if !leadsThousands(groups[0]) {
		return "", false
	}
	for i, sep := range seps {
		if sep != seps[0] || len(groups[i+1]) != 3 {
			return "", false
		}
	}
	return strings.Join(groups, "") + decimals, true
}
