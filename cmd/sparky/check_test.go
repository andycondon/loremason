package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/sparky/sparkytest"
)

// These tests only prove the command is wired to the check, the reading of the
// drawing, the two comparisons and their printing. The rules are proved in
// package circuit.

const (
	bufferSheet = "https://example.com/buf1.pdf"
	sheetID     = "art_a1a1a1"

	bufferPartID = "part_b1b1b1"
	bufferLineID = "bom_b1b1b1"
	pullLineID   = "bom_r2r2r2"
)

// boardRecords has the BOM line of a buffer, whose selected part's record
// numbers its pins and names its package and datasheet, and the line of a
// resistor with nothing selected.
func boardRecords() map[string]string {
	line := func(id, candidates string) string {
		return "---\nid: " + id + "\ntitle: A line\nstatus: decide\nquantity: 1\npart_of: []\nserves: []\ncandidates:" + candidates +
			"created: 2026-11-22\n---\n"
	}
	return map[string]string{
		"part/" + bufferPartID + ".md": "---\nid: " + bufferPartID + "\ntitle: Buffer\nmanufacturer: Acme\npart_number: BUF1\n" +
			"lifecycle: active\ndatasheets: [" + sheetID + "]\ncreated: 2026-11-22\n---\n\n## Summary\n\nA buffer.\n\n## Package and pinout\n\n" +
			"| Pin | Name | Function | Page | Read from |\n| --- | --- | --- | --- | --- |\n" +
			"| 2 | 1A | input | 1 | text |\n| 3 | 1Y | output | 1 | text |\n\n" +
			"| Item | Value | Page | Read from |\n| --- | --- | --- | --- |\n| Package | TSSOP-14 | 1 | text |\n",
		"artifact/" + sheetID + ".md": "---\nid: " + sheetID + "\ntitle: BUF1 datasheet\nkind: page\nurl: " + bufferSheet +
			"\ncreated: 2026-11-22\n---\n",
		"bom-line/" + bufferLineID + ".md": line(bufferLineID, "\n  - {id: c1, title: fits, part: "+bufferPartID+", status: selected}\n"),
		"bom-line/" + pullLineID + ".md":   line(pullLineID, " []\n"),
	}
}

const goodCircuit = "parts:\n  U1: " + bufferLineID + "\n  R2: {line: " + pullLineID + ", value: 4k7}\nnets:\n  SIGNAL: [U1.1A, R2.1]\n"

const oldPartID = "part_o1o1o1"

// swapRecords is boardRecords after U1's part was swapped: its line still has
// the old part, which calls its pins otherwise, as a candidate not selected.
func swapRecords() map[string]string {
	records := boardRecords()
	line := "bom-line/" + bufferLineID + ".md"
	records[line] = strings.Replace(records[line], "status: selected}\n",
		"status: selected}\n  - {id: c2, title: before, part: "+oldPartID+", status: candidate}\n", 1)
	records["part/"+oldPartID+".md"] = "---\nid: " + oldPartID + "\ntitle: Old buffer\nmanufacturer: Acme\npart_number: OLD1\n" +
		"lifecycle: active\ndatasheets: [" + sheetID + "]\ncreated: 2026-11-22\n---\n\n## Summary\n\nA buffer.\n\n## Package and pinout\n\n" +
		"| Pin | Name | Function | Page | Read from |\n| --- | --- | --- | --- | --- |\n" +
		"| 2 | A | input | 1 | text |\n| 3 | Y | output | 1 | text |\n| 14 | VCC | supply | 1 | text |\n"
	return records
}

// oldCircuit is goodCircuit as it was before the swap, and swapList matches
// its pins with goodCircuit's.
const (
	oldCircuit = "parts:\n  U1: " + bufferLineID + "\n  R2: {line: " + pullLineID + ", value: 4k7}\nnets:\n  SIGNAL: [U1.A, R2.1]\n"
	swapList   = "old_part: " + oldPartID + "\npins:\n  U1.1A: U1.A\n"
)

// drawnBuffer is what KiCad writes of U1 when it is drawn as its record says.
const drawnBuffer = `<footprint>Package_SO:TSSOP-14_4.4x5mm_P0.65mm</footprint>` +
	`<datasheet>` + bufferSheet + `</datasheet><fields><field name="MPN">BUF1</field></fields>`

// netlist is what KiCad writes for a drawing with the parts of refs and the
// given nets, each net as netOf gives it. U1 is drawn as drawnBuffer has it,
// and the other parts with nothing but their reference. A ref written as
// <ref>=<value> gives the part that value.
func netlist(refs []string, nets ...string) string {
	var comps strings.Builder
	for _, ref := range refs {
		ref, value, _ := strings.Cut(ref, "=")
		fields := ""
		if ref == "U1" {
			fields = drawnBuffer
		}
		if value != "" {
			fields += "<value>" + value + "</value>"
		}
		comps.WriteString(`<comp ref="` + ref + `">` + fields + `</comp>`)
	}
	return `<export version="E"><components>` + comps.String() + `</components><nets>` + strings.Join(nets, "") + `</nets></export>`
}

// netOf is one net of a netlist, with its pins as <part>.<number>.
func netOf(pins ...string) string {
	var nodes strings.Builder
	for _, p := range pins {
		ref, number, _ := strings.Cut(p, ".")
		nodes.WriteString(`<node ref="` + ref + `" pin="` + number + `"/>`)
	}
	return "<net>" + nodes.String() + "</net>"
}

// goodDrawing draws goodCircuit, with R2's value written another way.
var goodDrawing = netlist([]string{"U1", "R2=4.7k"}, netOf("U1.2", "R2.1"))

// newBoard makes a folder, outside any workspace, with a schematic and, unless
// text is "", its intended circuit.
func newBoard(t *testing.T, text string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"board.kicad_sch": "(kicad_sch)\n"}
	if text != "" {
		files["board.circuit.yaml"] = text
	}
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	return dir
}

func TestCheckReadsTheCircuitBesideTheSchematic(t *testing.T) {
	newWorkspace(t, boardRecords())
	sparkytest.FakeKiCad(t, goodDrawing)
	dir := newBoard(t, goodCircuit)

	code, out, errOut := sparky("check", filepath.Join(dir, "board.kicad_sch"))

	read := "intended circuit  " + filepath.Join(dir, "board.circuit.yaml") + "\n"
	assert.Equal(t, 0, code, "exit code")
	assert.True(t, strings.HasPrefix(out, read), "stdout starts with the circuit it read, got %q", out)
	assert.Contains(t, out, "result: the drawing has the same parts and connects the same pins", "stdout result")
	assert.Empty(t, errOut, "stderr")
}

func TestCheckWithoutKiCadSaysThatItNeedsIt(t *testing.T) {
	newWorkspace(t, boardRecords())
	dir := newBoard(t, goodCircuit)
	t.Setenv("PATH", t.TempDir())

	code, out, errOut := sparky("check", filepath.Join(dir, "board.kicad_sch"))

	assert.Equal(t, 1, code, "exit code")
	assert.Empty(t, out, "stdout")
	assert.Contains(t, errOut, "kicad-cli", "stderr names the program")
}

func TestCheckReportsAFaultyCircuitWithoutKiCad(t *testing.T) {
	newWorkspace(t, boardRecords())
	dir := newBoard(t, goodCircuit+"unconnected: [R2.1]\n")
	t.Setenv("PATH", t.TempDir())

	code, out, errOut := sparky("check", filepath.Join(dir, "board.kicad_sch"))

	assert.Equal(t, 1, code, "exit code")
	assert.Contains(t, out, "result: 1 fault in the intended circuit", "stdout result")
	assert.Empty(t, errOut, "stderr")
}

func TestCheckSwapComparesWithTheCommittedCircuit(t *testing.T) {
	newWorkspace(t, swapRecords())
	sparkytest.FakeKiCad(t, goodDrawing)
	sparkytest.FakeGit(t, oldCircuit)
	dir := newBoard(t, goodCircuit)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "board.swap.yaml"), []byte(swapList), 0o644))

	code, out, errOut := sparky("check", "--swap", filepath.Join(dir, "board.kicad_sch"))

	assert.Equal(t, 0, code, "exit code")
	assert.Contains(t, out, "U1.1A replaces U1.A\n", "stdout match")
	assert.True(t, strings.HasSuffix(out, "\nswap result: the swap is finished\n"), "stdout ends with the swap's result, got %q", out)
	assert.Empty(t, errOut, "stderr")
}

func TestCheckSwapNeedsTheCircuitCommitted(t *testing.T) {
	newWorkspace(t, swapRecords())
	sparkytest.FakeKiCad(t, goodDrawing)
	sparkytest.FakeGit(t, "")
	dir := newBoard(t, goodCircuit)

	code, out, errOut := sparky("check", "--swap", filepath.Join(dir, "board.kicad_sch"))

	assert.Equal(t, 1, code, "exit code")
	assert.Empty(t, out, "stdout")
	assert.Contains(t, errOut, "a swap is checked against the last committed intended circuit", "stderr says which circuit is needed")
	assert.Contains(t, errOut, "isn't committed", "stderr says why there is none")
}

func TestCheckSaysWhereItLookedForTheCircuit(t *testing.T) {
	newWorkspace(t, boardRecords())
	dir := newBoard(t, "")

	code, out, errOut := sparky("check", filepath.Join(dir, "board.kicad_sch"))

	assert.Equal(t, 1, code, "exit code")
	assert.Empty(t, out, "stdout")
	assert.Contains(t, errOut, filepath.Join(dir, "board.circuit.yaml"), "stderr names where it looked")
}

func TestCheckWithNoWorkspaceSaysWhatToDo(t *testing.T) {
	t.Setenv("LOREMASON_WORKSPACE", "")
	t.Chdir(newBoard(t, goodCircuit))

	code, out, errOut := sparky("check", "board.kicad_sch")

	assert.Equal(t, 1, code, "exit code")
	assert.Empty(t, out, "stdout")
	assert.True(t, strings.HasPrefix(errOut, "sparky: no workspace here"), "stderr starts with the no-workspace error, got %q", errOut)
	assert.True(t, strings.HasSuffix(errOut, "; run sparky inside the workspace, or set LOREMASON_WORKSPACE to its folder\n"),
		"stderr ends with what to do, got %q", errOut)
}
