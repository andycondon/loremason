package circuit_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/sparky/circuit"
	"github.com/andycondon/loremason/packs/sparky/sparkytest"
)

// propose checks the text against the workspace, which must bear it out, and
// proposes what accepting the drawing would change. A Proposal with Text must
// leave Compare nothing to find.
func propose(t *testing.T, w *testws.Workspace, text string, d circuit.Drawing, lines map[string]string) circuit.Proposal {
	t.Helper()
	r := check(w, text)
	require.Empty(t, r.Faults)
	p := circuit.Propose(r, d, lines, w.Load(), nil)
	if p.Text != nil {
		assert.Empty(t, compare(t, w, string(p.Text), d))
	}
	return p
}

// The board of the acceptance's scenarios: A1's pins go by name.
const (
	controllerLineID = "bom_b1b1b1"
	ports            = "parts:\n  A1: " + controllerLineID + "\n  R2: {line: " + pullLineID + ", value: 10k}\n  R9: " +
		pullLineID + "\n  J1: " + pullLineID + "\n" + `nets:
  IN1: [A1.GP0, R2.1]
  OUT: [R2.2, R9.1, J1.1]
unconnected: [A1.GP4, R9.2]
`
)

func controller(t *testing.T) *testws.Workspace {
	t.Helper()
	return testws.NewWith(t, sparkytest.Registry(t), map[string]string{
		"part/" + bufferPartID + ".md": partRecord(bufferPartID,
			pinTable([2]string{"1", "GP0"}, [2]string{"6", "GP4"})),
		"bom-line/" + controllerLineID + ".md": lineRecord(controllerLineID, candidate("c1", bufferPartID, "selected")),
		"bom-line/" + pullLineID + ".md":       lineRecord(pullLineID),
	})
}

// portsDrawing matches ports when given value "10k" for R2 and no new nets.
func portsDrawing(refs, value string, nets ...string) circuit.Drawing {
	d := drawing(refs, nets...)
	for i, p := range d.Parts {
		if p.Ref == "R2" {
			d.Parts[i].Value = value
		}
	}
	return d
}

func TestAcceptingShowsWhatWouldChange(t *testing.T) {
	const refs = "A1 R2 R9 J1"
	for _, tc := range []struct {
		change  string
		drawing circuit.Drawing
		says    []string
	}{
		{
			"port 1's input moved from A1.GP0 to A1.GP4",
			portsDrawing(refs, "10k", "A1.6 R2.1", "R2.2 R9.1 J1.1", "A1.1", "R9.2"),
			[]string{
				"net IN1: lose A1.GP0 and gain A1.GP4",
				"list A1.GP0 as unconnected",
				"no longer list A1.GP4 as unconnected",
			},
		},
		{
			"R2's value is 4.7k",
			portsDrawing(refs, "4.7k", "A1.1 R2.1", "R2.2 R9.1 J1.1", "A1.6", "R9.2"),
			[]string{"give R2 value 4.7k in place of 10k"},
		},
		{
			"R9 is removed",
			portsDrawing("A1 R2 J1", "10k", "A1.1 R2.1", "R2.2 J1.1", "A1.6"),
			[]string{"lose R9 and its connections: R9.1 on net OUT and R9.2 listed as unconnected"},
		},
	} {
		t.Run(tc.change, func(t *testing.T) {
			p := propose(t, controller(t), ports, tc.drawing, nil)

			assert.Empty(t, p.Blocked)
			assert.Equal(t, tc.says, p.Changes)
			assert.NotEmpty(t, p.Text)
		})
	}
}

func TestANewPartNeedsItsBOMLine(t *testing.T) {
	d := portsDrawing("A1 R2 R9 J1 R11", "10k", "A1.1 R2.1", "R2.2 R9.1 J1.1 R11.1", "A1.6", "R9.2", "R11.2")
	d.Parts[4].Value = "330"

	t.Run("a line given", func(t *testing.T) {
		p := propose(t, controller(t), ports, d, map[string]string{"R11": pullLineID})

		assert.Empty(t, p.Blocked)
		assert.Equal(t, []string{
			"add R11 on BOM line " + pullLineID + ` ("A line"), with the value 330`,
			"net OUT: gain R11.1",
			"list R11.2 as unconnected",
		}, p.Changes)
		parts := circuit.Parse(p.Text).Parts
		require.Len(t, parts, 5)
		assert.Equal(t, pullLineID, parts[4].BOMLine)
	})
	t.Run("none given", func(t *testing.T) {
		p := propose(t, controller(t), ports, d, nil)

		assert.Equal(t, circuit.Proposal{Blocked: []string{"R11 is new, and needs a line of the bill of materials"}}, p)
	})
}

func TestAcceptingAMatchingDrawing(t *testing.T) {
	p := propose(t, buffer(t, fivePins()), intended, drawing(boardRefs, sameNets()...), nil)

	assert.Equal(t, circuit.Proposal{}, p)
}

func TestAcceptingJoinedAndSplitNets(t *testing.T) {
	for _, tc := range []struct {
		change string
		nets   []string
		says   []string
	}{
		{
			"IN1 and IN2 joined",
			changed([]string{"A1.1 U1.2 R2.1", "A1.2 U1.5 R3.1"}, "A1.1 U1.2 R2.1 A1.2 U1.5 R3.1"),
			[]string{"net IN1: gain A1.2, U1.2A and R3.1", "remove net IN2, which loses A1.2, U1.2A and R3.1"},
		},
		{
			"IN1 split",
			changed([]string{"A1.1 U1.2 R2.1", "R2.2"}, "A1.1 U1.2", "R2.1 R2.2"),
			[]string{
				"net IN1: lose R2.1",
				"add net NET_R2_1 with R2.1 and R2.2; the name is sparky's own, for you to rename",
				"no longer list R2.2 as unconnected",
			},
		},
	} {
		t.Run(tc.change, func(t *testing.T) {
			p := propose(t, buffer(t, fivePins()), intended, drawing(boardRefs, tc.nets...), nil)

			assert.Empty(t, p.Blocked)
			assert.Equal(t, tc.says, p.Changes)
		})
	}
}

func TestAcceptingLeavesANetOfOnePinThatIsDrawnAlone(t *testing.T) {
	text := strings.Replace(ports, "unconnected: [A1.GP4, ", "  SPARE: [A1.GP4]\nunconnected: [", 1)
	d := portsDrawing("A1 R2 R9 J1", "4.7k", "A1.1 R2.1", "R2.2 R9.1 J1.1", "A1.6", "R9.2")

	p := propose(t, controller(t), text, d, nil)

	assert.Empty(t, p.Blocked)
	assert.Equal(t, []string{"give R2 value 4.7k in place of 10k"}, p.Changes)
	assert.Equal(t, strings.Replace(text, "value: 10k", "value: 4.7k", 1), string(p.Text))
}

func TestAcceptingNamesANewNetWithANameNotTaken(t *testing.T) {
	text := strings.Replace(intended, "IN2:", "NET_R2_1:", 1)
	text = strings.Replace(text, "GROUND:", "NET_R2_1_2:", 1)
	nets := changed([]string{"A1.1 U1.2 R2.1", "R2.2"}, "A1.1 U1.2", "R2.1 R2.2")

	p := propose(t, buffer(t, fivePins()), text, drawing(boardRefs, nets...), nil)

	assert.Empty(t, p.Blocked)
	assert.Equal(t, []string{
		"net IN1: lose R2.1",
		"add net NET_R2_1_3 with R2.1 and R2.2; the name is sparky's own, for you to rename",
		"no longer list R2.2 as unconnected",
	}, p.Changes)
	want := strings.Replace(text, "[A1.1, U1.1A, R2.1]", "[A1.1, U1.1A]", 1)
	want = strings.Replace(want, "J1.2]\n", "J1.2]\n  NET_R2_1_3: [R2.1, R2.2]\n", 1)
	want = strings.Replace(want, "R2.2, R3.2", "R3.2", 1)
	assert.Equal(t, want, string(p.Text))
}

func TestAcceptingTakesAwayAValueTheDrawingDoesNotGive(t *testing.T) {
	d := portsDrawing("A1 R2 R9 J1", "", "A1.1 R2.1", "R2.2 R9.1 J1.1", "A1.6", "R9.2")

	p := propose(t, controller(t), ports, d, nil)

	assert.Empty(t, p.Blocked)
	assert.Equal(t, []string{"take away R2's value 10k, as the drawing gives it none"}, p.Changes)
	assert.Equal(t, strings.Replace(ports, "{line: "+pullLineID+", value: 10k}", "{line: "+pullLineID+"}", 1), string(p.Text))
}

func TestAcceptingASharedName(t *testing.T) {
	t.Run("moved whole", func(t *testing.T) {
		nets := changed([]string{"U1.7 U1.8 J1.2", "A1.1 U1.2 R2.1"}, "A1.1 U1.2 R2.1 U1.7 U1.8", "J1.2")

		p := propose(t, buffer(t, fivePins()), intended, drawing(boardRefs, nets...), nil)

		assert.Empty(t, p.Blocked)
		assert.Equal(t, []string{
			"net IN1: gain U1.GND",
			"remove net GROUND, which loses U1.GND and J1.2",
			"list J1.2 as unconnected",
		}, p.Changes)
	})
	t.Run("moved in part", func(t *testing.T) {
		nets := changed([]string{"U1.7 U1.8 J1.2"}, "U1.7 J1.2", "U1.8")

		p := propose(t, buffer(t, fivePins()), intended, drawing(boardRefs, nets...), nil)

		require.Len(t, p.Blocked, 1)
		assert.Contains(t, p.Blocked[0], "U1.GND is pins 7 and 8")
		assert.Empty(t, p.Changes)
		assert.Empty(t, p.Text)
	})
}

func TestAcceptingANewPartWhosePinsGoByName(t *testing.T) {
	nets := []string{"U2.2 A1.1 U1.2 R2.1", "A1.2 U1.5 R3.1", "U1.7 U1.8 J1.2 U2.7 U2.8",
		"A1.30", "U1.3", "R2.2", "R3.2", "J1.1", "U2.3", "U2.5"}
	lines := map[string]string{"U2": bufferLineID}
	d := drawing(boardRefs+" U2", nets...)
	d.Parts[5].Value = "74HC125"

	p := propose(t, buffer(t, fivePins()), intended, d, lines)

	assert.Empty(t, p.Blocked)
	assert.Equal(t, []string{
		"add U2 on BOM line " + bufferLineID + ` ("A line"); its value in the drawing, "74HC125", isn't written`,
		"net IN1: gain U2.1A",
		"net GROUND: gain U2.GND",
		"list U2.1Y and U2.2A as unconnected",
	}, p.Changes)
	assert.NotContains(t, string(p.Text), "74HC125")
}

func TestAcceptingSaysAllThatStandsInTheWay(t *testing.T) {
	d := drawing(boardRefs+" R11", append(sameNets(), "U1.15", "R2.2 A1.30")...)

	p := propose(t, buffer(t, fivePins()), intended, d, map[string]string{"R2": pullLineID, "R11": bufferPartID})

	said := strings.Join(p.Blocked, "\n")
	assert.Len(t, p.Blocked, 5)
	assert.Contains(t, said, "R11 needs a BOM line")
	assert.Contains(t, said, "given for R2, which isn't a new part")
	assert.Contains(t, said, "R2.2 is on more than one net")
	assert.Contains(t, said, "A1.30 is on more than one net")
	assert.Contains(t, said, "U1's pin 15 can't be written")
	assert.Empty(t, p.Text)
}

func TestAcceptingKeepsComments(t *testing.T) {
	text := "# the board\n" + strings.Replace(ports, "value: 10k}", "value: 10k} # pull-up", 1)

	p := propose(t, controller(t), text, portsDrawing("A1 R2 R9 J1", "4.7k", "A1.1 R2.1", "R2.2 R9.1 J1.1", "A1.6", "R9.2"), nil)

	assert.Equal(t, strings.Replace(text, "value: 10k", "value: 4.7k", 1), string(p.Text))
}
