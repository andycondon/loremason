package wording

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/andycondon/loremason/internal/number"
	"github.com/andycondon/loremason/internal/ratingcell"
)

// OneFormIfSure is the number in the one form when it isn't yet and can be
// read in only one way, and as written otherwise, as one that could be two
// numbers is.
func OneFormIfSure(f Figure) string {
	raw := f.Raw
	if f.Either {
		return raw
	}
	if _, _, both := number.BothReadings(raw); !both && !number.InOneForm(raw) {
		if r, ok := number.Rewritten(raw); ok {
			return r
		}
	}
	return raw
}

// Figure is one number of a quantity.
type Figure struct {
	Sign string // "", "-" or "±"
	Raw  string // as written, without a held number's ?
	At   int    // where Raw starts
	Held bool
	// Either marks a title's number that could be one number or two, where
	// the filed rows don't say which.
	Either bool
}

// Quantity is numbers that share a unit, as a title or a cell gives them.
type Quantity struct {
	Figures    []Figure
	Unit       string // as compared; "" for none
	Size       bool   // its numbers are joined by a times sign
	Start, End int    // its bytes, the sign and the unit included
	MayName    bool   // it may be part of a name
	InWords    bool   // its unit is a word, such as amp, joined by a hyphen
}

// SameFigure reports whether two numbers can be the same, as Same
// compares them, but for one in the one form, which has one value.
func SameFigure(a, b Figure) bool {
	if printed(a.Raw) == printed(b.Raw) {
		return true
	}
	values := func(raw string) []string {
		if number.InOneForm(raw) {
			return []string{trimZeros(raw)}
		}
		return readings(raw)
	}
	others := values(b.Raw)
	return slices.ContainsFunc(values(a.Raw), func(v string) bool { return slices.Contains(others, v) })
}

// Gives reports whether the quantity has the number, with its sign and unit.
func (q Quantity) Gives(f Figure, unit string) bool {
	return q.Unit == unit && slices.ContainsFunc(q.Figures, func(g Figure) bool {
		return g.Sign == f.Sign && SameFigure(f, g)
	})
}

var (
	dash = `[` + number.HyphensAndDashes + `]`
	// What may stand between two numbers that share a unit, with the second's sign.
	connector = regexp.MustCompile(`^\??\s*(or|and|/|x|X|×|~|` + ratingcell.RangeJoin + `)\s*(\+|±|` + number.MinusChars + `)?$`)
	// A sign that stands before a number, where no word or number runs into it.
	signBefore = regexp.MustCompile(`(?:^|[^\pL\pN\s)\]]|\s)(\+|` + number.MinusChars + `|±\s*)$`)
	hyphenTo   = regexp.MustCompile(`([\pL\pN]+)` + dash + `$`)
	hyphenFrom = regexp.MustCompile(`^\??` + dash + `(\pL+)`)
	// Letters and then a digit, after a number.
	runOn      = regexp.MustCompile(`^(\pL+)\d`)
	squared    = regexp.MustCompile(`^(?:m|mm|cm|µm)[23](?:$|[^\pL\pN])`)
	supply     = regexp.MustCompile(`(?:^|[^\pL\pN])(?:AC|DC)$`)
	timesNext  = regexp.MustCompile(`^[xX]\s*[+±-]?\.?\d`)
	qualifier  = regexp.MustCompile(`^\s+(?:rms|RMS|peak to peak|peak|pk-pk|pk|p-p|pp|dc|DC|ac|AC)\b`)
	ohmWord    = regexp.MustCompile(`(?i)ohms?`)
	knownUnits = regexp.MustCompile(`^` + unitSymbol + `(?:[/·]` + unitSymbol + `)*$`)
	// A DC or AC that is a word of its own, as in DC-DC and AC/DC.
	joinedSupply = regexp.MustCompile(`^(?i:ac|dc)(?:/|` + dash + `)\pL`)
	// A unit spelled out and joined to the number before it, as in 5-amp.
	spelledUnit = regexp.MustCompile(`^\??` + dash + `((?i:amp|volt|watt)[sS]?)(?:$|[^\pL\pN])`)
	// What stands before a number whose naming word counts pins or the like,
	// as in 3-pin 5 V and 8 pin 5V.
	countedWord = regexp.MustCompile(`\d(?:` + dash + `\pL+|` + number.AnySpace + `+(?i:pins?))(?:[.#:]|` + number.AnySpace + `)*$`)
)

const unitSymbol = `(?:[pnµumkKMGTf]?(?:VAC|VDC|Vac|Vdc|Vrms|VRMS|Vpp|VA|V|Ah|A|Wh|W|F|H|Ω|Hz|s|J|Pa|N|T|g|m|B|bps|sps|C|K)|mil|%|ppm|ppb|dB[mic]?|°[CF]?)[²³23]?`

// NormUnit is a unit as compared: with one space between its words, one rune
// for a symbol and its look-alikes, and Ω for ohm.
func NormUnit(u string) string {
	u = strings.ReplaceAll(strings.Join(strings.Fields(u), " "), "℃", "°C")
	return ohmWord.ReplaceAllString(strings.Map(oneSymbol, u), "Ω")
}

// unitWord is the run of s that may be a unit.
func unitWord(s string) string {
	end := strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(",;:()[]{}.~…×?=<>+±\"'"+number.HyphensAndDashes, r) || minusSign.MatchString(string(r))
	})
	if end < 0 {
		return s
	}
	return s[:end]
}

func skipSpace(s string, i int) int { return i + len(leadingSpace.FindString(s[i:])) }

// qualifierAt gives the length of the word at the start of s that says which
// kind a unit is, the white space before it included, or 0 when there is none.
func qualifierAt(s string) int {
	q := qualifier.FindString(s)
	if q == "" || joinedSupply.MatchString(s[skipSpace(s, 0):]) {
		return 0
	}
	return len(q)
}

// unitAfter gives the unit at the start of s, which follows a number, and
// where it ends. It is a unit's symbol, or letters joined to the number, with
// the words that say which kind it is, or else one of units, all of its words.
// A DC or AC joined to letters after it is no part of the unit.
func unitAfter(s string, units []string) (string, int) {
	i := skipSpace(s, 0)
	word := strings.TrimRight(unitWord(s[i:]), "/")
	if word == "" || timesNext.MatchString(s[i:]) {
		return "", 0
	}
	unit, end := "", 0
	first, _ := utf8.DecodeRuneInString(word)
	if knownUnits.MatchString(NormUnit(word)) || i == 0 && !unicode.IsDigit(first) && first != '/' {
		end = i + len(word)
		for n := qualifierAt(s[end:]); n > 0; n = qualifierAt(s[end:]) {
			end += n
		}
		unit = NormUnit(s[i:end])
	}
	for _, u := range units {
		at, joined := 0, false
		for i := range strings.Fields(u) {
			at = skipSpace(s, at)
			joined = joined || i > 0 && joinedSupply.MatchString(s[at:])
			at += len(unitWord(s[at:]))
		}
		if at > end && !joined && NormUnit(s[:at]) == u && qualifierAt(s[at:]) == 0 {
			unit, end = u, at
		}
	}
	return unit, end
}

// knownUnitAfter reports whether a known unit follows a number, where s is
// what stands after it, and whether white space stands between them.
func knownUnitAfter(s string) (known, spaced bool) {
	s = strings.TrimPrefix(s, "?")
	i := skipSpace(s, 0)
	return knownUnits.MatchString(NormUnit(strings.TrimRight(unitWord(s[i:]), "/"))), i > 0
}

// isName reports whether the number token is part of a name, or else whether
// it may be one, which can't be told. afterName says that the number before it
// is one.
func isName(s string, t token, afterName bool) (name, mayBe bool) {
	before, after := s[:t.start], s[t.start+len(t.raw):]
	if t.kind != aJoinedName && spelledUnit.MatchString(after) {
		return false, false
	}
	switch t.kind {
	case aName:
		// After a naming word only a known unit makes it a rating.
		switch known, spaced := knownUnitAfter(after); {
		case !known:
			return true, false
		case !countedWord.MatchString(before):
			return !spaced, spaced
		}
	case aJoinedName:
		unit, _ := unitAfter(after, nil)
		return !supply.MatchString(before) || unit == "" || runOn.MatchString(after), false
	}
	if m := runOn.FindStringSubmatch(after); m != nil && m[1] != "x" && m[1] != "X" && !squared.MatchString(after) {
		return true, false
	}
	if m := hyphenTo.FindStringSubmatch(before); m != nil {
		if strings.IndexFunc(m[1], unicode.IsLetter) < 0 {
			if afterName {
				return true, false
			}
		} else if !knownUnits.MatchString(NormUnit(strings.TrimLeftFunc(m[1], unicode.IsDigit))) {
			return true, false
		}
	}
	m := hyphenFrom.FindStringSubmatch(after)
	return m != nil && !knownUnits.MatchString(NormUnit(m[1])), false
}

var spacedDigits = regexp.MustCompile(`\d(` + number.AnySpace + `+)\d`)

// CutSpaced cuts a number at its first white space between two digits: first
// is what stands before it, and what follows starts at the byte after. ok is
// false when there is none.
func CutSpaced(raw string) (first string, after int, ok bool) {
	m := spacedDigits.FindStringSubmatchIndex(raw)
	if m == nil {
		return "", 0, false
	}
	return raw[:m[2]], m[3], true
}

// apart gives the numbers that the token t is: it ends at white space when
// what stands before that is a name, or when the whole can't be read as one
// number. afterName is as for isName.
func apart(s string, t token, afterName bool) []token {
	first, after, ok := CutSpaced(t.raw)
	if !ok {
		return []token{t}
	}
	head := t
	head.raw = first
	if _, one := number.Rewritten(t.raw); one {
		if name, _ := isName(s, head, afterName); !name {
			return []token{t}
		}
	}
	t.raw, t.start = t.raw[after:], t.start+after
	return append([]token{head}, apart(s, t, false)...)
}

// Quantities gives the quantities in s, but for the numbers that are names.
// One that may be a name is given, and marked.
func Quantities(s string, units []string) []Quantity {
	var out []Quantity
	afterName, open := false, false
	for _, whole := range tokens(s, false) {
		if whole.kind == aWord || whole.kind == aMark {
			continue
		}
		for _, t := range apart(s, whole, afterName) {
			name, mayName := isName(s, t, afterName)
			afterName = name
			if name || mayName {
				open = false
			}
			if name {
				continue
			}
			f := Figure{Raw: t.raw, At: t.start, Held: strings.HasPrefix(s[t.start+len(t.raw):], "?")}
			end := f.At + len(f.Raw)
			if f.Held {
				end++
			}
			var join []string
			if open {
				last := out[len(out)-1]
				join = connector.FindStringSubmatch(s[last.End:f.At])
			}
			start := f.At
			switch {
			case join != nil:
				f.Sign = signOf(join[2])
			default:
				if m := signBefore.FindStringSubmatchIndex(s[:f.At]); m != nil {
					f.Sign, start = signOf(s[m[2]:m[3]]), m[2]
				}
				out = append(out, Quantity{Start: start})
			}
			q := &out[len(out)-1]
			q.Figures = append(q.Figures, f)
			q.Size = q.Size || join != nil && strings.ContainsAny(join[1], "xX×")
			unit, n := unitAfter(s[end:], units)
			if m := spelledUnit.FindStringSubmatchIndex(s[f.At+len(f.Raw):]); m != nil {
				// The word is not taken for the unit's symbol.
				end = f.At + len(f.Raw)
				unit, n = strings.ToLower(s[end+m[2]:end+m[3]]), m[3]
				q.InWords = true
			}
			q.MayName = q.MayName || mayName
			q.Unit, q.End = unit, end+n
			open = unit == ""
		}
	}
	return out
}

func signOf(written string) string {
	switch written = strings.TrimSpace(written); written {
	case "", "+":
		return ""
	case "±":
		return "±"
	}
	return "-"
}

// MayGive reports whether the number raw, with the unit rawUnit, can be read
// as giving f with unit: whole, or cut at its white space, where only the last
// part has the unit.
func MayGive(raw, rawUnit string, f Figure, unit string) bool {
	if rawUnit == unit && SameFigure(f, Figure{Raw: raw}) {
		return true
	}
	first, after, ok := CutSpaced(raw)
	return ok && (MayGive(first, "", f, unit) || MayGive(raw[after:], rawUnit, f, unit))
}

// IsArea reports whether a unit is a squared or cubed length, such as mm2.
func IsArea(unit string) bool { return squared.MatchString(unit) }
