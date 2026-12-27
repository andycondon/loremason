// Package circuit is sparky's reading of a board's intended circuit: how the
// board is meant to be wired, kept in a YAML file beside its KiCad schematic.
// A person writes the file; Rewrite (edit.go) changes it and leaves the rest
// of it as that person wrote it, and Save (read.go) puts the result back.
//
// board.kicad_sch has its intended circuit in board.circuit.yaml (read.go):
//
//	parts:
//	  U1: bom_3k7m2q        # the part's line of the bill of materials
//	  R2:
//	    line: bom_9t4w6r
//	    value: 330          # optional
//	nets:
//	  SIGNAL: [U1.1A, R2.1] # pins that connect
//	unconnected:
//	  - U1.2A               # pins left unconnected on purpose
//
// A pin is <part>.<pin>, split at the first dot. A part gives its BOM line and
// never the part selected for it.
//
// The list of matched pins that a part swap comes with, board.swap.yaml beside
// the same schematic, is read here too (matches.go).
//
// Check holds the intended circuit against the records, Compare holds the
// drawing, a Drawing, against the intended circuit, and CompareRecords holds
// the drawing against the records of the parts chosen on the BOM lines. For a
// part swap, CheckSwap holds the intended circuit against the one from before,
// as the list of matched pins calls for (swap.go). Propose works out what
// accepting the drawing into the intended circuit would change (accept.go).
// Nothing here reads the drawing's file: package kicad does.
package circuit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/suggest"
	"github.com/andycondon/loremason/internal/words"
)

// The file's keys.
const (
	keyParts       = "parts"
	keyNets        = "nets"
	keyUnconnected = "unconnected"

	keyLine  = "line"
	keyValue = "value"
)

var (
	fileKeys = []string{keyParts, keyNets, keyUnconnected}
	partKeys = []string{keyLine, keyValue}
)

// Circuit is an intended circuit as its file writes it, in the file's order.
type Circuit struct {
	Path        string // the file's path; Read sets it
	Text        []byte // the text it was read from; Parse sets it
	Parts       []Part
	Nets        []Net
	Unconnected []Pin   // the pins meant to connect to nothing
	Faults      []Fault // what isn't in the file's form
}

// Part is one entry of parts.
type Part struct {
	Ref     string // the reference, such as U1
	BOMLine string // the BOM line it points to, as written; "" when none was read
	Value   string // as written; "" when it gives none
	At      int    // the file's line, from 1

	// lineInWrongForm marks a part whose BOM line was written in a way that
	// Parse faulted: not as one value, or under a key that looks like a slip
	// for line.
	lineInWrongForm bool
}

// Net is one entry of nets.
type Net struct {
	Name string
	Pins []Pin
	At   int // the file's line, from 1
}

// Pin is one pin of a net or of unconnected.
type Pin struct {
	Part string // the part's reference
	Name string // the pin as written after the dot
	At   int    // the file's line, from 1
}

// Fault is one thing wrong in an intended circuit or in a list of matched pins.
type Fault struct {
	At   int // the file's line, from 1; 0 when there is no file
	Text string
}

// Parse reads the text of an intended circuit. What isn't in the file's form
// goes in Faults, and the rest is still read, except that text that isn't a
// YAML mapping of plain values gives only the faults that say so. It doesn't
// ask whether a BOM line or a pin exists, and a part with no BOM line is no
// fault here.
func Parse(text []byte) Circuit {
	c := Circuit{Text: text}
	m, faults := readDocument(text)
	if len(faults) > 0 {
		c.Faults = faults
		return c
	}
	partsMisspelled := false
	for _, key := range m.Fields() {
		v, _ := m.Get(key)
		at := m.KeyLine(key)
		switch key {
		case keyParts:
			c.readParts(v, at)
		case keyNets:
			c.readNets(v, at)
		case keyUnconnected:
			c.Unconnected = c.readPins(v, at, "`"+keyUnconnected+"`")
		default:
			near := suggest.Near(key, fileKeys)
			partsMisspelled = partsMisspelled || near == keyParts
			c.fault(at, "`%s` isn't a key of this file, which has %s%s", key, words.OrList(fileKeys), suggest.Hint(near))
		}
	}
	if _, ok := m.Get(keyParts); !ok && !partsMisspelled {
		c.noParts(1)
	}
	return c
}

// readDocument reads a file that is one YAML mapping of plain values. Any
// faults say why it isn't, and then nothing in it is to be read.
func readDocument(text []byte) (record.Map, []Fault) {
	if at := secondDocument(text); at > 0 {
		return record.Map{}, []Fault{{At: at, Text: "a second YAML document starts here, and would not be read; remove this line and keep the file as one document"}}
	}
	m, data, errs := record.ParseDocument(text)
	var faults []Fault
	for _, e := range errs {
		msg := e.Msg
		if data == nil && m.Fields() == nil { // the text as a whole couldn't be read
			msg = "the file " + msg
		}
		faults = append(faults, Fault{At: e.Line, Text: msg})
	}
	return m, faults
}

// secondDocument returns the line of a `---` or `...` that has content both
// before and after it, or 0. The YAML reader stops there without a word.
func secondDocument(text []byte) int {
	content, marker := false, 0
	for i, line := range strings.Split(string(text), "\n") {
		line = strings.TrimRight(strings.TrimPrefix(line, "\ufeff"), " \t\r")
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(line, "%") {
			continue
		}
		first, rest, _ := strings.Cut(line, " ")
		if first == "---" || first == "..." {
			rest = strings.TrimLeft(rest, " \t")
			if content && marker == 0 {
				marker = i + 1
			}
			if rest == "" || strings.HasPrefix(rest, "#") {
				continue
			}
		}
		if marker > 0 {
			return marker
		}
		content = true
	}
	return 0
}

func (c *Circuit) fault(at int, format string, args ...any) {
	c.Faults = append(c.Faults, Fault{At: at, Text: fmt.Sprintf(format, args...)})
}

func (c *Circuit) noParts(at int) {
	c.fault(at, "the file lists no parts; under `%s:`, write each part's reference and its BOM line's ID, such as `U1: bom_3k7m2q`", keyParts)
}

// isNull reports whether a value was left empty.
func isNull(v record.Value) bool { return !v.IsList() && v.Plain() == nil }

func (c *Circuit) readParts(v record.Value, at int) {
	m, ok := v.Map()
	switch {
	case isNull(v) || ok && len(m.Fields()) == 0:
		c.noParts(at)
	case !ok:
		c.fault(at, "`%s` must be a map: write one `U1: bom_3k7m2q` line for each part, with no `-`", keyParts)
	}
	for _, ref := range m.Fields() {
		entry, _ := m.Get(ref)
		c.Parts = append(c.Parts, c.readPart(ref, entry, m.KeyLine(ref)))
	}
}

func (c *Circuit) readPart(ref string, v record.Value, at int) Part {
	p := Part{Ref: ref, At: at}
	m, ok := v.Map()
	if !ok {
		line, isText := v.Scalar()
		if !isText && !isNull(v) {
			c.fault(at, "%s: write its BOM line's ID, or `{%s: <ID>, %s: <value>}`", ref, keyLine, keyValue)
			p.lineInWrongForm = true
		}
		p.BOMLine = line
		return p
	}
	for _, key := range m.Fields() {
		field, _ := m.Get(key)
		text, isText := field.Scalar()
		switch {
		case !slices.Contains(partKeys, key):
			near := suggest.Near(key, partKeys)
			p.lineInWrongForm = p.lineInWrongForm || near == keyLine
			c.fault(m.KeyLine(key), "%s: `%s` isn't a key of a part, which has %s; the part selected for it is on its BOM line%s",
				ref, key, words.OrList(partKeys), suggest.Hint(near))
		case !isText && !isNull(field):
			p.lineInWrongForm = p.lineInWrongForm || key == keyLine
			c.fault(m.KeyLine(key), "%s: write `%s` as one value, not a list or a map", ref, key)
		case key == keyLine:
			p.BOMLine = text
		default:
			p.Value = text
		}
	}
	return p
}

func (c *Circuit) readNets(v record.Value, at int) {
	m, ok := v.Map()
	if !ok && !isNull(v) {
		c.fault(at, "`%s` must be a map: write one `<net>: [<part>.<pin>, …]` line for each net, with no `-`", keyNets)
	}
	for _, name := range m.Fields() {
		list, _ := m.Get(name)
		n := Net{Name: name, At: m.KeyLine(name)}
		if isNull(list) || list.IsList() && len(list.Items()) == 0 {
			c.fault(n.At, "net %s has no pins; write them as a list, such as `[U1.1A, R2.1]`", name)
		} else {
			n.Pins = c.readPins(list, n.At, "net "+name)
		}
		c.Nets = append(c.Nets, n)
	}
}

// readPins reads a list of pins. where names the list in a fault, and at is its
// line.
func (c *Circuit) readPins(v record.Value, at int, where string) []Pin {
	if !v.IsList() {
		if !isNull(v) {
			c.fault(at, "%s must be a list of pins, such as `[U1.1A, R2.1]`", where)
		}
		return nil
	}
	var pins []Pin
	for _, item := range v.Items() {
		text, ok := item.Scalar()
		if !ok {
			c.fault(item.Line(), "%s: write each pin as `<part>.<pin>`, such as `U1.1A`", where)
			continue
		}
		pin, ok := splitPin(text, item.Line())
		if !ok {
			c.fault(item.Line(), "%s: `%s` isn't a pin; write `<part>.<pin>`, such as `U1.1A`", where, text)
			continue
		}
		pins = append(pins, pin)
	}
	return pins
}

// String is the pin as the file writes it, <part>.<name>.
func (p Pin) String() string { return p.Part + "." + p.Name }

// splitPin reads <part>.<pin>, split at the first dot. It reports false when
// either side is blank.
func splitPin(text string, at int) (Pin, bool) {
	part, name, _ := strings.Cut(text, ".")
	if strings.TrimSpace(part) == "" || strings.TrimSpace(name) == "" {
		return Pin{}, false
	}
	return Pin{Part: part, Name: name, At: at}, true
}
