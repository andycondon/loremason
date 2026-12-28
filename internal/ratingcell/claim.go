package ratingcell

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/andycondon/loremason/internal/number"
)

// Kind says what a claim is.
type Kind int

const (
	Text  Kind = iota // words that aren't read as values, whole
	Value             // a value, with or without a label
	Note              // the inside of a pair of brackets
)

// Claim is one thing a cell says.
type Claim struct {
	Kind  Kind
	Label Label  // a value's
	Text  string // without the label or the brackets; a value's has its sign, bound and unit
}

// Claims splits a Value cell into all that it says: each note in brackets, then
// each value under its label. A range with no label is its min and its max. When
// any part of the text outside the notes can't be read as a value, all of it is
// one Text claim, so that nothing the cell says is passed over. A bound such as
// < stays in its value's text and gives no label.
func Claims(cell string) []Claim {
	text, out := split(cell, true)
	if text == "" {
		return out
	}
	var values []Claim
	for _, part := range strings.Split(text, ", ") {
		c, ok := valueClaims(part)
		if !ok {
			return append(out, Claim{Kind: Text, Text: text})
		}
		values = append(values, c...)
	}
	return append(out, values...)
}

// TextClaims splits a cell of words, which holds no values: its notes, then the
// rest.
func TextClaims(cell string) []Claim {
	text, out := split(cell, false)
	if text == "" {
		return out
	}
	return append(out, Claim{Kind: Text, Text: text})
}

// split parts a cell's notes from the text outside brackets, which is given on
// one line. With labels, a label alone in brackets is no note but stays in the
// text, as in 14 pF (typ).
func split(cell string, labels bool) (text string, notes []Claim) {
	var out strings.Builder
	depth, open, done := 0, 0, 0
	for i, c := range cell {
		switch {
		case c == '(':
			if depth == 0 {
				open = i
			}
			depth++
		case c == ')' && depth > 0:
			depth--
			if depth > 0 {
				continue
			}
			out.WriteString(cell[done:open])
			done = i + 1
			inside := cell[open+1 : i]
			if _, isLabel := LabelOf(inside); labels && isLabel {
				out.WriteString(" " + inside)
			} else {
				notes = append(notes, Claim{Kind: Note, Text: inside})
			}
		}
	}
	out.WriteString(cell[done:])
	return strings.Join(strings.Fields(out.String()), " "), notes
}

// Claims also takes a ~ with a space on both sides, which can't mean "about".
var rangeJoins = regexp.MustCompile(`\s*` + RangeJoin + `\s*|\s+~\s+`)

// rangeEnds parts a range at what joins its ends. ok is false for a text with no
// such join, or more than one.
func rangeEnds(value string) (first, second string, ok bool) {
	num := number.Find(value, 0)
	if num == nil {
		return "", "", false
	}
	var at []int
	from := num[1] // where a join may start: past the number before it and its sign
	for _, loc := range rangeJoins.FindAllStringIndex(value, -1) {
		join := value[loc[0]:loc[1]]
		word := strings.TrimSpace(join)
		next := number.Find(value, loc[1])
		switch {
		case loc[0] < from:
			continue
		case loneDash.MatchString(word) && !IsRangeDash(join):
			continue
		case strings.EqualFold(word, "to") && len(word)+2 > len(join): // letters of a word
			continue
		case next == nil || strings.TrimLeft(value[loc[1]:next[0]], signs) != "":
			continue
		case at != nil:
			return "", "", false
		}
		at, from = loc, next[1]
	}
	if at == nil {
		return "", "", false
	}
	return value[:at[0]], value[at[1]:], true
}

// valueClaims reads one value, its label before or after it, or a range with no
// label.
func valueClaims(part string) ([]Claim, bool) {
	words := strings.Fields(part)
	if len(words) == 0 {
		return nil, false
	}
	named, labelled := LabelOf(words[0])
	if labelled {
		words = words[1:]
	} else if named, labelled = LabelOf(words[len(words)-1]); labelled {
		words = words[:len(words)-1]
	}
	value := strings.Join(words, " ")
	if low, high, ok := rangeEnds(value); ok && !labelled {
		lowUnit, lowOK := unit(low)
		highUnit, highOK := unit(high)
		if lowOK && highOK {
			if lowUnit == "" {
				low, lowUnit = strings.TrimSpace(low+" "+highUnit), highUnit
			}
			low, high, ok = inOrder(low, lowUnit, high, highUnit)
			if !ok {
				return nil, false
			}
			return []Claim{{Value, Min, low}, {Value, Max, high}}, true
		}
	}
	if _, ok := unit(value); !ok {
		return nil, false
	}
	return []Claim{{Value, named, value}}, true
}

// scaledUnit is a unit with its prefix apart; V and A may say DC or AC.
var scaledUnit = regexp.MustCompile(`^([pnu\x{b5}\x{3bc}mkKMG]?)(?:(V|A)(?:DC|AC|dc|ac)?|(ohm|Ω|\x{2126}|W|F|H|Hz))$`)

var scales = map[string]float64{
	"": 1, "p": 1e-12, "n": 1e-9, "u": 1e-6, "\u00b5": 1e-6, "\u03bc": 1e-6, "m": 1e-3, "k": 1e3, "K": 1e3, "M": 1e6, "G": 1e9,
}

// sameScale gives what to multiply the numbers of two units by to compare them;
// ok is false when they can't be compared.
func sameScale(a, b string) (scaleA, scaleB float64, ok bool) {
	if a == b {
		return 1, 1, true
	}
	x, y := scaledUnit.FindStringSubmatch(a), scaledUnit.FindStringSubmatch(b)
	if x == nil || y == nil {
		return 0, 0, false
	}
	base := func(m []string) string {
		if m[3] == "ohm" || m[3] == "\u2126" {
			return "Ω"
		}
		return m[2] + m[3]
	}
	return scales[x[1]], scales[y[1]], base(x) == base(y)
}

// inOrder gives the two ends of a range, the lower first, since one can be
// written from its higher end down, as in 5.5 V to 4.5 V. ok is false when their
// units don't say which is the lower. Ends with a sign, or whose number can be
// read in more than one way, stay as they are.
func inOrder(first, firstUnit, second, secondUnit string) (low, high string, ok bool) {
	if secondUnit == "" {
		secondUnit = firstUnit
	}
	scaleA, scaleB, ok := sameScale(firstUnit, secondUnit)
	if !ok {
		return "", "", false
	}
	size := func(end string) (float64, bool) {
		at := number.Find(end, 0)
		if at[0] != 0 {
			return 0, false
		}
		text := end[:at[1]]
		if !number.InOneForm(text) {
			var one bool
			if text, one = number.Rewritten(text); !one {
				return 0, false
			}
		}
		n, err := strconv.ParseFloat(text, 64)
		return n, err == nil
	}
	a, aOK := size(first)
	b, bOK := size(second)
	if aOK && bOK && a*scaleA > b*scaleB {
		return second, first, true
	}
	return first, second, true
}

// signs are what may stand between the start of a value and its number: a sign,
// a bound and spaces.
const signs = "+-−–±<>≤≥~ "

// unit returns what follows the number of a quantity: a sign or a bound, a
// number and a unit. A unit of several words holds no number and no label. ok is
// false for any other text.
func unit(quantity string) (string, bool) {
	s := strings.TrimLeft(quantity, signs)
	at := number.Find(s, 0)
	if at == nil || at[0] != 0 {
		return "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(s[at[1]:], "?"))
	words := strings.Fields(rest)
	return rest, len(words) <= 1 || number.Find(rest, 0) == nil && !HasLabel(rest)
}

// HasLabel reports whether one of a text's words is a label.
func HasLabel(text string) bool {
	return slices.ContainsFunc(strings.Fields(text), func(word string) bool {
		_, ok := LabelOf(word)
		return ok
	})
}
