package circuit_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/sparky/circuit"
)

// match is an entry of pins written on the line at.
func match(newPart, newName, oldPart, oldName string, at int) circuit.Match {
	return circuit.Match{
		New: circuit.Pin{Part: newPart, Name: newName, At: at},
		Old: circuit.Pin{Part: oldPart, Name: oldName, At: at},
	}
}

func TestParseMatchesReadsTheListInItsOrder(t *testing.T) {
	l := circuit.ParseMatches([]byte(`---
old_part: part_b1b1b1   # what the swapped parts were before the swap
pins:
  U3.Y: U1.2Y
  U2.VCC: U1.VCC
  U3.VCC: U1.VCC
  U2.OE (overbar): U1.1OE (overbar)
  A1.GND.2: A0.GND / AGND
`))

	assert.Empty(t, l.Faults)
	assert.Equal(t, "part_b1b1b1", l.OldPart)
	assert.Equal(t, []circuit.Match{
		match("U3", "Y", "U1", "2Y", 4),
		match("U2", "VCC", "U1", "VCC", 5),
		match("U3", "VCC", "U1", "VCC", 6),
		match("U2", "OE (overbar)", "U1", "1OE (overbar)", 7),
		match("A1", "GND.2", "A0", "GND / AGND", 8),
	}, l.Pins)
}

func TestParseMatchesFaults(t *testing.T) {
	const part = "old_part: part_b1b1b1\n"
	const pins = "pins: {U3.Y: U1.2Y}\n"
	for _, tc := range []struct {
		name, text string
		at         int
		says       string
		read       int // the entries still read
	}{
		{"not YAML", "pins:\n  U3.Y: [\n", 2, "the file isn't valid YAML", 0},
		{"not a map", "- U3.Y\n", 1, "the file must be a list of `field: value` lines", 0},
		{"a second document", part + pins + "---\npins: {}\n", 3, "a second YAML document", 0},
		{"a key twice", part + "pins:\n  U3.Y: U1.2Y\n  U3.Y: U1.1Y\n", 4, "`U3.Y` appears twice", 0},
		{"an unknown key", part + pins + "note: x\n", 3, "`note` isn't a key of this file, which has old_part or pins", 1},
		{"old_part misspelled", "old_prat: part_b1b1b1\n" + pins, 1, "did you mean `old_part`?", 1},
		{"pins misspelled", part + "pin: {U3.Y: U1.2Y}\n", 2, "did you mean `pins`?", 0},
		{"no old_part", pins, 1, "write `old_part`", 1},
		{"an empty old_part", "old_part:\n" + pins, 1, "write `old_part`", 1},
		{"a blank old_part", "old_part: ''\n" + pins, 1, "write `old_part`", 1},
		{"old_part as a list", pins + "old_part: [part_b1b1b1]\n", 2, "write `old_part`", 1},
		{"no pins", part, 1, "`pins` must be a map", 0},
		{"pins left empty", part + "pins:\n", 2, "`pins` must be a map", 0},
		{"an empty map of pins", part + "pins: {}\n", 2, "`pins` must be a map", 0},
		{"pins as a list", part + "pins:\n  - U3.Y: U1.2Y\n", 2, "`pins` must be a map", 0},
		{"a new pin with no dot", part + "pins:\n  U3: U1.2Y\n  U2.Y: U1.1Y\n", 3, "`U3` isn't a pin", 1},
		{"an old pin with no dot", part + "pins:\n  U3.Y: U1\n  U2.Y: U1.1Y\n", 3, "U3.Y: `U1` isn't a pin", 1},
		{"an old pin left empty", part + "pins:\n  U3.Y:\n", 3, "U3.Y: write the old pin it replaces", 0},
		{"an old pin as a map", part + "pins:\n  U3.Y: {U1: 2Y}\n", 3, "U3.Y: write the old pin it replaces", 0},
		{"a list of old pins", part + "pins:\n  U3.Y: [U1.1Y, U1.2Y]\n", 3, "each new pin replaces one old pin", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := circuit.ParseMatches([]byte(tc.text))

			require.Len(t, l.Faults, 1)
			assert.Equal(t, tc.at, l.Faults[0].At)
			assert.Contains(t, l.Faults[0].Text, tc.says)
			assert.Len(t, l.Pins, tc.read)
		})
	}
}

func TestReadMatchesTakesTheListBesideTheSchematic(t *testing.T) {
	dir := write(t, map[string]string{
		"lamp.swap.yaml": "old_part: part_c2c2c2\npins: {U3.Y: U1.2Y}\n",
		"fan.swap.yaml":  "old_part: part_b1b1b1\npins: {U2.Y: U1.1Y}\n",
	})

	l, err := circuit.ReadMatches(filepath.Join(dir, "fan.kicad_sch"))

	require.NoError(t, err)
	assert.Empty(t, l.Faults)
	assert.Equal(t, filepath.Join(dir, "fan.swap.yaml"), l.Path)
	assert.Equal(t, "part_b1b1b1", l.OldPart)
	assert.Equal(t, []circuit.Match{match("U2", "Y", "U1", "1Y", 2)}, l.Pins)
}

func TestReadMatchesSaysASwapNeedsAList(t *testing.T) {
	dir := write(t, nil)
	path := filepath.Join(dir, "lamp.swap.yaml")

	l, err := circuit.ReadMatches(filepath.Join(dir, "lamp.kicad_sch"))

	require.NoError(t, err)
	assert.Equal(t, path, l.Path)
	require.Len(t, l.Faults, 1)
	assert.Zero(t, l.Faults[0].At)
	assert.Contains(t, l.Faults[0].Text, "a swap needs a list of matched pins")
	assert.Contains(t, l.Faults[0].Text, path)
}

func TestReadMatchesGivesAnErrorForWhatItCannotRead(t *testing.T) {
	dir := write(t, nil)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "lamp.swap.yaml"), 0o700))

	_, err := circuit.ReadMatches(filepath.Join(dir, "lamp.kicad_sch"))
	require.Error(t, err)

	_, err = circuit.ReadMatches(filepath.Join(dir, "lamp.kicad_pcb"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "give the board's .kicad_sch file")
}
