package circuit_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/sparky/circuit"
)

const (
	boardPartID = "part_a1a1a1"
	boardLineID = "bom_a1a1a1"
)

// The background of the comparison's scenarios: the buffer U1, whose pins go by
// name, and A1, R2, R3 and J1, whose pins go by number.
const (
	boardParts = "parts:\n  U1: " + bufferLineID + "\n  A1: " + pullLineID + "\n  R2: " + pullLineID +
		"\n  R3: " + pullLineID + "\n  J1: " + pullLineID + "\n"
	intended = boardParts + `nets:
  IN1: [A1.1, U1.1A, R2.1]
  IN2: [A1.2, U1.2A, R3.1]
  GROUND: [U1.GND, J1.2]
unconnected: [A1.30, U1.1Y, R2.2, R3.2, J1.1]
`
)

func fivePins() string {
	return pinTable([2]string{"2", "1A"}, [2]string{"3", "1Y"}, [2]string{"5", "2A"}, [2]string{"7", "GND"}, [2]string{"8", "GND"})
}

// drawing has the parts, and a net for each string of `part.number`s.
func drawing(parts string, nets ...string) circuit.Drawing {
	var d circuit.Drawing
	for _, ref := range strings.Fields(parts) {
		d.Parts = append(d.Parts, circuit.DrawnPart{Ref: ref})
	}
	for _, net := range nets {
		var pins []circuit.DrawnPin
		for _, p := range strings.Fields(net) {
			part, number, _ := strings.Cut(p, ".")
			pins = append(pins, circuit.DrawnPin{Part: part, Number: number})
		}
		d.Nets = append(d.Nets, pins)
	}
	return d
}

const boardRefs = "U1 A1 R2 R3 J1"

// sameNets is the drawing that matches intended.
func sameNets() []string {
	return []string{"A1.1 U1.2 R2.1", "A1.2 U1.5 R3.1", "U1.7 U1.8 J1.2", "A1.30", "U1.3", "R2.2", "R3.2", "J1.1"}
}

// changed is sameNets with the nets in drop taken out and those in add put in.
func changed(drop []string, add ...string) []string {
	nets := slices.DeleteFunc(sameNets(), func(n string) bool { return slices.Contains(drop, n) })
	return append(nets, add...)
}

// compare checks the text against the workspace, which must bear it out, and
// compares the drawing with it.
func compare(t *testing.T, w *testws.Workspace, text string, d circuit.Drawing) []string {
	t.Helper()
	r := check(w, text)
	require.Empty(t, r.Faults)
	return circuit.Compare(r, d)
}

func TestTheDrawingMatches(t *testing.T) {
	assert.Empty(t, compare(t, buffer(t, fivePins()), intended, drawing(boardRefs, sameNets()...)))
}

func TestTheDrawingConnectsPinsDifferently(t *testing.T) {
	for _, tc := range []struct {
		change string
		nets   []string
		names  []string
		not    []string // pins still in their place
	}{
		{
			"the wire to A1.1 is missing",
			changed([]string{"A1.1 U1.2 R2.1"}, "U1.2 R2.1", "A1.1"),
			[]string{"A1.1"}, []string{"U1.1A", "R2.1"},
		},
		{
			"the nets of A1.1 and A1.2 are joined",
			changed([]string{"A1.1 U1.2 R2.1", "A1.2 U1.5 R3.1"}, "A1.1 U1.2 R2.1 A1.2 U1.5 R3.1"),
			[]string{"A1.1", "U1.1A (pin 2)", "R2.1", "A1.2", "U1.2A (pin 5)", "R3.1"}, []string{"off the net"},
		},
		{
			"U1's pin 3 is on R2.1's net in place of pin 2",
			changed([]string{"A1.1 U1.2 R2.1", "U1.3"}, "A1.1 U1.3 R2.1", "U1.2"),
			[]string{"U1.1A (pin 2) off the net", "U1.1Y (pin 3) is listed as unconnected"}, []string{"A1.1 off", "R2.1 off"},
		},
		{
			"U1's pin 8 is off the ground net",
			changed([]string{"U1.7 U1.8 J1.2"}, "U1.7 J1.2", "U1.8"),
			[]string{"U1.GND (pin 8)"}, []string{"pin 7", "J1.2"},
		},
		{
			"A1.30 is joined to A1.1's net",
			changed([]string{"A1.1 U1.2 R2.1", "A1.30"}, "A1.1 U1.2 R2.1 A1.30"),
			[]string{"A1.30 is listed as unconnected, and the drawing connects it to A1.1, U1.1A (pin 2) and R2.1"}, []string{"off the net"},
		},
	} {
		t.Run(tc.change, func(t *testing.T) {
			said := strings.Join(compare(t, buffer(t, fivePins()), intended, drawing(boardRefs, tc.nets...)), "\n")

			for _, name := range tc.names {
				assert.Contains(t, said, name)
			}
			for _, name := range tc.not {
				assert.NotContains(t, said, name)
			}
		})
	}
}

func TestTheIntendedCircuitWasChangedLast(t *testing.T) {
	text := strings.Replace(intended, "IN1: [A1.1,", "IN1: [A1.4,", 1)
	text = strings.Replace(text, "unconnected: [", "unconnected: [A1.1, ", 1)

	said := compare(t, buffer(t, fivePins()), text, drawing(boardRefs, sameNets()...))

	assert.Equal(t, []string{
		"net IN1: the drawing has no pin A1.4",
		"A1.1 is listed as unconnected, and the drawing connects it to U1.1A (pin 2) and R2.1",
	}, said)
}

func TestADrawnPinThatTheIntendedCircuitDoesNotMention(t *testing.T) {
	said := compare(t, buffer(t, fivePins()), intended, drawing(boardRefs, append(sameNets(), "A1.40")...))

	assert.Equal(t, []string{"A1.40: the intended circuit neither puts this drawn pin on a net nor lists it as unconnected"}, said)
}

func TestAnUnmentionedPinOfAPartByName(t *testing.T) {
	said := compare(t, buffer(t, fivePins()), strings.Replace(intended, "U1.1Y, ", "", 1),
		drawing(boardRefs, append(sameNets(), "U1.15")...))

	require.Len(t, said, 2)
	assert.Contains(t, said[0], "U1.1Y (pin 3): ")
	assert.Contains(t, said[1], "U1's pin 15, which its part record doesn't list: ")
}

func TestAPartIsInOnlyOneOfTheTwo(t *testing.T) {
	t.Run("the drawing", func(t *testing.T) {
		said := compare(t, buffer(t, fivePins()), intended, drawing(boardRefs+" R9", append(sameNets(), "R9.1", "R9.2")...))

		assert.Equal(t, []string{"R9 is missing from the intended circuit"}, said)
	})
	t.Run("the intended circuit", func(t *testing.T) {
		text := strings.Replace(intended, "parts:\n", "parts:\n  R9: "+pullLineID+"\n", 1)
		text = strings.Replace(text, "R2.1]", "R2.1, R9.1]", 1)
		text = strings.Replace(text, "J1.1]", "J1.1, R9.2]", 1)

		said := compare(t, buffer(t, fivePins()), text, drawing(boardRefs, sameNets()...))

		assert.Equal(t, []string{"R9 is missing from the drawing"}, said)
	})
}

func TestAnUnconnectedPinWiredToAPartThatIsNotIntended(t *testing.T) {
	nets := changed([]string{"A1.30"}, "A1.30 R9.1")

	said := compare(t, buffer(t, fivePins()), intended, drawing(boardRefs+" R9", nets...))

	assert.Equal(t, []string{
		"R9 is missing from the intended circuit",
		"A1.30 is listed as unconnected, and the drawing connects it to R9.1",
	}, said)
}

func TestJoinedNetsNameOnlyThePinsOnTheSharedNet(t *testing.T) {
	const joined = "the drawing joins nets IN1 and IN2, with the pins U1.1A (pin 2), R2.1, A1.2, U1.2A (pin 5) and R3.1"
	drop := []string{"A1.1 U1.2 R2.1", "A1.2 U1.5 R3.1"}
	const shared = "U1.2 R2.1 A1.2 U1.5 R3.1"

	t.Run("a pin off the net", func(t *testing.T) {
		said := compare(t, buffer(t, fivePins()), intended, drawing(boardRefs, changed(drop, shared, "A1.1")...))

		assert.Equal(t, []string{"net IN1: the drawing leaves A1.1 off the net", joined}, said)
	})
	t.Run("a pin not drawn", func(t *testing.T) {
		text := strings.Replace(intended, "IN1: [A1.1,", "IN1: [A1.4,", 1)
		text = strings.Replace(text, "unconnected: [", "unconnected: [A1.1, ", 1)

		said := compare(t, buffer(t, fivePins()), text, drawing(boardRefs, changed(drop, shared, "A1.1")...))

		assert.Equal(t, []string{"net IN1: the drawing has no pin A1.4", joined}, said)
	})
}

func TestANetSplitInEqualGroupsNamesAllItsPins(t *testing.T) {
	nets := changed([]string{"U1.7 U1.8 J1.2"}, "U1.7", "U1.8", "J1.2")

	said := compare(t, buffer(t, fivePins()), intended, drawing(boardRefs, nets...))

	assert.Equal(t, []string{"net GROUND: the drawing doesn't connect U1.GND (pin 7), U1.GND (pin 8) and J1.2 as one net"}, said)
}

func TestANumberOnTwoDrawnNets(t *testing.T) {
	w := buffer(t, fivePins())

	assert.Equal(t, []string{"net IN1: the drawing has R2.1 on more than one net"},
		compare(t, w, intended, drawing(boardRefs, append(sameNets(), "R2.1")...)))
	assert.Empty(t, compare(t, w, intended, drawing(boardRefs, append(sameNets(), "A1.30")...)),
		"alone on each, it is still unconnected")
}

// debugBoard is A1 with pins by name, as a board with a debug header has them:
// cells that are words, one of them on two names.
func debugBoard(t *testing.T) *testws.Workspace {
	t.Helper()
	w := buffer(t, fivePins())
	w.Write("part/"+boardPartID+".md", partRecord(boardPartID, pinTable(
		[2]string{"3", "GND"}, [2]string{"SWD", "GND"}, [2]string{"SWD", "SWCLK"}, [2]string{"SWD", "SWDIO"})))
	w.Write("bom-line/"+boardLineID+".md", lineRecord(boardLineID, candidate("c1", boardPartID, "selected")))
	return w
}

const debugParts = "parts:\n  A1: " + boardLineID + "\n  J7: " + pullLineID + "\n"

func TestANameWithAWordForACell(t *testing.T) {
	for _, tc := range []struct {
		name, nets string
		drawn      []string
		says       []string
	}{
		{
			"left out beside a number that is drawn", "nets: {G: [A1.GND, J7.1]}\n",
			[]string{"A1.3 J7.1"}, nil,
		},
		{
			"counted when the drawing has it", "nets: {G: [A1.GND, J7.1]}\n",
			[]string{"A1.3 J7.1", "A1.SWD"},
			[]string{"net G: the drawing leaves A1.GND (pin SWD) off the net"},
		},
		{
			"the only cell, not drawn", "nets: {C: [A1.SWCLK, J7.1]}\n",
			[]string{"J7.1"},
			[]string{"net C: the drawing has no pin A1.SWCLK"},
		},
		{
			"the only cell, drawn", "nets: {C: [A1.SWCLK, J7.1]}\n",
			[]string{"A1.SWD J7.1"}, nil,
		},
		{
			"not drawn and listed as unconnected", "unconnected: [A1.SWCLK, J7.1]\n",
			[]string{"J7.1"}, nil,
		},
		{
			"one drawn pin for two nets", "nets: {C: [A1.SWCLK], D: [A1.SWDIO]}\nunconnected: [J7.1]\n",
			[]string{"A1.SWD", "J7.1"},
			[]string{"the drawing joins nets C and D, with the pins A1.SWCLK (pin SWD) and A1.SWDIO (pin SWD)"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			said := compare(t, debugBoard(t), debugParts+tc.nets, drawing("A1 J7", tc.drawn...))

			assert.Equal(t, tc.says, said)
		})
	}
}

func TestDifferencesComeInOrder(t *testing.T) {
	text := strings.Replace(intended, "parts:\n", "parts:\n  R9: "+pullLineID+"\n", 1)
	nets := changed([]string{"A1.1 U1.2 R2.1", "A1.30"}, "U1.2 R2.1", "A1.1 A1.30", "A1.40")

	said := compare(t, buffer(t, fivePins()), text, drawing(boardRefs, nets...))

	require.Len(t, said, 4)
	assert.Equal(t, "R9 is missing from the drawing", said[0])
	assert.Equal(t, "net IN1: the drawing leaves A1.1 off the net", said[1])
	assert.Contains(t, said[2], "A1.30 is listed as unconnected")
	assert.Contains(t, said[3], "A1.40: ")
}

func TestTheReportNamesEverythingThatDiffers(t *testing.T) {
	text := strings.Replace(intended, "R2: "+pullLineID, "R2: {line: "+pullLineID+", value: 10k}", 1)
	text = strings.Replace(text, "parts:\n", "parts:\n  R4: "+pullLineID+"\n", 1)
	text = strings.Replace(text, "unconnected: [", "unconnected: [A1.7, ", 1)
	d := drawing(boardRefs+" R9", changed([]string{"A1.1 U1.2 R2.1"}, "A1.7 U1.2 R2.1", "A1.1")...)
	d.Parts[2].Value = "1k" // R2

	said := compare(t, buffer(t, fivePins()), text, d)

	assert.Equal(t, []string{
		"R4 is missing from the drawing",
		"R9 is missing from the intended circuit",
		`R2's value is "10k" in the intended circuit and "1k" in the drawing`,
		"net IN1: the drawing leaves A1.1 off the net",
		"A1.7 is listed as unconnected, and the drawing connects it to U1.1A (pin 2) and R2.1",
	}, said)
}

func TestAPinOnAnotherIntendedNetIsNamed(t *testing.T) {
	const elsewhere = ", which the intended circuit has elsewhere"
	in := []string{"A1.1 U1.2 R2.1", "A1.2 U1.5 R3.1"}
	for _, tc := range []struct {
		change string
		text   string
		nets   []string
		says   []string
	}{
		{
			"a pin moved from one intended net to another",
			strings.Replace(intended, "J1.2]", "J1.2, A1.7]", 1),
			changed(in[:1], "A1.1 U1.2 R2.1 A1.7"),
			[]string{
				"net IN1: the drawing also puts A1.7 on it" + elsewhere,
				"net GROUND: the drawing leaves A1.7 off the net",
			},
		},
		{
			"two pins swapped between two nets",
			intended,
			changed(in, "A1.2 U1.2 R2.1", "A1.1 U1.5 R3.1"),
			[]string{
				"net IN1: the drawing leaves A1.1 off the net",
				"net IN1: the drawing also puts A1.2 on it" + elsewhere,
				"net IN2: the drawing leaves A1.2 off the net",
				"net IN2: the drawing also puts A1.1 on it" + elsewhere,
			},
		},
		{
			"a pin of a net with no largest group",
			intended,
			changed(in, "A1.1 U1.2 R2.1 A1.2", "U1.5", "R3.1"),
			[]string{
				"net IN1: the drawing also puts A1.2 on it" + elsewhere,
				"net IN2: the drawing doesn't connect A1.2, U1.2A (pin 5) and R3.1 as one net",
			},
		},
		{
			"a pin put on two joined nets",
			intended,
			changed(append(in, "U1.7 U1.8 J1.2"), "A1.1 U1.2 R2.1 A1.2 U1.5 R3.1 U1.7", "U1.8 J1.2"),
			[]string{
				"the drawing joins nets IN1 and IN2, with the pins A1.1, U1.1A (pin 2), R2.1, A1.2, U1.2A (pin 5) and R3.1",
				"nets IN1 and IN2: the drawing also puts U1.GND (pin 7) on them" + elsewhere,
				"net GROUND: the drawing leaves U1.GND (pin 7) off the net",
			},
		},
		{
			"a pin on its own net and on another, which is listed first",
			intended,
			changed(in, "A1.2 U1.5 R3.1 R2.1", "A1.1 U1.2 R2.1"),
			[]string{"net IN1: the drawing has R2.1 on more than one net"},
		},
	} {
		t.Run(tc.change, func(t *testing.T) {
			said := compare(t, buffer(t, fivePins()), tc.text, drawing(boardRefs, tc.nets...))

			assert.Equal(t, tc.says, said)
		})
	}
}
