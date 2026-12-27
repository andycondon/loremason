package margin

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// sparky reads a number only in the one form: digits, or digits, a point and
// digits. The patterns below find a number in whatever form it is written, so
// that no part of a longer one is taken for a number.
const (
	// Any space: plain, no-break, thin, narrow no-break, zero-width.
	anySpace = `[\s\x{0b}\x{85}\p{Z}\x{200b}-\x{200d}\x{2060}\x{feff}]`
	// What joins digits to digits: a comma, point, middle dot, apostrophe or
	// underscore, one of their look-alikes, or space alone.
	joiners = `(?:[,.\x{b7}\x{22c5}'\x{2018}\x{2019}_` + lookAlikes + `]|` + anySpace + `+)`
	// An acute accent, grave accent, prime, full-width comma, low quote, bullet
	// operator, bullet, full-width apostrophe, modifier apostrophe, reversed
	// quote and full-width point.
	lookAlikes = `\x{b4}\x{60}\x{2032}\x{ff0c}\x{201a}\x{2219}\x{2022}\x{ff07}\x{2bc}\x{201b}\x{ff0e}`
	// The sign of a power: ^ or **.
	powerSign = `(?:\^|\*\*)`
	// The exponent of a power of ten: ^-3, **3, ^{-3} or superscripts.
	caretPower = powerSign + anySpace + `*[{(]?` + anySpace + `*(?:\+|` + minusChars + `)?` + anySpace + `*\d+[})]?`
	superPower = `[\x{207a}\x{207b}]?[\x{b2}\x{b3}\x{b9}\x{2070}\x{2074}-\x{2079}]+`
	power      = anySpace + `*(?:` + caretPower + `|` + superPower + `)`
	times      = anySpace + `*[\x{d7}xX*\x{b7}\x{22c5}\x{2219}\x{2022}]` + anySpace + `*`
	// An e exponent: e3, E-3.
	ePower = anySpace + `*[eE]` + anySpace + `*(?:(?:\+|` + minusChars + `)` + anySpace + `*)?\d+`
	// A power of ten that lost its superscript (10-3, 103). Space may stand
	// before the minus only when none follows it.
	lostPower = anySpace + `*` + minusChars + `\d+|[1-9]`
	// An exponent after digits: e3, ^3, a superscript, or a times power of ten.
	exponent = `(?:` + ePower + `|` + power + `|` + times + `10(?:` + power + `|` + ePower + `|` + lostPower + `))`
)

var (
	// A number in any form. An exponent comes before a joiner, so that the
	// middle dot of 1.5·10^-3 multiplies.
	anyNumber = regexp.MustCompile(`\.?\d+(?:` + exponent + `|` + joiners + `\d+)*`)
	oneForm   = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	// A number with an e exponent: the mantissa, the sign and the digits.
	eForm = regexp.MustCompile(`^(.+?)` + anySpace + `*[eE]` + anySpace + `*(\+|` + minusChars + `)?` + anySpace + `*(\d+)$`)
	// A power of ten, alone or after a mantissa and a times sign.
	tenForm = regexp.MustCompile(`^(?:(.+?)` + times + `)?10(` + power + `)$`)
	// The sign and digits of a power.
	powerParts = regexp.MustCompile(`^` + anySpace + `*(?:` + powerSign + anySpace + `*[{(]?)?` + anySpace + `*(\+|\x{207a}|` + minusChars + `)?` + anySpace + `*([^})]+)[})]?$`)
	digitRuns  = regexp.MustCompile(`\d+`)
	spaceRun   = regexp.MustCompile(`^` + anySpace + `+$`)
)

// writtenNumber finds the start and end of the first number in s, whole, in
// whatever form it is written, without a sign before it or a unit after it; nil
// when s has none.
func writtenNumber(s string) []int { return writtenNumberFrom(s, 0) }

// writtenNumberFrom is writtenNumber of s from the byte at, with what stands
// before it: a point starts a number (.5) unless it follows a letter, a digit
// or another point, so 4.5 V...5.5 V has 5.5 where "typ.5 V" has 5.
func writtenNumberFrom(s string, at int) []int {
	loc := anyNumber.FindStringIndex(s[at:])
	if loc == nil {
		return nil
	}
	start, end := at+loc[0], at+loc[1]
	if s[start] == '.' {
		if r, _ := utf8.DecodeLastRuneInString(s[:start]); r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return writtenNumberFrom(s, start+1)
		}
	}
	return []int{start, end}
}

// inOneForm reports whether a number, as writtenNumber finds it, is in the one
// form: digits, or digits, a point and digits.
func inOneForm(number string) bool { return oneForm.MatchString(number) }

// howToRewrite is a clause, for a number not in the one form, that quotes it and
// says how to write it. It speaks of the digits only, not of a sign or a unit.
// A number that could be two gets both readings; one with no sure reading, only
// the form.
func howToRewrite(number string) string {
	if decimal, grouped, ok := bothReadings(number); ok {
		return fmt.Sprintf("\"%s\" could be %s or %s: write %s if the comma marks the decimals, or %s if it groups thousands",
			number, decimal, grouped, decimal, grouped)
	}
	if as, ok := rewritten(number); ok {
		return fmt.Sprintf("write \"%s\" as %s", number, as)
	}
	return fmt.Sprintf("write \"%s\" in digits, with a point for decimals, nothing between groups of digits and no exponent", number)
}

// bothReadings gives the two numbers 1,250 could be.
func bothReadings(number string) (decimal, grouped string, ok bool) {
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

// rewritten is number in the one form, when it can be read only one way.
func rewritten(number string) (string, bool) {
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
	if !inOneForm(mantissa) {
		var ok bool
		if _, _, two := bothReadings(mantissa); two {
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
		return "0." + rest, inOneForm("0." + rest)
	}
	at := digitRuns.FindAllStringIndex(number, -1)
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
		if _, _, two := bothReadings(number); two {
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
