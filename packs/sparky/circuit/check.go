package circuit

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/words"
)

// The record types, fields, statuses, section and columns the check reads.
// This is the one place the package names them.
const (
	bomLineType     = "bom_line"
	partType        = "part"
	fieldCandidates = "candidates"
	fieldPart       = "part"
	statusSelected  = "selected"

	fieldTitle      = "title"
	fieldPartNumber = "part_number"
	fieldDatasheets = "datasheets"
	fieldURL        = "url"

	pinoutSection = "Package and pinout"
	pinColumn     = "Pin"
	nameColumn    = "Name"
	itemColumn    = "Item"
	valueColumn   = "Value"
)

// Report is what Check found in an intended circuit.
type Report struct {
	Circuit  Circuit
	Faults   []Fault    // Circuit.Faults and what the records don't bear out, in the order of their lines
	ByNumber []ByNumber // the parts whose pins aren't checked by name, in the file's order

	// What Check read in the records, kept for Compare, CompareRecords and, for
	// rows, CheckSwap.
	parts map[string]judged       // by reference, what the records say about each part
	rows  map[string][]pinRow     // by reference, the pins of each part whose pins go by name
	cells map[writtenPin][]string // the Pin cells of the rows that a pin written by name stands for
}

// writtenPin is a pin as the circuit writes it, wherever it stands.
type writtenPin struct{ part, name string }

// ByNumber is a part whose pins are written by number. That isn't a fault.
type ByNumber struct {
	Part string // the part's reference
	Why  string // why its pins aren't checked by name
}

// judged is what the records say about one part of the circuit.
type judged struct {
	line   *graph.Node // the part's BOM line, when it can be followed
	part   *graph.Node // the line's selected part; nil when none is selected
	byName bool
	pins   []pinRow // the selected part's pins, when byName
	why    string   // why they are written by number, when not byName
	faulty bool     // the part's own fault was reported, so its pins aren't judged
}

// Check checks each part's BOM line and then each pin against the records in
// g. broken holds the paths of the files with errors, as check.Result.Broken
// gives them. It reads no disk. It doesn't read the drawing: Compare and
// CompareRecords do.
func Check(c Circuit, g *graph.Graph, broken map[string]bool) Report {
	r := Report{
		Circuit: c, Faults: slices.Clone(c.Faults),
		rows: map[string][]pinRow{}, cells: map[writtenPin][]string{},
	}
	parts := map[string]judged{}
	for _, p := range c.Parts {
		j, fault := judgePart(p, g, broken)
		if fault != "" {
			r.fault(p.At, "%s", fault)
			j.faulty = true
		} else if !j.byName && !j.faulty {
			r.ByNumber = append(r.ByNumber, ByNumber{Part: p.Ref, Why: j.why})
		}
		parts[p.Ref] = j
		if j.byName {
			r.rows[p.Ref] = j.pins
		}
	}
	r.parts = parts
	r.checkPins(c, parts)
	slices.SortStableFunc(r.Faults, func(a, b Fault) int { return cmp.Compare(a.At, b.At) })
	return r
}

func (r *Report) fault(at int, format string, args ...any) {
	r.Faults = append(r.Faults, Fault{At: at, Text: fmt.Sprintf(format, args...)})
}

// judgePart follows a part to its BOM line and the line's selected part. The
// string is the part's fault, or "". A part whose BOM line Parse faulted, and
// from which none was read, is faulty with no second fault.
func judgePart(p Part, g *graph.Graph, broken map[string]bool) (judged, string) {
	needs := func(format string, args ...any) (judged, string) {
		return judged{}, fmt.Sprintf("%s needs a BOM line, and ", p.Ref) + fmt.Sprintf(format, args...)
	}
	if p.BOMLine == "" {
		if p.lineInWrongForm {
			return judged{faulty: true}, ""
		}
		return needs("it gives none; write the line's ID, such as `%s: bom_3k7m2q`", p.Ref)
	}
	line, err := g.Lookup(p.BOMLine)
	switch {
	case err != nil:
		return needs("`%s` isn't one: %s", p.BOMLine, err)
	case line.IsSubrecord():
		return needs("`%s` is %s inside %s", p.BOMLine, words.Article(line.Kind.Name), line.Record().ID)
	case line.Kind.Name != bomLineType:
		return needs("`%s` is %s record", p.BOMLine, words.Article(line.Kind.Name))
	}
	unfit := func(format string, args ...any) (judged, string) {
		return judged{}, p.Ref + ": " + fmt.Sprintf(format, args...)
	}
	if line.File.Record == nil || broken[line.File.Path] {
		return unfit("%s has errors; fix them first (see `mason validate`)", line.File.Path)
	}

	var selected []*graph.Node
	for _, cand := range line.Entries(fieldCandidates) {
		if cand.Status() == statusSelected {
			selected = append(selected, cand)
		}
	}
	if len(selected) == 0 {
		return judged{line: line, why: line.ID + " has no selected part"}, ""
	}
	if len(selected) > 1 {
		return unfit("%s has %d selected candidates; select one", line.ID, len(selected))
	}
	var part *graph.Node
	if links := selected[0].Links(fieldPart); len(links) > 0 {
		part = links[0].Target
	}
	if part == nil || part.IsSubrecord() || part.Kind.Name != partType {
		return unfit("the selected candidate of %s doesn't link to a part record", line.ID)
	}
	if part.File.Record == nil {
		return unfit("%s can't be read; fix it first (see `mason validate`)", part.File.Path)
	}
	pins, err := pinsOf(part)
	if err != nil {
		return unfit("%s", err)
	}
	if !numbered(pins) {
		return judged{line: line, part: part, why: fmt.Sprintf("the record of its selected part, %s, doesn't number them", part.ID)}, ""
	}
	return judged{line: line, part: part, byName: true, pins: pins}, ""
}

// place is where a pin was first given.
type place struct {
	where   string // "on net A" or "as unconnected"
	written string
	at      int
}

// checkPins judges the pins of every net and of unconnected, in that order,
// and faults a pin given in two places. When no part was read, which Parse has
// reported, a pin's part isn't faulted as missing.
func (r *Report) checkPins(c Circuit, parts map[string]judged) {
	seen := map[string]place{}
	check := func(pin Pin, where string) {
		written := pin.String()
		// What the pin means: until the records say otherwise, what is written.
		meant := []string{pin.Name}
		j, ok := parts[pin.Part]
		switch {
		case !ok:
			if len(c.Parts) > 0 {
				r.fault(pin.At, "%s: `%s` has no %s", written, keyParts, pin.Part)
			}
		case j.faulty:
		case j.byName:
			pins, cells, fault, _ := meaning(pin, j.pins, selectedRecord)
			if fault != "" {
				r.fault(pin.At, "%s", fault)
			} else {
				meant = pins
				r.cells[writtenPin{pin.Part, pin.Name}] = cells
			}
		case strings.IndexFunc(pin.Name, unicode.IsSpace) >= 0:
			r.fault(pin.At, "%s: %s's pins are written by the number KiCad gives them, which has no spaces", written, pin.Part)
		}

		var first *place
		for _, m := range meant {
			key := pin.Part + "." + m
			if before, ok := seen[key]; ok {
				if first == nil {
					first = &before
				}
				continue
			}
			seen[key] = place{where: where, written: written, at: pin.At}
		}
		if first != nil {
			as := ""
			if first.written != written {
				as = ", as " + first.written
			}
			r.fault(pin.At, "%s is given twice: %s (line %d%s) and again %s; a pin goes in one place",
				written, first.where, first.at, as, where)
		}
	}
	for _, n := range c.Nets {
		for _, pin := range n.Pins {
			check(pin, "on net "+n.Name)
		}
	}
	for _, pin := range c.Unconnected {
		check(pin, "as "+keyUnconnected)
	}
}
