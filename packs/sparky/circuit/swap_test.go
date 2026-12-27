package circuit_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/sparky/circuit"
)

// The made-up records of the swap's tests: a quad buffer and the single buffer
// that replaces it, each with its datasheet.
const (
	quadID   = "part_q4q4q4"
	singleID = "part_s1s1s1"

	quadSheetID    = "art_q4q4q4"
	quadSheetURL   = "https://example.com/quad.pdf"
	singleSheetID  = "art_s1s1s1"
	singleSheetURL = "https://example.com/single.pdf"
)

var singles = []string{"U2", "U3", "U4", "U5"}

func swapPart(id, sheet string, rows ...[2]string) string {
	return "---\nid: " + id + "\ntitle: Part " + id + "\nmanufacturer: Acme\npart_number: " + id +
		"\nlifecycle: active\ndatasheets: [" + sheet + "]\ncreated: 2026-11-22\n---\n\n## Package and pinout\n\n" +
		orderRows("| Package | SOT-23 | 1 | text |\n") + "\n" + pinTable(rows...)
}

// quadRows number the pins of four buffers, then ground and supply.
func quadRows() [][2]string {
	var rows [][2]string
	for n := 1; n <= 4; n++ {
		for _, name := range []string{"OE (overbar)", "A", "Y"} {
			rows = append(rows, [2]string{fmt.Sprint(len(rows) + 1), fmt.Sprintf("%d%s", n, name)})
		}
	}
	return append(rows, [2]string{"13", "GND"}, [2]string{"14", "VCC"})
}

// swapped is the background after the swap: the line "Buffer" selects the
// single buffer and keeps the quad as a candidate.
func swapped(t *testing.T) *testws.Workspace {
	t.Helper()
	w := buffer(t, bufferPins())
	w.Write("part/"+quadID+".md", swapPart(quadID, quadSheetID, quadRows()...))
	w.Write("part/"+singleID+".md", swapPart(singleID, singleSheetID,
		[2]string{"1", "OE (overbar)"}, [2]string{"2", "A"}, [2]string{"3", "GND"}, [2]string{"4", "Y"}, [2]string{"5", "VCC"}))
	w.Write("artifact/"+quadSheetID+".md", datasheetRecord(quadSheetID, quadSheetURL))
	w.Write("artifact/"+singleSheetID+".md", datasheetRecord(singleSheetID, singleSheetURL))
	w.Write("bom-line/"+bufferLineID+".md", lineRecord(bufferLineID,
		candidate("c1", quadID, "proposed"), candidate("c2", singleID, "selected")))
	return w
}

// board is an intended circuit, to be changed and written out.
type board struct {
	parts       []string // each a line of parts, without its indent
	nets        [][]string
	unconnected []string
}

func (b board) text() []byte {
	var s strings.Builder
	s.WriteString("parts:\n")
	for _, p := range b.parts {
		s.WriteString("  " + p + "\n")
	}
	s.WriteString("nets:\n")
	for _, n := range b.nets {
		s.WriteString("  " + n[0] + ": [" + strings.Join(n[1:], ", ") + "]\n")
	}
	s.WriteString("unconnected: [" + strings.Join(b.unconnected, ", ") + "]\n")
	return []byte(s.String())
}

var passives = []string{
	"R2: {line: " + pullLineID + ", value: 10k}",
	"R9: " + pullLineID,
}

// quadBoard is the board before the swap, with the quad buffer U1.
func quadBoard() board {
	b := board{parts: append([]string{"U1: " + bufferLineID}, passives...)}
	for n := 1; n <= 4; n++ {
		b.nets = append(b.nets,
			[]string{fmt.Sprintf("IN%d", n), fmt.Sprintf("U1.%dA", n)},
			[]string{fmt.Sprintf("OUT%d", n), fmt.Sprintf("U1.%dY", n)})
	}
	b.nets[0] = append(b.nets[0], "R2.1")
	b.nets = append(b.nets,
		[]string{"EN", "U1.1OE", "U1.2OE", "U1.3OE", "U1.4OE", "R9.1"},
		[]string{"GROUND", "U1.GND", "R2.2"},
		[]string{"SUPPLY", "U1.VCC"})
	b.unconnected = []string{"R9.2"}
	return b
}

// singleBoard is the board after the swap, with U2 to U5 in U1's place.
func singleBoard() board {
	b := board{parts: slices.Clone(passives)}
	enable, ground, supply := []string{"EN"}, []string{"GROUND"}, []string{"SUPPLY"}
	for i, u := range singles {
		b.parts = append(b.parts, u+": "+bufferLineID)
		b.nets = append(b.nets,
			[]string{fmt.Sprintf("IN%d", i+1), u + ".A"},
			[]string{fmt.Sprintf("OUT%d", i+1), u + ".Y"})
		enable = append(enable, u+".OE (overbar)")
		ground = append(ground, u+".GND")
		supply = append(supply, u+".VCC")
	}
	b.nets[0] = append(b.nets[0], "R2.1")
	b.nets = append(b.nets, append(enable, "R9.1"), append(ground, "R2.2"), supply)
	b.unconnected = []string{"R9.2"}
	return b
}

// pinList is the list of matched pins of the swap to U2 to U5, a line for each
// new pin.
func pinList() []string {
	var out []string
	for i, u := range singles {
		n := i + 1
		out = append(out,
			fmt.Sprintf("%s.OE: U1.%dOE", u, n),
			fmt.Sprintf("%s.A: U1.%dA", u, n),
			fmt.Sprintf("%s.Y: U1.%dY", u, n),
			u+".GND: U1.GND",
			u+".VCC: U1.VCC")
	}
	return out
}

func matches(lines ...string) circuit.Matches {
	return circuit.ParseMatches([]byte("old_part: " + quadID + "\npins:\n  " + strings.Join(lines, "\n  ") + "\n"))
}

// swapOf judges the swap from before to after.
func swapOf(w *testws.Workspace, before, after board, m circuit.Matches) circuit.Swap {
	return circuit.CheckSwap(circuit.Parse(before.text()), check(w, string(after.text())), m, w.Load())
}

// edit returns the board with every old string replaced by new in its parts,
// pins and net names.
func edit(b board, old, new string) board {
	all := func(s []string) []string {
		out := slices.Clone(s)
		for i := range out {
			out[i] = strings.ReplaceAll(out[i], old, new)
		}
		return out
	}
	nets := make([][]string, len(b.nets))
	for i, n := range b.nets {
		nets[i] = all(n)
	}
	return board{parts: all(b.parts), nets: nets, unconnected: all(b.unconnected)}
}

// without returns the board without the pin or part that entry names, and
// without a net that is left with no pin.
func without(b board, entry string) board {
	drop := func(s []string) []string {
		return slices.DeleteFunc(slices.Clone(s), func(e string) bool { return e == entry || strings.HasPrefix(e, entry+":") })
	}
	var nets [][]string
	for _, n := range b.nets {
		if n = drop(n); len(n) > 1 {
			nets = append(nets, n)
		}
	}
	return board{parts: drop(b.parts), nets: nets, unconnected: drop(b.unconnected)}
}

// swapDrawing is the drawing of singleBoard: U2 to U5 as their records have
// them, and the pins of each net joined.
func swapDrawing(t *testing.T) circuit.Drawing {
	t.Helper()
	numbers := map[string]string{"OE (overbar)": "1", "A": "2", "GND": "3", "Y": "4", "VCC": "5"}
	b := singleBoard()
	var nets []string
	for _, n := range b.nets {
		var pins []string
		for _, p := range n[1:] {
			ref, name, _ := strings.Cut(p, ".")
			if number, ok := numbers[name]; ok {
				p = ref + "." + number
			}
			pins = append(pins, p)
		}
		nets = append(nets, strings.Join(pins, " "))
	}
	d := drawing("R2 R9 U2 U3 U4 U5", append(nets, "R9.2")...)
	for i, p := range d.Parts {
		if slices.Contains(singles, p.Ref) {
			d.Parts[i] = circuit.DrawnPart{Ref: p.Ref, PartNumber: singleID, Datasheet: singleSheetURL, Footprint: "Package_TO_SOT_SMD:SOT-23-5"}
		}
		if p.Ref == "R2" {
			d.Parts[i].Value = "10k"
		}
	}
	return d
}

func TestAFinishedSwap(t *testing.T) {
	w := swapped(t)
	after := check(w, string(singleBoard().text()))
	require.Empty(t, said(after))

	got := circuit.CheckSwap(circuit.Parse(quadBoard().text()), after, matches(pinList()...), w.Load())

	assert.Empty(t, got.Faults)
	assert.Empty(t, got.Dropped)
	differences := circuit.Compare(after, swapDrawing(t))
	records := circuit.CompareRecords(after, swapDrawing(t))
	assert.Empty(t, differences)
	assert.Empty(t, records.Differences)
	assert.True(t, got.Finished(differences, records))
}

func TestOneOldPinMayBeReplacedBySeveralNewOnes(t *testing.T) {
	got := swapOf(swapped(t), quadBoard(), singleBoard(), matches(pinList()...))

	assert.Empty(t, got.Faults)
}

func TestTheIntendedCircuitChangedSomewhereElse(t *testing.T) {
	after := singleBoard()
	moved := without(after, "R2.1")
	moved.nets[1] = append(moved.nets[1], "R2.1")
	require.Equal(t, "OUT1", moved.nets[1][0])
	added := singleBoard()
	added.parts = append(added.parts, "R12: "+pullLineID)
	for _, tc := range []struct {
		change string
		after  board
		want   []string
	}{
		{"R2.1 moved to another net", moved, []string{"R2.1 was on net IN1 and is now on net OUT1"}},
		{"R2's value changed from 10k to 1k", edit(after, "value: 10k", "value: 1k"), []string{"R2's value was 10k and is now 1k"}},
		{"R2 pointing to another BOM line", edit(after, "{line: "+pullLineID, "{line: "+diodeLineID),
			[]string{"R2's BOM line was " + pullLineID + " and is now " + diodeLineID}},
		{"a new resistor R12", added, []string{"R12 has been added"}},
		{"R9 removed", without(without(without(after, "R9"), "R9.1"), "R9.2"), []string{"R9 has been removed"}},
	} {
		t.Run(tc.change, func(t *testing.T) {
			w := swapped(t)
			w.Write("bom-line/"+diodeLineID+".md", lineRecord(diodeLineID))

			got := swapOf(w, quadBoard(), tc.after, matches(pinList()...))

			assert.Equal(t, tc.want, got.Faults)
		})
	}
}

func TestANewPinIsntConnectedAsTheListCallsFor(t *testing.T) {
	// U3.Y is on the net that U1.1Y was on.
	after := without(singleBoard(), "U3.Y")
	after.nets[1] = append(after.nets[1], "U3.Y")
	require.Equal(t, "OUT1", after.nets[1][0])

	got := swapOf(swapped(t), quadBoard(), after, matches(pinList()...))

	assert.Equal(t, []string{"U3.Y is on net OUT1, and U1.2Y, which it replaces, was on net OUT2"}, got.Faults)
	assert.False(t, got.Finished(nil, circuit.Records{}))
}

func TestTheListIsMissingOrDoesntCoverTheNewParts(t *testing.T) {
	t.Run("there is no list", func(t *testing.T) {
		m, err := circuit.ReadMatches(t.TempDir() + "/board.kicad_sch")
		require.NoError(t, err)

		got := swapOf(swapped(t), quadBoard(), singleBoard(), m)

		require.Len(t, got.Faults, 1)
		assert.Contains(t, got.Faults[0], "a swap needs a list of matched pins")
	})
	t.Run("the list says nothing of U3.Y", func(t *testing.T) {
		list := slices.DeleteFunc(pinList(), func(l string) bool { return strings.HasPrefix(l, "U3.Y:") })

		got := swapOf(swapped(t), quadBoard(), singleBoard(), matches(list...))

		assert.Equal(t, []string{"U3.Y has no match in the list of matched pins"}, got.Faults)
		assert.Equal(t, []string{"U1.2Y was on net OUT2, and no new pin replaces it"}, got.Dropped)
	})
	t.Run("the list matches U3.Y with a pin U1 hasn't got", func(t *testing.T) {
		list := pinList()
		list[slices.Index(list, "U3.Y: U1.2Y")] = "U3.Y: U1.5Y"

		got := swapOf(swapped(t), quadBoard(), singleBoard(), matches(list...))

		assert.Equal(t, []string{"U3.Y is matched with U1.5Y, and U1 has no such pin"}, got.Faults)
	})
}

func TestTheDrawingDoesntPassAComparison(t *testing.T) {
	for _, tc := range []struct {
		name  string
		draw  func(d *circuit.Drawing)
		names []string
	}{
		{
			"the drawing has U3.Y on the wrong net",
			func(d *circuit.Drawing) {
				for i, net := range d.Nets {
					d.Nets[i] = slices.DeleteFunc(net, func(p circuit.DrawnPin) bool { return p == circuit.DrawnPin{Part: "U3", Number: "4"} })
				}
				d.Nets[0] = append(d.Nets[0], circuit.DrawnPin{Part: "U3", Number: "4"})
			},
			[]string{"U3.Y"},
		},
		{
			"the drawing links U3 to the old buffer's datasheet",
			func(d *circuit.Drawing) {
				i := slices.IndexFunc(d.Parts, func(p circuit.DrawnPart) bool { return p.Ref == "U3" })
				d.Parts[i].Datasheet = quadSheetURL
			},
			[]string{"U3", "datasheet link", quadSheetURL},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := swapped(t)
			after := check(w, string(singleBoard().text()))
			d := swapDrawing(t)
			tc.draw(&d)
			differences := circuit.Compare(after, d)
			records := circuit.CompareRecords(after, d)

			got := circuit.CheckSwap(circuit.Parse(quadBoard().text()), after, matches(pinList()...), w.Load())

			assert.Empty(t, got.Faults)
			assert.False(t, got.Finished(differences, records))
			said := strings.Join(append(differences, records.Differences...), "\n")
			for _, name := range tc.names {
				assert.Contains(t, said, name)
			}
		})
	}
}

func TestAReplacementMayKeepTheOldReference(t *testing.T) {
	// The quad's pins under the names that the single buffer has too.
	before := board{
		parts: []string{"U1: " + bufferLineID},
		nets:  [][]string{{"GROUND", "U1.GND"}, {"SUPPLY", "U1.VCC"}},
	}

	got := swapOf(swapped(t), before, before, matches("U1.GND: U1.GND", "U1.VCC: U1.VCC"))

	assert.Empty(t, got.Faults)
	assert.Empty(t, got.Dropped)
}

func TestADroppedConnectedPinIsNamedForReview(t *testing.T) {
	before := quadBoard()
	after := without(singleBoard(), "U2.Y")
	list := slices.DeleteFunc(pinList(), func(l string) bool { return l == "U2.Y: U1.1Y" })

	got := swapOf(swapped(t), before, after, matches(list...))

	assert.Empty(t, got.Faults)
	assert.Equal(t, []string{"U1.1Y was on net OUT1, and no new pin replaces it"}, got.Dropped)
	assert.True(t, got.Finished(nil, circuit.Records{Warnings: []string{"a warning"}}))
}

func TestAnUnconnectedOldPinLeavesTheNewPinUnconnected(t *testing.T) {
	before := without(quadBoard(), "U1.4Y")
	before.unconnected = append(before.unconnected, "U1.4Y")
	after := without(singleBoard(), "U5.Y")
	after.unconnected = append(after.unconnected, "U5.Y")

	got := swapOf(swapped(t), before, after, matches(pinList()...))

	assert.Empty(t, got.Faults)
	assert.Empty(t, got.Dropped)
}

func TestARenamedNetIsOneFault(t *testing.T) {
	got := swapOf(swapped(t), quadBoard(), edit(singleBoard(), "EN", "ENABLE"), matches(pinList()...))

	assert.Equal(t, []string{"net EN is now called ENABLE"}, got.Faults)
}

func TestASecondPartOnTheLineHasToBeCovered(t *testing.T) {
	before, after := quadBoard(), singleBoard()
	before.parts = append(before.parts, "U7: "+bufferLineID)
	after.parts = append(after.parts, "U7: "+bufferLineID)

	got := swapOf(swapped(t), before, after, matches(pinList()...))

	require.Len(t, got.Faults, 1)
	assert.Contains(t, got.Faults[0], "U7 is on "+bufferLineID+" too")
}

func TestACircuitFromBeforeThatAlreadyHoldsTheSwapCantBeJudged(t *testing.T) {
	got := swapOf(swapped(t), singleBoard(), singleBoard(), matches(pinList()...))

	require.Len(t, got.Faults, 1)
	assert.Contains(t, got.Faults[0], "has no U1")
}

func TestAWrongOldPartCantBeJudged(t *testing.T) {
	for _, tc := range []struct{ old, want string }{
		{singleID, "still has the old part, " + singleID + ", selected"},
		{bufferPartID, "has no candidate for the old part, " + bufferPartID},
		{bufferLineID, "isn't a part record"},
		{"part_z9z9z9", "isn't a part record"},
	} {
		t.Run(tc.old, func(t *testing.T) {
			m := matches(pinList()...)
			m.OldPart = tc.old
			before := board{parts: []string{"U1: " + bufferLineID}}

			got := swapOf(swapped(t), before, singleBoard(), m)

			require.Len(t, got.Faults, 1)
			assert.Contains(t, got.Faults[0], tc.want)
		})
	}
}

// twin returns the board with a second part for each that refs names, on the
// same BOM line and with its pins on the same nets.
func twin(b board, refs map[string]string) board {
	twinned := func(s []string, sep string) []string {
		out := slices.Clone(s)
		for _, entry := range s {
			ref, rest, _ := strings.Cut(entry, sep)
			if second, ok := refs[ref]; ok {
				out = append(out, second+sep+rest)
			}
		}
		return out
	}
	nets := make([][]string, len(b.nets))
	for i, n := range b.nets {
		nets[i] = append([]string{n[0]}, twinned(n[1:], ".")...)
	}
	return board{parts: twinned(b.parts, ":"), nets: nets, unconnected: twinned(b.unconnected, ".")}
}

func TestTwoPartsOnALineMayBothBeSwapped(t *testing.T) {
	before := twin(quadBoard(), map[string]string{"U1": "U7"})
	after := twin(singleBoard(), map[string]string{"U2": "U8", "U3": "U9", "U4": "U10", "U5": "U11"})
	list := pinList()
	for _, l := range pinList() {
		l = strings.NewReplacer("U2.", "U8.", "U3.", "U9.", "U4.", "U10.", "U5.", "U11.", "U1.", "U7.").Replace(l)
		list = append(list, l)
	}

	got := swapOf(swapped(t), before, after, matches(list...))

	assert.Empty(t, got.Faults)
}

// swappedWithTwoEnables is swapped, with an old part that also has two pins
// that OE can mean.
func swappedWithTwoEnables(t *testing.T) *testws.Workspace {
	t.Helper()
	w := swapped(t)
	rows := append(quadRows(), [2]string{"15", "OE (a)"}, [2]string{"16", "OE (b)"})
	w.Write("part/"+quadID+".md", swapPart(quadID, quadSheetID, rows...))
	return w
}

func TestAListedOldPinThatTheRecordDoesntBearOutSaysWhy(t *testing.T) {
	for _, tc := range []struct{ name, old, want string }{
		{"a Pin cell", "U1.6", "U3.Y is matched with U1.6: U1's pins are written by name, and 6 is 2Y"},
		{"a name of more than one pin", "U1.OE", "U3.Y is matched with U1.OE: U1.OE can mean more than one pin; write OE (a) or OE (b)"},
		{"a number with no row", "U1.20", "U3.Y is matched with U1.20: U1's pins are written by name, and the old part's record has no row for the number 20 alone"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list := pinList()
			list[slices.Index(list, "U3.Y: U1.2Y")] = "U3.Y: " + tc.old

			got := swapOf(swappedWithTwoEnables(t), quadBoard(), singleBoard(), matches(list...))

			assert.Equal(t, []string{tc.want}, got.Faults)
		})
	}
}

func TestAnEarlierPinThatTheRecordDoesntBearOutSaysWhy(t *testing.T) {
	before := edit(quadBoard(), "U1.2Y", "U1.6")

	got := swapOf(swapped(t), before, singleBoard(), matches(pinList()...))

	assert.Equal(t, []string{"U1.6 is in the intended circuit from before the swap: U1's pins are written by name, and 6 is 2Y"}, got.Faults)
}

func TestPinsInAnotherOrderAreNoChange(t *testing.T) {
	after := singleBoard()
	for _, n := range after.nets {
		slices.Reverse(n[1:])
	}
	slices.Reverse(after.nets)
	slices.Reverse(after.parts)

	got := swapOf(swapped(t), quadBoard(), after, matches(pinList()...))

	assert.Empty(t, got.Faults)
}

func TestEachOtherFaultOfASwap(t *testing.T) {
	listed := func(more ...string) []string { return append(pinList(), more...) }
	// U7 is a second old part, on a line of its own.
	twoLines := quadBoard()
	twoLines.parts = append(twoLines.parts, "U7: "+diodeLineID)
	twicePlaced := quadBoard()
	twicePlaced.unconnected = append(twicePlaced.unconnected, "U1.1A")
	unknownBefore := quadBoard()
	unknownBefore.unconnected = append(unknownBefore.unconnected, "U1.5Y")
	idle := singleBoard()
	idle.parts = append(idle.parts, "U6: "+bufferLineID)
	faulty := singleBoard()
	faulty.unconnected = append(faulty.unconnected, "U2.Z")

	for _, tc := range []struct {
		name   string
		before board
		after  board
		list   []string
		want   string
	}{
		{
			"a replacing part is on another BOM line",
			quadBoard(), edit(singleBoard(), "U3: "+bufferLineID, "U3: "+diodeLineID), pinList(),
			"U3 replaces a swapped part, so it has to be on " + bufferLineID + ", and it is on " + diodeLineID,
		},
		{
			"a part that isn't swapped replaces a pin",
			quadBoard(), singleBoard(), listed("R2.1: U1.1A"),
			"R2 was there before the swap and isn't swapped, so it can't replace a pin",
		},
		{
			"a new part on the line replaces nothing",
			quadBoard(), idle, pinList(),
			"U6 is new on " + bufferLineID + " and the intended circuit gives it no pin, so it replaces nothing",
		},
		{
			"a new pin is in the list twice",
			quadBoard(), singleBoard(), listed("U3.OE (overbar): U1.1OE"),
			"U3.OE (overbar) has more than one match in the list of matched pins: U1.2OE and U1.1OE",
		},
		{
			"the circuit doesn't give a listed pin of a new part",
			quadBoard(), without(singleBoard(), "U3.Y"), pinList(),
			"the list of matched pins has U3.Y, which the intended circuit doesn't give",
		},
		{
			"the list has a pin of a part that isn't there",
			quadBoard(), singleBoard(), listed("U8.Y: U1.1Y"),
			"the list of matched pins has U8.Y, which the intended circuit doesn't give",
		},
		{
			"the swapped parts were on two BOM lines",
			twoLines, singleBoard(), listed("U8.A: U7.1A"),
			"the swapped parts have to be on one BOM line, and before the swap U1 was on " + bufferLineID + " and U7 on " + diodeLineID,
		},
		{
			"an old pin stood in two places",
			twicePlaced, singleBoard(), pinList(),
			"U1.1A is given twice in the intended circuit from before the swap",
		},
		{
			"an earlier pin isn't in the old part's record",
			unknownBefore, singleBoard(), pinList(),
			"U1.5Y is in the intended circuit from before the swap, and the old part, " + quadID + ", has no such pin",
		},
		{
			"the circuit as it is now has a fault",
			quadBoard(), faulty, pinList(),
			"the intended circuit has faults; fix them first",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := swapped(t)
			w.Write("bom-line/"+diodeLineID+".md", lineRecord(diodeLineID, candidate("c1", singleID, "selected")))

			got := swapOf(w, tc.before, tc.after, matches(tc.list...))

			assert.Equal(t, []string{tc.want}, got.Faults)
		})
	}
}

func TestAnOldPartThatDoesntNumberItsPins(t *testing.T) {
	// The circuit from before gives the quad's pins by number.
	var pairs []string
	for _, r := range quadRows() {
		pairs = append(pairs, "U1."+strings.TrimSuffix(r[1], " (overbar)"), "U1."+r[0])
	}
	numbers := strings.NewReplacer(pairs...)
	before := quadBoard()
	for _, n := range before.nets {
		for i := range n {
			n[i] = numbers.Replace(n[i])
		}
	}
	list := pinList()
	for i := range list {
		list[i] = numbers.Replace(list[i])
	}
	w := swapped(t)
	w.Write("part/"+quadID+".md", partRecord(quadID, ""))

	got := swapOf(w, before, singleBoard(), matches(list...))

	assert.Empty(t, got.Faults)

	list[slices.Index(list, "U3.Y: U1.6")] = "U3.Y: U1.20"

	got = swapOf(w, before, singleBoard(), matches(list...))

	assert.Equal(t, []string{"U3.Y is matched with U1.20, and U1 has no such pin"}, got.Faults)
}
