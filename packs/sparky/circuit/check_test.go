package circuit_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/sparky/circuit"
)

func TestTheIntendedCircuitAgreesWithTheRecords(t *testing.T) {
	r := check(buffer(t, bufferPins()), header+"nets:\n  SIGNAL: [U1.1A, R2.1]\n")

	assert.Empty(t, r.Faults)
	assert.Equal(t, []circuit.ByNumber{{Part: "R2", Why: pullLineID + " has no selected part"}}, r.ByNumber)
	assert.Len(t, r.Circuit.Parts, 2)
}

func TestEachPartPointsToItsBOMLine(t *testing.T) {
	for _, tc := range []struct{ name, target, says string }{
		{"nothing", `""`, "it gives none"},
		{"the part record of the buffer", bufferPartID, "`" + bufferPartID + "` is a part record"},
		{"a BOM line that the workspace hasn't got", "bom_999999", "no record is called `bom_999999`"},
		{"a candidate inside a line", bufferLineID + "/c1", "is a candidate inside " + bufferLineID},
		{"not a reference", `"two words"`, "isn't one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := check(buffer(t, bufferPins()), "parts:\n  U1: "+tc.target+"\nunconnected: [U1.9Z]\n")

			require.Len(t, r.Faults, 1, "its pins aren't judged")
			assert.Contains(t, r.Faults[0].Text, "U1 needs a BOM line")
			assert.Contains(t, r.Faults[0].Text, tc.says)
			assert.Equal(t, 2, r.Faults[0].At)
			assert.Empty(t, r.ByNumber)
		})
	}
}

func TestALineThatCannotBeFollowedIsAFault(t *testing.T) {
	const linePath = "bom-line/" + bufferLineID + ".md"
	for _, tc := range []struct{ name, line, says string }{
		{"two selected candidates", lineRecord(bufferLineID, candidate("c1", bufferPartID, "selected"), candidate("c2", bufferPartID, "selected")), "has 2 selected candidates"},
		{"a selected part that isn't there", lineRecord(bufferLineID, candidate("c1", "part_999999", "selected")), "doesn't link to a part record"},
		{"a selected link to another record", lineRecord(bufferLineID, candidate("c1", pullLineID, "selected")), "doesn't link to a part record"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := buffer(t, bufferPins())
			w.Write(linePath, tc.line)

			r := check(w, header+"unconnected: [U1.9Z]\n")

			require.Len(t, r.Faults, 1)
			assert.Contains(t, r.Faults[0].Text, "U1: ")
			assert.Contains(t, r.Faults[0].Text, tc.says)
		})
	}

	t.Run("a broken file", func(t *testing.T) {
		w := buffer(t, bufferPins())
		c := circuit.Parse([]byte(header + "unconnected: [U1.9Z]\n"))

		r := circuit.Check(c, w.Load(), map[string]bool{"graph/" + linePath: true})

		assert.Equal(t, []string{"U1: graph/" + linePath + " has errors; fix them first (see `mason validate`)"}, said(r))
	})
}

func TestAPinIsWrittenTheWayItsRecordCallsFor(t *testing.T) {
	for _, tc := range []struct{ pin, says string }{
		{"U1.1Y", ""},
		{"R2.1", ""},
		{"U1.9Z", "the selected part's record has no pin 9Z"},
		{"U1.3", "U1's pins are written by name, and 3 is 1Y"},
		{"U1.1a", "the selected part's record has no pin 1a"},
		{"R2.A1", ""},
		{"R2.MP", ""},
		{"R2.pin one", "which has no spaces"},
	} {
		t.Run(tc.pin, func(t *testing.T) {
			r := check(buffer(t, bufferPins()), header+"unconnected: ["+tc.pin+"]\n")

			if tc.says == "" {
				assert.Empty(t, r.Faults)
				return
			}
			require.Len(t, r.Faults, 1)
			assert.Contains(t, r.Faults[0].Text, tc.says)
			assert.Equal(t, 4, r.Faults[0].At)
		})
	}
}

func TestSelectingAnotherPartShowsWhichPinsNoLongerFit(t *testing.T) {
	w := buffer(t, bufferPins())
	w.Write("part/"+otherPartID+".md", partRecord(otherPartID, pinTable([2]string{"1", "A"})))
	text := header + "unconnected: [U1.1A]\n"
	require.Empty(t, check(w, text).Faults)

	w.Edit("bom-line/"+bufferLineID+".md", "status: selected}", "status: set_aside}\n  - "+candidate("c2", otherPartID, "selected"))

	assert.Equal(t, []string{"U1: the selected part's record has no pin 1A"}, said(check(w, text)))
}

func TestALineWithNoSelectedPartHasItsPinsByNumber(t *testing.T) {
	w := buffer(t, bufferPins())
	w.Write("bom-line/"+diodeLineID+".md", lineRecord(diodeLineID, candidate("c1", bufferPartID, "candidate")))

	r := check(w, "parts:\n  D1: "+diodeLineID+"\nunconnected: [D1.1]\n")

	assert.Empty(t, r.Faults)
	assert.Equal(t, []circuit.ByNumber{{Part: "D1", Why: diodeLineID + " has no selected part"}}, r.ByNumber)
}

func TestAPartWhoseRecordNumbersNoPinsHasThemByNumber(t *testing.T) {
	for name, pinout := range map[string]string{
		"no pin table":      "",
		"terminals by name": pinTable([2]string{"center pin", "positive"}, [2]string{"sleeve", "negative"}),
	} {
		t.Run(name, func(t *testing.T) {
			r := check(buffer(t, pinout), "parts:\n  U1: "+bufferLineID+"\nunconnected: [U1.1, U1.2]\n")

			assert.Empty(t, r.Faults)
			assert.Equal(t, []circuit.ByNumber{{Part: "U1", Why: "the record of its selected part, " + bufferPartID + ", doesn't number them"}}, r.ByNumber)
		})
	}
}

func TestABOMLineInTheWrongFormGivesOneFault(t *testing.T) {
	for _, tc := range []struct{ name, part, says string }{
		{"a part as a list", "[" + bufferLineID + "]", "U1: write its BOM line's ID"},
		{"a line as a list", "{line: [" + bufferLineID + "]}", "U1: write `line` as one value"},
		{"line misspelled", "{lin: " + bufferLineID + "}", "U1: `lin` isn't a key of a part"},
		{"line misspelled beside line", "{lin: x, line: " + bufferLineID + "}", "U1: `lin` isn't a key of a part"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := check(buffer(t, bufferPins()), "parts:\n  U1: "+tc.part+"\nunconnected: [U1.1A]\n")

			require.Len(t, r.Faults, 1)
			assert.Contains(t, r.Faults[0].Text, tc.says)
			assert.Equal(t, 2, r.Faults[0].At)
			assert.Empty(t, r.ByNumber)
		})
	}
}

func TestAPartThatGivesAnotherKeyNeedsABOMLine(t *testing.T) {
	r := check(buffer(t, bufferPins()), "parts:\n  U1: {part: "+bufferPartID+"}\n")

	require.Len(t, r.Faults, 2)
	assert.Contains(t, r.Faults[1].Text, "U1 needs a BOM line, and it gives none")
}

func TestACircuitWithNoPartsReadGivesOnlyThatFault(t *testing.T) {
	const nets = "nets: {A: [U1.1A, U1.1Y]}\n"
	for name, parts := range map[string]string{
		"parts misspelled": "part: {U1: " + bufferLineID + "}\n",
		"parts as a list":  "parts:\n  - U1: " + bufferLineID + "\n",
		"parts left out":   "",
	} {
		t.Run(name, func(t *testing.T) {
			c := circuit.Parse([]byte(parts + nets))
			require.Len(t, c.Faults, 1)

			r := check(buffer(t, bufferPins()), parts+nets)

			assert.Equal(t, c.Faults, r.Faults)
		})
	}
}

func TestAPinOfAPartThatIsNotListed(t *testing.T) {
	r := check(buffer(t, bufferPins()), header+"nets:\n  A: [X9.1]\n")

	assert.Equal(t, []string{"X9.1: `parts` has no X9"}, said(r))
}

func TestAPinGivenInTwoPlacesIsAFault(t *testing.T) {
	pinout := pinTable([2]string{"1", "1OE (overbar)"}, [2]string{"2", "1A"}, [2]string{"2", "D0"}, [2]string{"4", "GND"}, [2]string{"5", "GND"}, [2]string{"-", "shield"}, [2]string{"-", "tab"})
	for _, tc := range []struct{ name, pins, says string }{
		{"two nets", "nets:\n  A: [U1.1A]\n  B: [U1.1A]\n", "U1.1A is given twice: on net A (line 5) and again on net B"},
		{"a net and unconnected", "nets:\n  A: [U1.GND]\nunconnected: [U1.GND]\n", "on net A (line 5) and again as unconnected"},
		{"twice in one list", "unconnected: [R2.1, R2.1]\n", "R2.1 is given twice"},
		{"with and without the note", "nets:\n  A: [U1.1OE]\n  B: [U1.1OE (overbar)]\n", "(line 5, as U1.1OE) and again on net B"},
		{"two names of one pin", "nets:\n  A: [U1.1A]\n  B: [U1.D0]\n", "as U1.1A"},
		{"two pins with a dash for a number", "unconnected: [U1.shield, U1.tab]\n", ""},
		{"the same pin of two parts", "unconnected: [R2.1, U1.1A]\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := check(buffer(t, pinout), header+tc.pins)

			if tc.says == "" {
				assert.Empty(t, r.Faults)
				return
			}
			require.Len(t, r.Faults, 1)
			assert.Contains(t, r.Faults[0].Text, tc.says)
		})
	}
}

// A label such as SWD stands on several pins, and a record may repeat a row.
func TestPinsAreToldApartByNumberOrByLabelAndName(t *testing.T) {
	labelled := pinTable([2]string{"1", "GP0"}, [2]string{"3", "GND"}, [2]string{"SWD", "SWCLK"}, [2]string{"SWD", "GND"}, [2]string{"SWD", "SWDIO"})
	repeated := pinTable([2]string{"2", "1A"}, [2]string{"2", "1A"}, [2]string{"3", "1Y"})
	dashes := pinTable([2]string{"1", "OUT"}, [2]string{"-", "shield"}, [2]string{"-", "shield"})
	for _, tc := range []struct{ name, pinout, pins, says string }{
		{"pins sharing a label", labelled, "nets:\n  A: [U1.SWCLK]\n  B: [U1.SWDIO]\n  C: [U1.GND]\n", ""},
		{"a labelled pin on two nets", labelled, "nets:\n  A: [U1.SWCLK]\n  B: [U1.SWCLK]\n", "U1.SWCLK is given twice"},
		{"a repeated row", repeated, "unconnected: [U1.1A]\n", ""},
		{"a repeated row with a dash", dashes, "unconnected: [U1.shield]\n", ""},
		{"a repeated row's pin given twice", repeated, "unconnected: [U1.1A, U1.1A]\n", "U1.1A is given twice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := check(buffer(t, tc.pinout), header+tc.pins)

			if tc.says == "" {
				assert.Empty(t, r.Faults)
				return
			}
			require.Len(t, r.Faults, 1)
			assert.Contains(t, r.Faults[0].Text, tc.says)
		})
	}
}

func TestFaultsAreInTheOrderOfTheirLines(t *testing.T) {
	r := check(buffer(t, bufferPins()), "parts:\n  U1: "+bufferLineID+"\nunconnected: [U1.9Z]\nnets:\n  A: [U1.8Z]\nextra: 1\n")

	var lines []int
	for _, f := range r.Faults {
		lines = append(lines, f.At)
	}
	assert.Equal(t, []int{3, 5, 6}, lines)
}
