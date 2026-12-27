package number

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A number is looked for in whatever form it is written, so that one in a
// wrong form is found whole: digits joined by points, commas, spaces and their
// look-alikes, with any exponent. Find is for a number that is then
// read; these patterns also find what is then refused, such as digits of other
// scripts.
const (
	// What joins digits to digits, beside space: joinMarks and a dot above.
	wideJoinMarks = joinMarks + `\x{2d9}`
	// The exponent of a power: ^-3, **3, ^{-3} or superscripts.
	widePower = AnySpace + `*(?:` + PowerSign + AnySpace + `*[{(]?` + AnySpace + `*(?:\+|` + MinusChars + `)?` +
		AnySpace + `*\p{Nd}+[})]?|[⁰¹²³⁴⁵⁶⁷⁸⁹⁺⁻]+)`
	// An e exponent: e3, E-3.
	wideEPower = AnySpace + `*[eE]` + AnySpace + `*(?:(?:\+|` + MinusChars + `)` + AnySpace + `*)?\p{Nd}+`
	// A power of ten that lost its superscript (10-3, 103). Space may stand
	// before the minus only when none follows it.
	wideLostPower = AnySpace + `*` + MinusChars + `\p{Nd}+|[1-9]\p{Nd}*`
	wideTimes     = AnySpace + `*[×xX*✕\x{b7}\x{22c5}\x{2219}\x{2022}]` + AnySpace + `*`
	// A times 10 is part of the number before it only when a power follows the
	// 10; without one it is a size, as in 3 x 10.
	wideExponent = `(?:` + wideEPower + `|` + widePower + `|` + wideTimes + `10(?:` + widePower + `|` + wideEPower + `|` + wideLostPower + `))`
)

var wideAnyNumber = regexp.MustCompile(`\.?\p{Nd}+(?:(?:[` + wideJoinMarks + `]|` + AnySpace + `)+\p{Nd}+)*` +
	wideExponent + `?`)

// Written is a number as a text writes it.
type Written struct {
	Text string
	Held bool // a ? stands straight after it
}

// AllWritten gives every number in a text, whole, in whatever form it is written.
func AllWritten(s string) []Written {
	var out []Written
	for _, at := range wideAnyNumber.FindAllStringIndex(s, -1) {
		text := s[at[0]:at[1]]
		// The point of "No.5" ends a word, and starts no number.
		if before, _ := utf8.DecodeLastRuneInString(s[:at[0]]); unicode.IsLetter(before) || before == '.' {
			text = strings.TrimPrefix(text, ".")
		}
		out = append(out, Written{Text: text, Held: strings.HasPrefix(s[at[1]:], "?")})
	}
	return out
}
