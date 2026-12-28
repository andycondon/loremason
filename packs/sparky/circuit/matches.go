package circuit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/suggest"
	"github.com/andycondon/loremason/internal/words"
)

const swapExt = ".swap.yaml"

// The keys of the list's file.
const (
	keyOldPart = "old_part"
	keyPins    = "pins"
)

var matchesKeys = []string{keyOldPart, keyPins}

// Matches is a swap's list of matched pins as its file writes it:
//
//	old_part: part_b1b1b1   # what the swapped parts were before the swap
//	pins:                   # each new pin, and the old pin it replaces
//	  U3.Y: U1.2Y
//	  U2.VCC: U1.VCC
//	  U3.VCC: U1.VCC
type Matches struct {
	Path    string  // the file's path; ReadMatches sets it
	OldPart string  // as written; "" when none was read
	Pins    []Match // in the file's order
	Faults  []Fault // what isn't in the file's form, or that there is no file
}

// Match is one entry of pins: a new pin and the old pin it replaces.
type Match struct{ New, Old Pin }

// ParseMatches reads the text of a list of matched pins. What isn't in the
// file's form goes in Faults, and the rest is still read, except that text that
// isn't a YAML mapping of plain values gives only the faults that say so. It
// doesn't ask whether a part or a pin exists.
func ParseMatches(text []byte) Matches {
	var l Matches
	m, faults := readDocument(text)
	if len(faults) > 0 {
		l.Faults = faults
		return l
	}
	misspelled := map[string]bool{}
	for _, key := range m.Fields() {
		v, _ := m.Get(key)
		at := m.KeyLine(key)
		switch key {
		case keyOldPart:
			l.readOldPart(v, at)
		case keyPins:
			l.readMatches(v, at)
		default:
			near := suggest.Near(key, matchesKeys)
			misspelled[near] = true
			l.fault(at, "`%s` isn't a key of this file, which has %s%s", key, words.OrList(matchesKeys), suggest.Hint(near))
		}
	}
	if _, ok := m.Get(keyOldPart); !ok && !misspelled[keyOldPart] {
		l.noOldPart(1)
	}
	if _, ok := m.Get(keyPins); !ok && !misspelled[keyPins] {
		l.noPins(1)
	}
	return l
}

// ReadMatches reads the list of matched pins beside a schematic:
// board.kicad_sch has it in board.swap.yaml. When there is no such file, the
// list has one fault, at line 0, that says so. An error means the path isn't a
// schematic's or the file is unreadable. The schematic itself isn't looked for.
func ReadMatches(schematic string) (Matches, error) {
	path, err := beside(schematic, swapExt)
	if err != nil {
		return Matches{}, err
	}
	text, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		l := Matches{Path: path}
		l.fault(0, "a swap needs a list of matched pins; looked for it at %s", path)
		return l, nil
	case err != nil:
		return Matches{}, err
	}
	l := ParseMatches(text)
	l.Path = path
	return l, nil
}

func (l *Matches) fault(at int, format string, args ...any) {
	l.Faults = append(l.Faults, Fault{At: at, Text: fmt.Sprintf(format, args...)})
}

func (l *Matches) noOldPart(at int) {
	l.fault(at, "write `%s` as the ID of the part that the swapped parts were before the swap, such as `%s: part_b1b1b1`", keyOldPart, keyOldPart)
}

func (l *Matches) noPins(at int) {
	l.fault(at, "`%s` must be a map: under it, write one `U3.Y: U1.2Y` line for each new pin, with no `-`", keyPins)
}

func (l *Matches) readOldPart(v record.Value, at int) {
	text, ok := v.Scalar()
	if !ok || strings.TrimSpace(text) == "" {
		l.noOldPart(at)
		return
	}
	l.OldPart = text
}

func (l *Matches) readMatches(v record.Value, at int) {
	m, ok := v.Map()
	if !ok || len(m.Fields()) == 0 {
		l.noPins(at)
		return
	}
	for _, key := range m.Fields() {
		old, _ := m.Get(key)
		l.readMatch(key, old, m.KeyLine(key))
	}
}

// readMatch reads one entry of pins, whose new pin is key.
func (l *Matches) readMatch(key string, v record.Value, at int) {
	newPin, ok := splitPin(key, at)
	if !ok {
		l.fault(at, "`%s` isn't a pin; write each new pin as `<part>.<pin>`, such as `U3.Y`", key)
		return
	}
	if v.IsList() {
		l.fault(at, "%s: write one old pin, not a list, since each new pin replaces one old pin", key)
		return
	}
	text, ok := v.Scalar()
	if !ok {
		l.fault(at, "%s: write the old pin it replaces as `<part>.<pin>`, such as `U1.2Y`", key)
		return
	}
	oldPin, ok := splitPin(text, at)
	if !ok {
		l.fault(at, "%s: `%s` isn't a pin; write the old pin it replaces as `<part>.<pin>`, such as `U1.2Y`", key, text)
		return
	}
	l.Pins = append(l.Pins, Match{New: newPin, Old: oldPin})
}
