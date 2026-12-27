// Package ratingcell is the home of how a part record's Value cell is written:
// the words that label a value (min, typ, nom, max), what joins the two ends of
// a range, and the notes in brackets. Claims splits a cell by those rules into
// all it says, whatever the unit. The margin check, which needs only the volts,
// amps and ohms of a cell but reads them in looser text too, builds its own
// reading on the same words; a test there keeps the two in agreement.
package ratingcell

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/andycondon/loremason/internal/number"
)

// Label says which bound or kind of value a cell gives a number. Unlabelled,
// the zero value, is a number with none.
type Label int

const (
	Unlabelled Label = iota
	Min
	Typ
	Nom
	Max
)

// String writes the label as a message says it: "maximum".
func (l Label) String() string {
	switch l {
	case Min:
		return "minimum"
	case Typ:
		return "typical"
	case Nom:
		return "nominal"
	case Max:
		return "maximum"
	}
	return "no label"
}

// Word is the short word a cell writes for the label: "max", or "" for none.
func (l Label) Word() string {
	switch l {
	case Min:
		return "min"
	case Typ:
		return "typ"
	case Nom:
		return "nom"
	case Max:
		return "max"
	}
	return ""
}

// LabelWords is a pattern's alternatives for every word that labels a number,
// in lower case, longest first so that "minimum" isn't read as "min".
const LabelWords = `minimum|min|typical|typ|nominal|nom|maximum|max|unlabelled`

// labels maps each of LabelWords to its label.
var labels = map[string]Label{
	"min": Min, "minimum": Min, "typ": Typ, "typical": Typ, "nom": Nom, "nominal": Nom,
	"max": Max, "maximum": Max, "unlabelled": Unlabelled,
}

// LabelOf gives the label a word stands for, in any case and with or without a
// point after it. ok is false for a word that is no label.
func LabelOf(word string) (l Label, ok bool) {
	l, ok = labels[strings.TrimSuffix(strings.ToLower(strings.TrimSpace(word)), ".")]
	return l, ok
}

// RangeJoin is a pattern for what joins the two ends of a range, spaces aside.
// A hyphen or dash can also be a minus: IsRangeDash tells. A ~ isn't one, since
// it can also mean "about", as in 5 A ~6 A.
const RangeJoin = `(?:[` + number.HyphensAndDashes + `]|(?i:to)|\.\.\.?|…)`

var loneDash = regexp.MustCompile(`^[` + number.HyphensAndDashes + `]$`)

// IsRangeDash reports whether the text between two numbers is a range's dash: a
// hyphen or dash alone, without a space before it and none after, which is a
// minus.
func IsRangeDash(between string) bool {
	if !loneDash.MatchString(strings.TrimFunc(between, unicode.IsSpace)) {
		return false
	}
	spaceBefore := strings.TrimLeftFunc(between, unicode.IsSpace) != between
	spaceAfter := strings.TrimRightFunc(between, unicode.IsSpace) != between
	return spaceAfter || !spaceBefore
}
