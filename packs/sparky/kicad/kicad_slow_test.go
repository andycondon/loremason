//go:build slow

package kicad_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/sparky/circuit"
	"github.com/andycondon/loremason/packs/sparky/kicad"
)

// readReal reads the schematic text with the real kicad-cli.
func readReal(t *testing.T, text string) circuit.Drawing {
	t.Helper()
	path := filepath.Join(t.TempDir(), "board.kicad_sch")
	require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
	d, err := kicad.Read(context.Background(), path)
	require.NoError(t, err)
	return d
}

func TestReadLeavesTheSchematicAsItWas(t *testing.T) {
	if _, err := exec.LookPath("kicad-cli"); err != nil {
		t.Skip("kicad-cli isn't installed")
	}
	t.Parallel()
	before, err := os.ReadFile(filepath.Join("testdata", "board.kicad_sch"))
	require.NoError(t, err)
	dir := t.TempDir()
	path := filepath.Join(dir, "board.kicad_sch")
	require.NoError(t, os.WriteFile(path, before, 0o644))

	_, err = kicad.Read(context.Background(), path)

	require.NoError(t, err)
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before, after)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "board.kicad_sch", entries[0].Name())
}

// testdata/board.kicad_sch is a made-up header J1 and two resistors. J1 has a
// footprint, a datasheet link and an MPN; R1 has the same three properties
// with the value `~`, which KiCad writes for nothing; R2 has none. R2.1 joins
// R1.2 by the label MID, and pin 3 of J1 is left open.
func TestHowItIsDrawnDoesNotMatter(t *testing.T) {
	if _, err := exec.LookPath("kicad-cli"); err != nil {
		t.Skip("kicad-cli isn't installed")
	}
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "board.kicad_sch"))
	require.NoError(t, err)
	board := string(data)
	want := circuit.Drawing{
		Parts: []circuit.DrawnPart{
			{Ref: "J1", PartNumber: "MADE-HDR-0003", Footprint: "Connector:Header_1x03", Datasheet: "https://example.com/datasheets/header-1x03.pdf", Value: "Header"},
			{Ref: "R1", Value: "1k"},
			{Ref: "R2", Value: "2k"},
		},
		Nets: [][]circuit.DrawnPin{
			{pin("J1", "1"), pin("R1", "1")},
			{pin("J1", "2"), pin("R2", "2")},
			{pin("J1", "3")},
			{pin("R1", "2"), pin("R2", "1")},
		},
	}
	assert.Equal(t, want, readReal(t, board))

	for name, edits := range map[string][]string{
		// R2 moves along, and its wires reach to it.
		"moving a part":    {"101.6", "114.3"},
		"rerouting a wire": {"63.5 73.66", "68.58 73.66", "63.5 58.42", "68.58 58.42"},
		// The net takes its name from the label.
		"renaming a net and its label": {`"MID"`, `"SENSE"`},
		"rewriting a note":             {"A made-up board for tests", "Checked twice"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for i := 0; i < len(edits); i += 2 {
				require.Contains(t, board, edits[i], "the edit has something to change")
			}
			changed := strings.NewReplacer(edits...).Replace(board)
			require.NotEqual(t, board, changed)
			assert.Equal(t, want, readReal(t, changed))
		})
	}
}

// KiCad's netlist has one part for two of the same reference, and only its
// warning says so. This proves that its real wording is recognised.
func TestTwoPartsOfOneReferenceFail(t *testing.T) {
	if _, err := exec.LookPath("kicad-cli"); err != nil {
		t.Skip("kicad-cli isn't installed")
	}
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "board.kicad_sch"))
	require.NoError(t, err)
	board := string(data)
	// R2 is called R1 too, as its property and in the sheet's instance.
	changed := strings.NewReplacer(
		`"Reference" "R2"`, `"Reference" "R1"`,
		`(reference "R2")`, `(reference "R1")`,
	).Replace(board)
	require.NotEqual(t, board, changed)
	require.NotContains(t, changed, `"R2"`)

	path := filepath.Join(t.TempDir(), "board.kicad_sch")
	require.NoError(t, os.WriteFile(path, []byte(changed), 0o644))
	d, err := kicad.Read(context.Background(), path)
	require.Error(t, err)
	assert.Zero(t, d)
	assert.ErrorContains(t, err, "share a reference or have none")
	assert.ErrorContains(t, err, "schematic has annotation errors")
}
