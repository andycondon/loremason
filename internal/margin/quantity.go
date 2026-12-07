package margin

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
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
	Prefix string  // "", "m", "u" or "k", as written (µ is read as u)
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
// and 1000, to four significant figures with trailing zeros dropped: 14.8 mohm,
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

var numberPattern = regexp.MustCompile(`\d+(?:\.\d+)?`)

// CellNumbers returns the numbers a rating cell holds, as written: each
// \d+(\.\d+)?, with a leading - kept only when it doesn't follow a digit, +
// or ± (so "+-25 mA" and "±25 mA" read 25, "4.5-5.5 V" reads 4.5 and 5.5,
// "-0.5 to 7 V" reads -0.5 and 7). A chain value is never negative, so a cited
// number matches a cell number of the same size whatever its sign.
func CellNumbers(cell string) []float64 {
	var out []float64
	for _, loc := range numberPattern.FindAllStringIndex(cell, -1) {
		n, err := strconv.ParseFloat(cell[loc[0]:loc[1]], 64)
		if err != nil {
			continue
		}
		if loc[0] > 0 && cell[loc[0]-1] == '-' {
			if r, _ := utf8.DecodeLastRuneInString(cell[:loc[0]-1]); !strings.ContainsRune("0123456789+±", r) {
				n = -n
			}
		}
		out = append(out, n)
	}
	return out
}

// unitWords and unitSymbols are how a cell may write each unit.
var (
	unitWords   = map[Unit]string{Volt: "volt", Amp: "amp(?:ere)?", Ohm: "ohm"}
	unitSymbols = map[Unit]string{Volt: "V", Amp: "A", Ohm: `\x{03a9}|\x{2126}`}
)

// prefixNames maps what a cell writes before a unit to a prefix as
// ParseQuantity writes it, with M for mega.
var prefixNames = map[string]string{
	"": "", "milli": "m", "m": "m", "micro": "u", "u": "u", "\u00b5": "u", "\u03bc": "u",
	"kilo": "k", "k": "k", "mega": "M", "meg": "M", "M": "M",
}

// CellPrefixes returns the prefixes, as ParseQuantity writes them ("", m, u,
// k, and M for mega, which no chain value can have), of the units of kind u the
// cell names after a number, spelled-out words included (milliohm, kΩ, mA, uA,
// volt): milli → m, micro, µ and u → u, kilo → k, mega, meg and M → M. It is nil
// when the cell names none.
func CellPrefixes(cell string, u Unit) []string {
	re := regexp.MustCompile(`\d\s*(milli|micro|kilo|mega|meg|[muk\x{b5}\x{3bc}M])?(?:(?:` + unitWords[u] + `)s?|` + unitSymbols[u] + `)(?:[^\pL]|$)`)
	var out []string
	for _, m := range re.FindAllStringSubmatch(cell, -1) {
		p := prefixNames[m[1]]
		found := false
		for _, have := range out {
			found = found || have == p
		}
		if !found {
			out = append(out, p)
		}
	}
	return out
}
