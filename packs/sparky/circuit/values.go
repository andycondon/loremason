package circuit

import (
	"math/big"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// sameValue reports whether two values of a part are one value, however each is
// written. Space around a value doesn't count, and the same text is the same
// value. Otherwise both have to be quantities, or the same number of them in a
// row, with exactly equal amounts and the same units in order. Text that isn't
// read as that is the same only when written the same, case included: when it
// isn't certain that two values are the same, they differ. Any space that
// unicode.IsSpace knows, a no-break space included, counts as space.
func sameValue(intended, drawn string) bool {
	intended, drawn = strings.TrimSpace(intended), strings.TrimSpace(drawn)
	if intended == drawn {
		return true
	}
	a, aOK := readQuantities(intended)
	b, bOK := readQuantities(drawn)
	return aOK && bOK && slices.EqualFunc(a, b, func(x, y quantity) bool {
		return x.unit == y.unit && x.amount.Cmp(y.amount) == 0
	})
}

// quantity is one quantity of a part's value.
type quantity struct {
	amount *big.Rat // in the unit without a prefix, exact
	unit   string   // "ohm", "F", "H", "V", "A", "W", "Hz", or "" when it isn't known
}

// The micro sign comes in two code points (U+00B5 and U+03BC), the ohm sign in
// two (U+03A9 and U+2126).
const (
	prefixLetters = `pnu\x{b5}\x{3bc}mkKMG`
	ohmUnits      = `[Oo]hms?|\x{3a9}|\x{2126}`
)

// quantityAtStart is a quantity at the start of a text. Its groups are the three
// of a number whose prefix or R stands for the point, as in 4k7, then the number
// otherwise, an R straight after it, its prefix, and the unit. Its \s is ASCII
// space only, so readQuantities makes every other space one of those first.
var quantityAtStart = regexp.MustCompile(`^(?:(\d+)([R` + prefixLetters + `])(\d+)` +
	`|(\d+(?:\.\d+)?)(?:(R)|\s*([` + prefixLetters + `]))?)` +
	`(?:\s*(` + ohmUnits + `|Hz|F|H|V|A|W))?`)

var ohmUnit = regexp.MustCompile(`^(?:` + ohmUnits + `)$`)

// unitForPoint is a unit that lets p, n, u, m or G stand for the point. Part
// names are written that way too, as in 1n5400 and 2n2220A, so without such a
// unit the text isn't a quantity: 1n5400 would otherwise pass as 1n540. V, A and
// W end names, so they aren't among them.
var unitForPoint = regexp.MustCompile(`^(?:` + ohmUnits + `|F|H|Hz)$`)

// powers is the power of ten that each prefix stands for.
var powers = map[string]string{
	"": "0", "p": "-12", "n": "-9", "u": "-6", "\u00b5": "-6", "\u03bc": "-6",
	"m": "-3", "k": "3", "K": "3", "M": "6", "G": "9",
}

// readQuantities reads a text as quantities with space between them, and reports
// whether all of it is that. Where there are several, each needs a prefix or a
// unit, so that `1 000 ohm` isn't read as two.
func readQuantities(text string) ([]quantity, bool) {
	var out []quantity
	bare := false // one of them has no prefix and no unit
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, text)
	for {
		m := quantityAtStart.FindStringSubmatch(text)
		if m == nil {
			return nil, false
		}
		number, prefix, unit := m[4], m[6], m[7]
		r := m[5] != ""
		if point := m[2]; point != "" {
			number = m[1] + "." + m[3]
			if !slices.Contains([]string{"R", "k", "K", "M"}, point) && !unitForPoint.MatchString(unit) {
				return nil, false
			}
			if point == "R" {
				r = true
			} else {
				prefix = point
			}
		}
		switch {
		case r && unit != "" && !ohmUnit.MatchString(unit):
			return nil, false
		case r || ohmUnit.MatchString(unit):
			unit = "ohm"
		case unit == "" && slices.Contains([]string{"", "k", "K", "M"}, prefix):
			bare = bare || prefix == ""
			unit = "ohm"
		}
		amount, ok := new(big.Rat).SetString(number + "e" + powers[prefix])
		if !ok {
			return nil, false
		}
		out = append(out, quantity{amount, unit})

		rest := text[len(m[0]):]
		if rest == "" {
			return out, len(out) == 1 || !bare
		}
		text = strings.TrimLeft(rest, " ")
		if text == rest {
			return nil, false
		}
	}
}
