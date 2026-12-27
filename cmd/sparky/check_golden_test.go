package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/sparky/sparkytest"
)

// TestCheckGolden holds what sparky check prints, case by case. It runs in the
// board's folder, so no temporary path is printed.
func TestCheckGolden(t *testing.T) {
	// noFootprint is goodDrawing with U1 drawn without a footprint, which is a
	// warning.
	noFootprint := strings.Replace(goodDrawing, "Package_SO:TSSOP-14_4.4x5mm_P0.65mm", "", 1)
	// unselected gives R2's line a candidate and selects none.
	unselected := boardRecords()
	unselected["bom-line/"+pullLineID+".md"] = strings.Replace(unselected["bom-line/"+pullLineID+".md"],
		"candidates: []\n", "candidates:\n  - {id: c1, title: fits, part: "+bufferPartID+", status: candidate}\n", 1)
	cases := []struct {
		name, circuit, drawing string
		records                map[string]string // boardRecords() when nil
		// Set, the command gets --swap and this is the circuit last committed.
		committed string
		list      string // the list of matched pins; no file when ""
	}{
		{name: "clean", circuit: goodCircuit, drawing: goodDrawing},
		{name: "faults", circuit: "parts:\n  U1: " + bufferLineID + "\n  R2: " + pullLineID + "\n  C3: \"\"\n" +
			"nets:\n  SIGNAL: [U1.1A, R2.1]\n  OUT: [U1.3, U1.9Z]\nunconnected: [R2.1]\n"},
		// A named pin off its net, a pin that goes by number and a drawn pin
		// that no record lists, a part in only one of the two and a part with
		// another value.
		{
			name: "differs",
			circuit: "parts:\n  U1: " + bufferLineID + "\n  R2: {line: " + pullLineID + ", value: 10k}\n  R3: " + pullLineID + "\n" +
				"nets:\n  SIGNAL: [U1.1A, R2.1]\nunconnected: [U1.1Y, R2.2, R3.1]\n",
			drawing: netlist([]string{"U1", "R2=1k"}, netOf("R2.1", "U1.3"), netOf("U1.2"), netOf("R2.2", "U1.8")),
		},
		// The connections match and the records don't.
		{
			name: "records-differ", circuit: goodCircuit, records: unselected,
			drawing: strings.NewReplacer(">BUF1<", ">BUF2<", bufferSheet, "https://example.com/buf2.pdf").Replace(noFootprint),
		},
		{name: "records-warn", circuit: goodCircuit, drawing: noFootprint},
		{
			name: "swap-finished", circuit: goodCircuit, drawing: goodDrawing,
			records: swapRecords(), committed: oldCircuit, list: swapList,
		},
		// Another value and a pin that is no longer listed, and an old supply
		// pin that nothing replaces.
		{
			name: "swap-fails", circuit: goodCircuit, drawing: goodDrawing, records: swapRecords(), list: swapList,
			committed: strings.Replace(oldCircuit, "value: 4k7", "value: 1k", 1) +
				"  SUPPLY: [U1.VCC]\nunconnected: [R2.2]\n",
		},
		{
			name: "swap-drawing-differs", circuit: goodCircuit, records: swapRecords(), committed: oldCircuit, list: swapList,
			drawing: netlist([]string{"U1", "R2=1k"}, netOf("U1.2", "R2.1")),
		},
		{name: "swap-no-list", circuit: goodCircuit, drawing: goodDrawing, records: swapRecords(), committed: oldCircuit},
	}
	pkgDir, err := os.Getwd()
	require.NoError(t, err)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			records := c.records
			if records == nil {
				records = boardRecords()
			}
			w := newWorkspace(t, records)
			t.Chdir(newBoard(t, c.circuit))
			if c.drawing != "" {
				sparkytest.FakeKiCad(t, c.drawing)
			}
			args := []string{"check", "board.kicad_sch"}
			if c.committed != "" {
				sparkytest.FakeGit(t, c.committed)
				args = []string{"check", "--swap", "board.kicad_sch"}
			}
			if c.list != "" {
				require.NoError(t, os.WriteFile("board.swap.yaml", []byte(c.list), 0o644))
			}
			var sb strings.Builder
			goldenRun(t, &sb, args...)
			compareGolden(t, filepath.Join(pkgDir, "testdata", "check", c.name+".txt"), normalise(w, sb.String()))
		})
	}
}
