package circuit_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/packs/sparky/sparkytest"
)

// u1 checks pins of U1, on the line "Buffer", whose part has the pinout.
func u1(t *testing.T, pinout, pins string) []string {
	t.Helper()
	return said(check(buffer(t, pinout), "parts:\n  U1: "+bufferLineID+"\nunconnected: ["+pins+"]\n"))
}

func TestAPinNameMayBeWrittenWithoutItsNote(t *testing.T) {
	pinout := pinTable([2]string{"1", "`1OE (overbar)`"}, [2]string{"2", "3V3 (OUT)"}, [2]string{"3", "GND / AGND"}, [2]string{"4", "EN (A)"}, [2]string{"5", "EN (B)"})

	assert.Empty(t, u1(t, pinout, "U1.1OE, U1.3V3 (OUT), U1.GND / AGND, U1.EN (A)"))
	assert.Equal(t, []string{"U1.EN can mean more than one pin; write EN (A) or EN (B)"}, u1(t, pinout, "U1.EN"))
	assert.Equal(t, []string{"U1: the selected part's record has no pin GND"}, u1(t, pinout, "U1.GND"))
}

// An exact name wins over another pin's name without its note.
func TestAnExactPinNameWins(t *testing.T) {
	pinout := pinTable([2]string{"1", "CLK"}, [2]string{"2", "CLK (inverted)"})

	assert.Empty(t, u1(t, pinout, "U1.CLK, U1.CLK (inverted)"))
}

func TestANumberWithNoNameIsStillRefused(t *testing.T) {
	pinout := pinTable([2]string{"1", "A"}, [2]string{"2", ""})

	assert.Equal(t, []string{"U1's pins are written by name, and the selected part's record gives pin 2 none"}, u1(t, pinout, "U1.2"))
}

// A list or a range in a Pin cell isn't read, so the fault can't say that the
// part has no such pin.
func TestANumberInsideACellIsNotCalledMissing(t *testing.T) {
	pinout := pinTable([2]string{"1", "OUT"}, [2]string{"4, 5", "GND"}, [2]string{"6-8", "VCC"})

	assert.Equal(t, []string{
		"U1's pins are written by name, and the selected part's record has no row for the number 4 alone",
		"U1's pins are written by name, and the selected part's record has no row for the number 7 alone",
	}, u1(t, pinout, "U1.4, U1.7"))
}

func TestAPinTableThatCannotBeReadIsAFault(t *testing.T) {
	for _, tc := range []struct{ name, pinout, says string }{
		{"no Name column", "| Pin | Function |\n| --- | --- |\n| 1 | input |\n", "U1: " + bufferPartID + "'s pin table has no `Name` column"},
		{"two pin tables", bufferPins() + "\n" + bufferPins(), "U1: " + bufferPartID + " has 2 tables with a `Pin` column in \"Package and pinout\"; keep one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, []string{tc.says}, u1(t, tc.pinout, "U1.9Z"))
		})
	}
}

// A part made from the part template has a pin table that the check reads.
func TestThePartTemplateHasAPinTableTheCheckReads(t *testing.T) {
	w := buffer(t, bufferPins())
	typ, err := sparkytest.Registry(t).Find("part")
	require.NoError(t, err)
	made, err := graph.Create(w.Root, typ, "Test part", time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC), graph.CreateOptions{})
	require.NoError(t, err)
	rel := "part/" + made.ID + ".md"
	w.Edit(rel, pinHeader, pinTable([2]string{"1", "OUT"}))
	w.Edit("bom-line/"+bufferLineID+".md", bufferPartID, made.ID)

	r := check(w, "parts:\n  U1: "+bufferLineID+"\nunconnected: [U1.OUT]\n")

	assert.Empty(t, r.Faults)
	assert.Empty(t, r.ByNumber, "its pins are checked by name")
}
