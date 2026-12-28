package circuit

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/words"
)

// This file judges a footprint by its package and never by pad or body sizes:
// which packages a part's record lists, which the footprint's name is for, and
// whether two names are one package. It passes or fails a footprint only when
// sure, and otherwise warns.

// packageName is what one name that sparky knows says.
type packageName struct {
	family string // names of one package share it
	pins   int    // the count the name itself gives, or 0
}

// packageNames are all the package names that sparky knows. A name outside
// this table is never guessed at.
var packageNames = map[string]packageName{
	"SOIC": {family: "SOIC"}, "SO": {family: "SOIC"},
	"SOP": {family: "SOP"}, "SSOP": {family: "SSOP"}, "TSSOP": {family: "TSSOP"},
	"TVSOP": {family: "TVSOP"}, "VSSOP": {family: "VSSOP"}, "MSOP": {family: "MSOP"},
	"DIP": {family: "DIP"}, "PDIP": {family: "DIP"},
	"QFN": {family: "QFN"}, "VQFN": {family: "VQFN"}, "WQFN": {family: "WQFN"}, "DFN": {family: "DFN"},
	"SOT-23": {family: "SOT-23"}, "SC-70": {family: "SC-70"},
	"SOT-353": {family: "SC-70", pins: 5}, "SOT-363": {family: "SC-70", pins: 6},
	"SOT-553": {family: "SOT-553", pins: 5}, "SOT-563": {family: "SOT-563", pins: 6},
	// A diode's package is told by its name alone, so each has the two pins.
	"DO-41":    {family: "DO-41", pins: 2},
	"DO-214AA": {family: "SMB", pins: 2}, "SMB": {family: "SMB", pins: 2},
	"DO-214AB": {family: "SMC", pins: 2}, "SMC": {family: "SMC", pins: 2},
	"DO-214AC": {family: "SMA", pins: 2}, "SMA": {family: "SMA", pins: 2},
}

// looseNames are the pairs of families that makers use for each other.
var looseNames = [][2]string{
	{"SOP", "SOIC"}, {"SOP", "SSOP"}, {"SOP", "TSSOP"},
	{"QFN", "VQFN"}, {"QFN", "WQFN"},
	{"MSOP", "VSSOP"},
}

// plainSOT23Pins is the count of KiCad's footprint `SOT-23`. In a record the
// same name with no count is a count not given.
const plainSOT23Pins = 3

// namedPackage is a package name found in a text, with its pin count.
type namedPackage struct {
	written string
	family  string
	pins    int // 0 when not given
	// What stands before the name that sparky doesn't know, and that may make
	// it another package, as `PowerPAK` does `SO-8`. Empty when nothing does.
	qualifier string
}

// String writes the name with its qualifier and the count that was read beside
// it.
func (p namedPackage) String() string {
	name := p.written
	if p.pins != 0 && packageNames[p.written].pins == 0 {
		name += "-" + strconv.Itoa(p.pins)
	}
	if p.qualifier != "" {
		name = p.qualifier + " " + name
	}
	return name
}

// match is what judging two names answers.
type match int

const (
	differentPackage match = iota
	unsurePackage
	samePackage
)

// judge answers whether two names are for one package. A qualified name is
// never surely the same as another.
func judge(a, b namedPackage) match {
	bothCounted := a.pins != 0 && b.pins != 0
	loose := slices.Contains(looseNames, [2]string{a.family, b.family}) ||
		slices.Contains(looseNames, [2]string{b.family, a.family})
	switch {
	case a.family != b.family && !loose, bothCounted && a.pins != b.pins:
		return differentPackage
	case loose, !bothCounted, a.qualifier != "", b.qualifier != "":
		return unsurePackage
	}
	return samePackage
}

var (
	// A word here runs over hyphens, so that no part of `U-DFN` or `TSOT-23` is
	// read as a name.
	packageWord = regexp.MustCompile(`[A-Za-z0-9]+(?:-[A-Za-z0-9]+)*`)
	// The count written onto a name, as in `TSSOP-14`.
	suffixCount = regexp.MustCompile(`^-([0-9]+)`)
	// What after a suffix count makes it a dimension instead.
	dimension = regexp.MustCompile(`^(?:[A-Za-z0-9]|\.[0-9]| ?mm\b| ?[x×] ?[0-9])`)
	// The count in brackets after a name, as in `(SOP/TSSOP, 14)`.
	listedCount = regexp.MustCompile(`^(?:/[A-Z0-9-]+)*, *([0-9]+) *(?:\)|$)`)
	// A count written in words, as in `8 pins`.
	pinWords = regexp.MustCompile(`(?:^|[^0-9.A-Za-z])([0-9]+)[ -](?:pins?|leads?)\b`)
	// A bracket that ends in a count, such as `(CFP, 14)`.
	bracketCount = regexp.MustCompile(`\([^()]*, *[0-9]+\)`)
	// The end of a sentence that another follows.
	sentenceEnd = regexp.MustCompile(`\.\s+[A-Z]`)
	// What ends a phrase, within which a word before a name qualifies it.
	phraseEnd = regexp.MustCompile(`(?i)[,:;/()\[\]]|\.\s|\b(?:and|or)\b`)
	// A pin count in words, whose words qualify no name.
	pinCount = regexp.MustCompile(`(?i)\b[0-9]+[ -]?(?:pins?|leads?)\b`)
	// A word of capitals with a count written on it, as in `CFP-14`, `SO8` and
	// `SOT353-1`, which may be a package that sparky doesn't know.
	countedWord = regexp.MustCompile(`^[A-Z]+-?[0-9]+(?:-[0-9]+)*$`)
	// What after a word makes its digits the whole part of a decimal number.
	decimals = regexp.MustCompile(`^\.[0-9]`)
)

// knownName returns the longest start of word, up to a hyphen, that is a
// package name, or "": what follows it may be the count.
func knownName(word string) string {
	for {
		if _, ok := packageNames[word]; ok {
			return word
		}
		cut := strings.LastIndexByte(word, '-')
		if cut < 0 {
			return ""
		}
		word = word[:cut]
	}
}

// qualifierOf returns what qualifies a name that follows before: the text from
// the first word of its phrase that is neither a package name nor part of a pin
// count, or "".
func qualifierOf(before string) string {
	if ends := phraseEnd.FindAllStringIndex(before, -1); ends != nil {
		before = before[ends[len(ends)-1][1]:]
	}
	// Blanked and not cut, so that the places in both are the same.
	uncounted := pinCount.ReplaceAllStringFunc(before, func(count string) string {
		return strings.Repeat(" ", len(count))
	})
	for _, at := range packageWord.FindAllStringIndex(uncounted, -1) {
		if knownName(uncounted[at[0]:at[1]]) == "" {
			return strings.TrimSpace(before[at[0]:])
		}
	}
	return ""
}

// namesIn returns the package names that stand as whole words in text, each
// with the count written beside it and what qualifies it.
func namesIn(text string) []namedPackage {
	var out []namedPackage
	for _, at := range packageWord.FindAllStringIndex(text, -1) {
		name := knownName(text[at[0]:at[1]])
		if name == "" {
			continue
		}
		known := packageNames[name]
		p := namedPackage{written: name, family: known.family, pins: known.pins, qualifier: qualifierOf(text[:at[0]])}
		if p.pins == 0 {
			p.pins = countAfter(text[at[0]+len(name):])
		}
		out = append(out, p)
	}
	return out
}

// countAfter returns the count that what follows a name gives it, or 0.
func countAfter(rest string) int {
	if m := suffixCount.FindStringSubmatch(rest); m != nil && !dimension.MatchString(rest[len(m[0]):]) {
		return number(m[1])
	}
	if m := listedCount.FindStringSubmatch(rest); m != nil {
		return number(m[1])
	}
	return 0
}

// number reads digits, and 0 when there are too many to be a count.
func number(digits string) int {
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}
	return n
}

// footprintNames returns the packages that a footprint's name gives, read from
// the pieces between its underscores, its library left out. A name is qualified
// by an earlier piece that is neither `D` nor gives a package name.
func footprintNames(footprint string) []namedPackage {
	if _, name, ok := strings.Cut(footprint, ":"); ok {
		footprint = name
	}
	var out []namedPackage
	qualifier := ""
	for _, piece := range strings.Split(footprint, "_") {
		names := namesIn(piece)
		for _, p := range names {
			if p.written == "SOT-23" && piece == p.written {
				p.pins = plainSOT23Pins
			}
			if qualifier != "" {
				p.qualifier = qualifier
			}
			out = append(out, p)
		}
		if len(names) == 0 && piece != "D" && qualifier == "" {
			qualifier = piece
		}
	}
	return out
}

// recordPackages are the packages a part's record lists.
type recordPackages struct {
	names   []namedPackage
	listed  []string // each as a report writes it, once
	unknown bool     // one of them has no name that sparky knows
}

// packageRows returns the rows and list lines of the pinout section whose Item
// is Package or Packages, alone or followed by a comma. What follows the comma
// is the row's qualifier. A row is the part's own when a word of its qualifier
// is the record's part number or goes on from it. When the part has a row of
// its own, the rows of other parts are left out: those that aren't its own and
// whose qualifier starts with a word that has a digit and is neither a package
// name nor a pin count.
func packageRows(part *graph.Node) []itemRow {
	var rows []itemRow
	for _, row := range pinoutItems(part) {
		item, _, _ := strings.Cut(row.item, ",")
		if strings.EqualFold(item, "Package") || strings.EqualFold(item, "Packages") {
			rows = append(rows, row)
		}
	}
	// Scalar, as partNumber reads it.
	value, _ := part.Fields.Get(fieldPartNumber)
	number, _ := value.Scalar()
	own := func(row itemRow) bool {
		return number != "" && slices.ContainsFunc(rowQualifier(row), func(word string) bool {
			return word == number || goesOn(word, number)
		})
	}
	if !slices.ContainsFunc(rows, own) {
		return rows
	}
	return slices.DeleteFunc(rows, func(row itemRow) bool {
		words := rowQualifier(row)
		return !own(row) && len(words) > 0 && strings.ContainsAny(words[0], "0123456789") &&
			knownName(words[0]) == "" && !startsWithPinCount(strings.Join(words, " "))
	})
}

// rowQualifier returns the words that follow the comma in a row's Item.
func rowQualifier(row itemRow) []string {
	_, qualifier, _ := strings.Cut(row.item, ",")
	var out []string
	for _, word := range strings.FieldsFunc(qualifier, func(c rune) bool { return strings.ContainsRune(" \t,;:/()[]", c) }) {
		if word = strings.Trim(word, "`*\"'."); word != "" {
			out = append(out, word)
		}
	}
	return out
}

func startsWithPinCount(text string) bool {
	at := pinCount.FindStringIndex(text)
	return at != nil && at[0] == 0
}

// mayBeAPackage reports whether text, which has no package name that sparky
// knows, may still list a package: it gives a pin count, or has a word of
// capitals with a count written on it.
func mayBeAPackage(text string) bool {
	if bracketCount.MatchString(text) || pinWords.MatchString(text) {
		return true
	}
	return slices.ContainsFunc(packageWord.FindAllStringIndex(text, -1), func(at []int) bool {
		return countedWord.MatchString(text[at[0]:at[1]]) && !decimals.MatchString(text[at[1]:])
	})
}

// packagesOf reads the packages that the part's package rows list. In a value,
// `;` and the end of a sentence separate entries.
func packagesOf(part *graph.Node) recordPackages {
	var out recordPackages
	list := func(text string) {
		if !slices.Contains(out.listed, text) {
			out.listed = append(out.listed, text)
		}
	}
	for _, row := range packageRows(part) {
		var entries []string
		for _, between := range strings.Split(row.value, ";") {
			entries = append(entries, sentences(between)...)
		}
		for i, entry := range entries {
			names := namesIn(entry)
			if len(names) == 0 {
				// After the first entry, text that can't be a package only
				// says more about the ones before it.
				if i == 0 || mayBeAPackage(entry) {
					out.unknown = true
					list(entry)
				}
				continue
			}
			for _, p := range names {
				if m := pinWords.FindStringSubmatch(entry); p.pins == 0 && m != nil {
					p.pins = number(m[1])
				}
				out.names = append(out.names, p)
				list(p.String())
			}
		}
	}
	return out
}

// sentences splits text where a sentence ends and another starts, and leaves
// out empty ones.
func sentences(text string) []string {
	var out []string
	add := func(s string) {
		if s = strings.TrimSuffix(strings.TrimSpace(s), "."); s != "" {
			out = append(out, s)
		}
	}
	start := 0
	for _, at := range sentenceEnd.FindAllStringIndex(text, -1) {
		add(text[start:at[0]])
		start = at[1] - 1 // the next sentence's capital
	}
	add(text[start:])
	return out
}

// footprint judges the drawn footprint against the packages that the record
// lists: it passes when it surely is for one, is a difference when it surely
// isn't, and otherwise is a warning that says why it wasn't checked.
func (r *Records) footprint(drawn DrawnPart, part *graph.Node) {
	if drawn.Footprint == "" {
		r.warn("%s: its footprint wasn't checked against its packages, since the drawing gives it none", drawn.Ref)
		return
	}
	unchecked := func(why string, args ...any) {
		r.warn("%s: its footprint, %s, wasn't checked against its packages, since "+why,
			append([]any{drawn.Ref, drawn.Footprint}, args...)...)
	}
	record := packagesOf(part)
	names := footprintNames(drawn.Footprint)
	best := differentPackage
	for _, name := range names {
		for _, listed := range record.names {
			best = max(best, judge(name, listed))
		}
	}
	listed := words.AndList(record.listed)
	switch {
	case best == samePackage:
	case len(record.listed) == 0:
		unchecked("the record of its selected part, %s, lists none under \"%s\"", part.ID, pinoutSection)
	case len(names) == 0:
		unchecked("sparky knows no package by that name")
	case best == unsurePackage:
		unchecked("sparky can't tell whether it is for one that the record of its selected part, %s, lists: %s", part.ID, listed)
	case record.unknown:
		unchecked("sparky doesn't know every package that the record of its selected part, %s, lists: %s", part.ID, listed)
	default:
		r.differ("%s: its footprint, %s, is for none of the packages in the record of its selected part, %s, which lists %s",
			drawn.Ref, drawn.Footprint, part.ID, listed)
	}
}
