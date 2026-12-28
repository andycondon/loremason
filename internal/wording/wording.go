// Package wording compares two texts that may say the same: they can differ in
// spacing, in look-alikes of a symbol and in how a number is written. It also
// finds the quantities a text gives, apart from the numbers that are names.
package wording

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/andycondon/loremason/internal/number"
)

// Same reports whether a filed text and a newly read one differ only in
// spacing, in look-alikes of a symbol and in how their numbers are written. A
// number that is a name compares as written. When they are the same, kept is
// the filed text with only its numbers changed, to the writing the record
// takes; otherwise it is "".
func Same(filed, read string) (kept string, same bool) {
	a, b := tokens(filed, false), tokens(read, false)
	if !slices.EqualFunc(a, b, sameToken) {
		return "", false
	}
	done := 0
	for i, t := range a {
		if t.kind != aNumber {
			continue
		}
		kept += filed[done:t.start] + keptNumber(t, b[i])
		done = t.end
	}
	return kept + filed[done:], true
}

// SaidAlike reports whether a newly read text says what a filed one does. It is
// Same, but strict about numbers: a number that could be two values is
// the same only as the same digits.
func SaidAlike(filed, read string) bool {
	return slices.EqualFunc(tokens(filed, false), tokens(read, false), saidToken)
}

// SameName is Same for two texts in which every number is a name.
func SameName(filed, read string) bool {
	return slices.EqualFunc(tokens(filed, true), tokens(read, true), sameToken)
}

// NumbersKept reports whether every number in a text is somewhere in the body.
func NumbersKept(text, body string) bool {
	now := tokens(body, false)
	for _, t := range tokens(text, false) {
		if t.kind != aWord && t.kind != aMark &&
			!slices.ContainsFunc(now, func(n token) bool { return saidToken(t, n) }) {
			return false
		}
	}
	return true
}

type tokenKind int

const (
	aWord       tokenKind = iota // letters
	aMark                        // any other character
	aNumber                      // a quantity, however it is written
	aName                        // a number that is a name, and so text
	aJoinedName                  // a name joined to letters before it
)

// token is one word, mark or number of a text.
type token struct {
	kind       tokenKind
	text       string // as compared
	raw        string // as written, without a held number's ?
	start, end int    // its bytes, a held number's ? included
	held       bool   // a number with a ? straight after it
}

var (
	leadingSpace = regexp.MustCompile(`^` + number.AnySpace + `+`)
	minusSign    = regexp.MustCompile(`^` + number.MinusChars + `$`)
)

// namingWords are the words, in lower case, whose number after them is a name.
var namingWords = []string{
	"table", "tables", "tab", "figure", "figures", "fig", "figs", "page", "pages", "p", "pp", "pg",
	"pin", "pins", "section", "sections", "sect", "sec", "part", "parts", "pt",
	"version", "versions", "ver", "revision", "revisions", "rev", "revs", "number", "no", "nr",
}

// tokens splits a text into its words, marks and numbers, without its white
// space. With allNames every number is a name.
func tokens(s string, allNames bool) []token {
	var out []token
	for i := 0; i < len(s); {
		if space := leadingSpace.FindString(s[i:]); space != "" {
			i += len(space)
			continue
		}
		t := token{start: i}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch at := number.Find(s, i); {
		case at != nil && at[0] == i:
			t = numberToken(s, at, out, allNames)
		case unicode.IsLetter(r):
			end := i + size
			for end < len(s) {
				next, n := utf8.DecodeRuneInString(s[end:])
				if !unicode.IsLetter(next) && !unicode.IsMark(next) {
					break
				}
				end += n
			}
			t.kind, t.text, t.end = aWord, strings.Map(oneSymbol, s[i:end]), end
		case r == '+' && !allNames && isSign(s, i, out):
			i += size
			continue
		case r == '℃':
			t.kind, t.text, t.end = aMark, "°", i+size
			out = append(out, t)
			t.kind, t.text = aWord, "C"
		default:
			t.kind, t.text, t.end = aMark, strings.Map(oneSymbol, s[i:i+size]), i+size
		}
		out = append(out, t)
		i = t.end
	}
	return out
}

// numberToken reads the number at at, as number.Find gives it, after the
// tokens before it.
func numberToken(s string, at []int, before []token, allNames bool) token {
	t := token{kind: aNumber, start: at[0], end: at[1]}
	switch {
	case joinedToLetters(s[:at[0]]):
		t.kind = aJoinedName
	case allNames || afterNamingWord(before):
		t.kind = aName
	}
	if t.kind != aNumber {
		// A name ends at white space, which would join two numbers.
		if i := strings.IndexFunc(s[t.start:t.end], unicode.IsSpace); i >= 0 {
			t.end = t.start + i
		}
	}
	t.raw = s[t.start:t.end]
	t.text = printed(t.raw)
	if t.kind == aNumber && strings.HasPrefix(s[t.end:], "?") {
		t.held = true
		t.end++
	}
	return t
}

// joinedToLetters reports whether a number after before is joined to letters.
// An x between two numbers is a times sign, not a letter of a name.
func joinedToLetters(before string) bool {
	before = strings.TrimRight(before, "_")
	start := len(strings.TrimRightFunc(before, unicode.IsLetter))
	switch before[start:] {
	case "":
		return false
	case "x", "X":
		last, _ := utf8.DecodeLastRuneInString(strings.TrimRightFunc(before[:start], unicode.IsSpace))
		return !unicode.IsDigit(last)
	}
	return true
}

func afterNamingWord(before []token) bool {
	for _, t := range slices.Backward(before) {
		if t.kind == aMark && (t.text == "." || t.text == "#" || t.text == ":") {
			continue
		}
		return t.kind == aWord && slices.Contains(namingWords, strings.ToLower(t.text))
	}
	return false
}

// isSign reports whether the + at i is only the sign of the number after it.
func isSign(s string, i int, before []token) bool {
	if at := number.Find(s, i+1); at == nil || at[0] != i+1 {
		return false
	}
	if len(before) == 0 {
		return true
	}
	switch last := before[len(before)-1]; last.kind {
	case aWord:
		return last.end < i
	case aMark:
		return !strings.Contains(")]}+-±/", last.text)
	}
	return false
}

// oneSymbol gives the one rune that stands for a symbol and its look-alikes.
func oneSymbol(r rune) rune {
	switch {
	case r == 'μ': // the Greek letter, for the micro sign
		return 'µ'
	case r == '\u2126': // the ohm sign, for the Greek letter
		return 'Ω'
	case minusSign.MatchString(string(r)):
		return '-'
	}
	return r
}

// printed is a number as printed, but for what doesn't count: look-alikes, and
// white space other than a single one between two digits.
func printed(raw string) string {
	var b strings.Builder
	var last rune
	gap := false
	for _, r := range raw {
		if leadingSpace.MatchString(string(r)) {
			gap = true
			continue
		}
		if gap && unicode.IsDigit(last) && unicode.IsDigit(r) {
			b.WriteRune(' ')
		}
		b.WriteRune(oneSymbol(r))
		last, gap = r, false
	}
	return b.String()
}

// sameToken compares a filed token with a newly read one. A held number that
// was read is the same only as the same digits.
func sameToken(filed, read token) bool {
	if filed.kind != read.kind {
		return false
	}
	if filed.text == read.text {
		return true
	}
	if filed.kind != aNumber || read.held {
		return false
	}
	// The new text is meant to hold the one form, which has one value.
	values := readings(read.raw)
	if number.InOneForm(read.raw) {
		values = []string{trimZeros(read.raw)}
	}
	return slices.ContainsFunc(readings(filed.raw), func(v string) bool { return slices.Contains(values, v) })
}

// saidToken is sameToken for SaidAlike. Numbers that aren't printed with the
// same digits are the same only when each has one value and those are equal.
func saidToken(filed, read token) bool {
	if filed.kind != read.kind {
		return false
	}
	if filed.text == read.text {
		return true
	}
	if filed.kind != aNumber || read.held {
		return false
	}
	was, wasOK := oneValue(filed.raw)
	now, nowOK := oneValue(read.raw)
	return wasOK && nowOK && was == now
}

// oneValue gives the value of a number that can be read in only one way,
// without zeros at the end of its decimals.
func oneValue(raw string) (string, bool) {
	// Rewritten would take the point of 1.250 to group thousands.
	if number.InOneForm(raw) {
		return trimZeros(raw), true
	}
	r, ok := number.Rewritten(raw)
	return trimZeros(r), ok
}

// readings gives each value a number printed in any form can be, without zeros
// at the end of its decimals.
func readings(raw string) []string {
	var out []string
	if number.InOneForm(raw) {
		out = append(out, trimZeros(raw))
	}
	if r, ok := number.Rewritten(raw); ok {
		out = append(out, trimZeros(r))
	}
	if decimal, grouped, ok := number.BothReadings(raw); ok {
		out = append(out, trimZeros(decimal), trimZeros(grouped))
	}
	return out
}

func trimZeros(n string) string {
	if !strings.Contains(n, ".") {
		return n
	}
	return strings.TrimRight(strings.TrimRight(n, "0"), ".")
}

// keptNumber is how the record writes a number that is the same in both texts.
func keptNumber(filed, read token) string {
	switch {
	case read.held:
		return read.raw + "?"
	case number.InOneForm(filed.raw) && number.InOneForm(read.raw) && trimZeros(filed.raw) == trimZeros(read.raw):
		if len(filed.raw) < len(read.raw) {
			return filed.raw
		}
		return read.raw
	case number.InOneForm(read.raw):
		return read.raw
	case number.InOneForm(filed.raw):
		return filed.raw
	}
	for _, raw := range []string{read.raw, filed.raw} {
		if r, ok := number.Rewritten(raw); ok {
			return r
		}
	}
	return read.raw
}
