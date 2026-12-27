package circuit_test

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/sparky/circuit"
	"github.com/andycondon/loremason/packs/sparky/sparkytest"
)

// The made-up records of the check's tests.
const (
	bufferPartID = "part_b1b1b1"
	otherPartID  = "part_c2c2c2"
	bufferLineID = "bom_b1b1b1"
	pullLineID   = "bom_r2r2r2"
	diodeLineID  = "bom_d3d3d3"
)

const pinHeader = "| Pin | Name | Function | Page | Read from |\n| --- | --- | --- | --- | --- |\n"

// pinTable writes a pin table from rows of {pin, name}.
func pinTable(rows ...[2]string) string {
	var b strings.Builder
	b.WriteString(pinHeader)
	for _, r := range rows {
		b.WriteString("| " + r[0] + " | " + r[1] + " | does something | 1 | text |\n")
	}
	return b.String()
}

// partRecord writes a part whose pinout section holds a table of values and
// then what follows.
func partRecord(id, pinout string) string {
	return "---\nid: " + id + "\ntitle: Part " + id + "\nmanufacturer: Acme\npart_number: " + id +
		"\nlifecycle: active\ndatasheets: []\ncreated: 2026-11-22\n---\n\n## Summary\n\nA part.\n\n## Package and pinout\n\n" +
		"| Item | Value | Page | Read from |\n| --- | --- | --- | --- |\n| Package | SOT-23 | 1 | text |\n\n" + pinout
}

// lineRecord writes a BOM line with candidates, each a YAML flow map.
func lineRecord(id string, candidates ...string) string {
	list := " []\n"
	if len(candidates) > 0 {
		list = "\n  - " + strings.Join(candidates, "\n  - ") + "\n"
	}
	return "---\nid: " + id + "\ntitle: A line\nstatus: decide\nquantity: 1\npart_of: []\nserves: []\ncandidates:" + list +
		"created: 2026-11-22\n---\n"
}

func candidate(id, part, status string) string {
	return "{id: " + id + ", title: fits, part: " + part + ", status: " + status + "}"
}

// buffer is the scenarios' background: the line "Buffer", whose selected part
// numbers its pins, and a resistor line with no part record. pinout replaces
// the buffer's pin table.
func buffer(t *testing.T, pinout string) *testws.Workspace {
	t.Helper()
	return testws.NewWith(t, sparkytest.Registry(t), map[string]string{
		"part/" + bufferPartID + ".md":     partRecord(bufferPartID, pinout),
		"bom-line/" + bufferLineID + ".md": lineRecord(bufferLineID, candidate("c1", bufferPartID, "selected")),
		"bom-line/" + pullLineID + ".md":   lineRecord(pullLineID),
	})
}

func bufferPins() string {
	return pinTable([2]string{"2", "1A"}, [2]string{"3", "1Y"})
}

// header puts U1 on the line "Buffer" and R2 on the resistor's, on lines 2 and 3.
const header = "parts:\n  U1: " + bufferLineID + "\n  R2: " + pullLineID + "\n"

// check checks the text of an intended circuit against the workspace.
func check(w *testws.Workspace, text string) circuit.Report {
	return circuit.Check(circuit.Parse([]byte(text)), w.Load(), nil)
}

// said returns the faults' texts, to compare in one go.
func said(r circuit.Report) []string {
	var out []string
	for _, f := range r.Faults {
		out = append(out, f.Text)
	}
	return out
}
