package circuit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/words"
)

// pinRow is one row of a part's pin table, without enclosing backticks.
type pinRow struct{ pin, name string }

// pinsOf returns the rows of the part's pin table: the table with a Pin column
// in its pinout section, wherever it stands there. It is nil when there is
// none. A pin table with no Name column, or a second pin table, is an error.
func pinsOf(part *graph.Node) ([]pinRow, error) {
	var found []graph.Table
	for _, t := range part.Tables(pinoutSection) {
		if slices.Contains(t.Columns, pinColumn) {
			found = append(found, t)
		}
	}
	switch {
	case len(found) == 0:
		return nil, nil
	case len(found) > 1:
		return nil, fmt.Errorf("%s has %d tables with a `%s` column in \"%s\"; keep one", part.ID, len(found), pinColumn, pinoutSection)
	case !slices.Contains(found[0].Columns, nameColumn):
		return nil, fmt.Errorf("%s's pin table has no `%s` column", part.ID, nameColumn)
	}
	var rows []pinRow
	for _, row := range found[0].Rows {
		rows = append(rows, pinRow{pin: unquoted(found[0].Cell(row, pinColumn)), name: unquoted(found[0].Cell(row, nameColumn))})
	}
	return rows, nil
}

// unquoted takes the backticks off a cell that is wrapped in them.
func unquoted(cell string) string {
	if len(cell) > 1 && strings.HasPrefix(cell, "`") && strings.HasSuffix(cell, "`") {
		return strings.TrimSpace(cell[1 : len(cell)-1])
	}
	return cell
}

// numbered reports whether the record numbers its pins: a Pin cell is a
// number.
func numbered(pins []pinRow) bool {
	return slices.ContainsFunc(pins, func(p pinRow) bool { return isNumber(p.pin) })
}

// isNumber reports whether a Pin cell, or a pin as written, is a pin number:
// digits alone.
func isNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// withoutNote returns a name without its closing note in brackets, `1OE` for
// `1OE (overbar)`, and "" when it has none or is nothing but the note.
func withoutNote(name string) string {
	if !strings.HasSuffix(name, ")") {
		return ""
	}
	depth := 0
	for i := len(name) - 1; i >= 0; i-- {
		switch name[i] {
		case ')':
			depth++
		case '(':
			if depth--; depth == 0 {
				return strings.TrimSpace(name[:i])
			}
		}
	}
	return ""
}

// The record that a fault of meaning speaks of.
const (
	selectedRecord = "the selected part's record"
	oldRecord      = "the old part's record"
)

// meaning returns the pins that a pin written by name stands for, each once,
// and the Pin cells of the rows that give them, or the fault when the record
// bears out none. The fault calls the record whose, and plain reports that it
// says no more than that the record lacks the name. A pin is told apart by its Pin
// cell when that is a number. Any other cell, a label such as `SWD` or a dash,
// may stand on several pins, so it tells a pin apart only with its name.
func meaning(pin Pin, rows []pinRow, whose string) (pins, cells []string, fault string, plain bool) {
	full := pin.Name
	if !slices.ContainsFunc(rows, func(r pinRow) bool { return r.name == full }) {
		var names []string
		for _, r := range rows {
			if withoutNote(r.name) == pin.Name && !slices.Contains(names, r.name) {
				names = append(names, r.name)
			}
		}
		switch len(names) {
		case 1:
			full = names[0]
		case 0:
			fault, plain = noSuchName(pin, rows, whose)
			return nil, nil, fault, plain
		default:
			return nil, nil, fmt.Sprintf("%s can mean more than one pin; write %s", pin, words.OrList(names)), false
		}
	}
	for _, r := range rows {
		if r.name != full {
			continue
		}
		if !slices.Contains(cells, r.pin) {
			cells = append(cells, r.pin)
		}
		id := r.pin
		if !isNumber(id) {
			id += "\x00" + full // no cell or name holds a NUL
		}
		if !slices.Contains(pins, id) {
			pins = append(pins, id)
		}
	}
	return pins, cells, "", false
}

// noSuchName is the fault for a pin that no name in the record gives. A near
// name is never suggested: it would be another pin. A number that no Pin cell
// is exactly may still stand inside one, such as `4, 5`, which isn't read, so
// the fault doesn't say that the part has no such pin. The fault calls the
// record whose. plain reports that the name is neither a Pin cell nor a number,
// so the fault says only that the record lacks it.
func noSuchName(pin Pin, rows []pinRow, whose string) (fault string, plain bool) {
	var names []string
	isPin := false
	for _, r := range rows {
		if r.pin == pin.Name {
			isPin = true
			if r.name != "" {
				names = append(names, r.name)
			}
		}
	}
	switch {
	case len(names) > 0:
		return fmt.Sprintf("%s's pins are written by name, and %s is %s", pin.Part, pin.Name, words.OrList(names)), false
	case isPin:
		return fmt.Sprintf("%s's pins are written by name, and %s gives pin %s none", pin.Part, whose, pin.Name), false
	case isNumber(pin.Name):
		return fmt.Sprintf("%s's pins are written by name, and %s has no row for the number %s alone", pin.Part, whose, pin.Name), false
	}
	return fmt.Sprintf("%s: %s has no pin %s", pin.Part, whose, pin.Name), true
}
