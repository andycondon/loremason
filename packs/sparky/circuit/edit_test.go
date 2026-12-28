package circuit_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/sparky/circuit"
)

func part(c *circuit.Circuit, ref, line, value string) {
	for i, p := range c.Parts {
		if p.Ref == ref {
			c.Parts[i].BOMLine, c.Parts[i].Value = line, value
			return
		}
	}
	c.Parts = append(c.Parts, circuit.Part{Ref: ref, BOMLine: line, Value: value})
}

func unpart(c *circuit.Circuit, ref string) {
	c.Parts = slices.DeleteFunc(c.Parts, func(p circuit.Part) bool { return p.Ref == ref })
}

func pin(written string) circuit.Pin {
	ref, name, _ := strings.Cut(written, ".")
	return circuit.Pin{Part: ref, Name: name}
}

// net gives a net these pins, and takes the net away when there are none.
func net(c *circuit.Circuit, name string, pins ...string) {
	n := circuit.Net{Name: name}
	for _, p := range pins {
		n.Pins = append(n.Pins, pin(p))
	}
	i := slices.IndexFunc(c.Nets, func(o circuit.Net) bool { return o.Name == name })
	switch {
	case i < 0:
		c.Nets = append(c.Nets, n)
	case len(pins) == 0:
		c.Nets = slices.Delete(c.Nets, i, i+1)
	default:
		c.Nets[i] = n
	}
}

func unconnected(c *circuit.Circuit, pins ...string) {
	c.Unconnected = nil
	for _, p := range pins {
		c.Unconnected = append(c.Unconnected, pin(p))
	}
}

func rewritten(t *testing.T, before string, change func(*circuit.Circuit)) string {
	t.Helper()
	want := circuit.Parse([]byte(before))
	require.Empty(t, want.Faults)
	change(&want)
	got, err := circuit.Rewrite([]byte(before), want)
	require.NoError(t, err)
	return string(got)
}

const editBoard = `# The board.
parts:
  U1: bom_reg   # the regulator
  # pull-ups
  R1: {line: bom_res, value: 10k}  # U1.OUT
  C1:
    line: bom_cap
    value: "100n"  # was 1u
nets:
  VCC: [U1.OUT, R1.1]   # power, R1.1
  GND:
    - U1.GND   # ground
    - C1.2
  SDA: [R1.2,
        U1.SDA, # data
        C1.1]
unconnected: [U1.NC]
`

func TestRewriteChangesOnlyWhatItMust(t *testing.T) {
	tests := []struct {
		name     string
		change   func(*circuit.Circuit)
		old, new string // the one stretch of editBoard that changes
	}{
		{
			"a scalar part is given another BOM line",
			func(c *circuit.Circuit) { part(c, "U1", "bom_reg2", "") },
			"U1: bom_reg ", "U1: bom_reg2 ",
		},
		{
			"a scalar part is given a first value",
			func(c *circuit.Circuit) { part(c, "U1", "bom_reg", "3V3") },
			"U1: bom_reg ", "U1: {line: bom_reg, value: 3V3} ",
		},
		{
			"a part in braces is given another value",
			func(c *circuit.Circuit) { part(c, "R1", "bom_res", "4k7") },
			"value: 10k}", "value: 4k7}",
		},
		{
			"a part in braces loses its value",
			func(c *circuit.Circuit) { part(c, "R1", "bom_res", "") },
			"{line: bom_res, value: 10k}", "{line: bom_res}",
		},
		{
			"a quoted value stays quoted",
			func(c *circuit.Circuit) { part(c, "C1", "bom_cap", "1u") },
			`"100n"`, `"1u"`,
		},
		{
			"a block part loses its value and the comment on its line",
			func(c *circuit.Circuit) { part(c, "C1", "bom_cap", "") },
			"    value: \"100n\"  # was 1u\n", "",
		},
		{
			"a new part with a value",
			func(c *circuit.Circuit) { part(c, "R11", "bom_res", "10k") },
			"# was 1u\n", "# was 1u\n  R11: {line: bom_res, value: 10k}\n",
		},
		{
			"a new part follows a block neighbour",
			func(c *circuit.Circuit) { part(c, "C2", "bom_cap", "") },
			"# was 1u\n", "# was 1u\n  C2:\n    line: bom_cap\n",
		},
		{
			"a removed part takes its line's comment and no other",
			func(c *circuit.Circuit) { unpart(c, "R1") },
			"  R1: {line: bom_res, value: 10k}  # U1.OUT\n", "",
		},
		{
			"a removed block part",
			func(c *circuit.Circuit) { unpart(c, "C1") },
			"  C1:\n    line: bom_cap\n    value: \"100n\"  # was 1u\n", "",
		},
		{
			"a pin added to a list on one line",
			func(c *circuit.Circuit) { net(c, "VCC", "U1.OUT", "R1.1", "C1.3") },
			"R1.1]", "R1.1, C1.3]",
		},
		{
			"a pin taken off a list on one line",
			func(c *circuit.Circuit) { net(c, "VCC", "R1.1") },
			"[U1.OUT, R1.1]", "[R1.1]",
		},
		{
			"a pin added to a list of dashes",
			func(c *circuit.Circuit) { net(c, "GND", "U1.GND", "C1.2", "R1.3") },
			"    - C1.2\n", "    - C1.2\n    - R1.3\n",
		},
		{
			"a pin taken off a list of dashes",
			func(c *circuit.Circuit) { net(c, "GND", "C1.2") },
			"    - U1.GND   # ground\n", "",
		},
		{
			"a pin added to a list over several lines",
			func(c *circuit.Circuit) { net(c, "SDA", "R1.2", "U1.SDA", "C1.1", "U1.IO") },
			"C1.1]", "C1.1,\n        U1.IO]",
		},
		{
			"the last pin of a list over several lines goes",
			func(c *circuit.Circuit) { net(c, "SDA", "R1.2", "U1.SDA") },
			"U1.SDA, # data\n        C1.1]", "U1.SDA # data\n        ]",
		},
		{
			"a middle pin of a list over several lines goes with its comment",
			func(c *circuit.Circuit) { net(c, "SDA", "R1.2", "C1.1") },
			"        U1.SDA, # data\n", "",
		},
		{
			"the first pin of a list over several lines goes",
			func(c *circuit.Circuit) { net(c, "SDA", "U1.SDA", "C1.1") },
			"[R1.2,", "[",
		},
		{
			"a pin name with spaces and brackets is quoted inside brackets",
			func(c *circuit.Circuit) { net(c, "VCC", "U1.OUT", "R1.1", "U1.1OE (overbar)", "U1.A[0]") },
			"R1.1]", `R1.1, U1.1OE (overbar), "U1.A[0]"]`,
		},
		{
			"a new net follows the last one's layout",
			func(c *circuit.Circuit) { net(c, "SCL", "U1.SCL", "R1.4") },
			"C1.1]\n", "C1.1]\n  SCL: [U1.SCL, R1.4]\n",
		},
		{
			"a removed net",
			func(c *circuit.Circuit) { net(c, "GND") },
			"  GND:\n    - U1.GND   # ground\n    - C1.2\n", "",
		},
		{
			"a pin added to unconnected",
			func(c *circuit.Circuit) { unconnected(c, "U1.NC", "U1.EN") },
			"[U1.NC]", "[U1.NC, U1.EN]",
		},
		{
			"unconnected ends up empty",
			func(c *circuit.Circuit) { unconnected(c) },
			"[U1.NC]", "[]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, 1, strings.Count(editBoard, tt.old))
			assert.Equal(t, strings.Replace(editBoard, tt.old, tt.new, 1), rewritten(t, editBoard, tt.change))
		})
	}
}

func TestRewriteOtherLayouts(t *testing.T) {
	tests := []struct {
		name          string
		before, after string
		change        func(*circuit.Circuit)
	}{
		{
			"whole sections in braces",
			"parts: {U1: bom_a, R1: {line: bom_r}} # all\nnets: {A: [U1.1, R1.1]}\n",
			"parts: {U1: bom_a, C1: {line: bom_c, value: 1u}} # all\nnets: {A: [U1.1, R1.1], B: [C1.1]}\n",
			func(c *circuit.Circuit) {
				unpart(c, "R1")
				part(c, "C1", "bom_c", "1u")
				net(c, "B", "C1.1")
			},
		},
		{
			"sections that aren't there",
			"parts:\n    U1: bom_a # one\n",
			"parts:\n    U1: bom_a # one\nnets:\n    A: [U1.1]\nunconnected:\n    - U1.2\n",
			func(c *circuit.Circuit) {
				net(c, "A", "U1.1")
				unconnected(c, "U1.2")
			},
		},
		{
			"sections that end up empty",
			"parts:\n  U1: bom_a\nnets:\n  A: [U1.1]\nunconnected:\n  - U1.2 # spare\n",
			"parts:\n  U1: bom_a\nnets:\nunconnected:\n",
			func(c *circuit.Circuit) {
				net(c, "A")
				unconnected(c)
			},
		},
		{
			"a section with no value",
			"parts:\n  U1: bom_a\nnets: # none yet\nunconnected: ~\n",
			"parts:\n  U1: bom_a\nnets: # none yet\n  A: [U1.1]\nunconnected:\n  - U1.2\n",
			func(c *circuit.Circuit) {
				net(c, "A", "U1.1")
				unconnected(c, "U1.2")
			},
		},
		{
			"a pin on the opening line goes with the line's comment",
			"parts:\n  U1: bom_a\nnets:\n  A: [U1.1, # one\n    U1.2]\n",
			"parts:\n  U1: bom_a\nnets:\n  A: [\n    U1.2]\n",
			func(c *circuit.Circuit) { net(c, "A", "U1.2") },
		},
		{
			"a new net with a dash for each pin",
			"parts:\n  U1: bom_a\nnets:\n  A:\n  - U1.1\n",
			"parts:\n  U1: bom_a\nnets:\n  A:\n  - U1.1\n  B:\n  - U1.2\n  - U1.3\n",
			func(c *circuit.Circuit) { net(c, "B", "U1.2", "U1.3") },
		},
		{
			"a new net with its pins on their own lines",
			"parts:\n  U1: bom_a\nnets:\n  A: [\n    U1.1,\n  ]\n",
			"parts:\n  U1: bom_a\nnets:\n  A: [\n    U1.1,\n    U1.4,\n  ]\n  B: [\n    U1.2,\n    U1.3\n  ]\n",
			func(c *circuit.Circuit) {
				net(c, "A", "U1.1", "U1.4")
				net(c, "B", "U1.2", "U1.3")
			},
		},
		{
			"Windows line endings, a byte order mark and no last newline",
			"\ufeffparts:\r\n  U1: bom_a\r\nnets:\r\n  A:\r\n    - U1.1\r\n    - U1.2",
			"\ufeffparts:\r\n  U1: bom_a\r\n  R1: bom_r\r\nnets:\r\n  A:\r\n    - U1.1\r\n    - R1.1",
			func(c *circuit.Circuit) {
				part(c, "R1", "bom_r", "")
				net(c, "A", "U1.1", "R1.1")
			},
		},
		{
			"the only part is replaced",
			"parts:\n  U1: {line: bom_a}\n",
			"parts:\n  U2: {line: bom_a}\n",
			func(c *circuit.Circuit) {
				unpart(c, "U1")
				part(c, "U2", "bom_a", "")
			},
		},
		{
			"a part with no BOM line is given a value",
			"parts:\n  U1:\n  R1: {line: bom_r, value: }\n",
			"parts:\n  U1: {value: x}\n  R1: {line: bom_r, value: \"null\"}\n",
			func(c *circuit.Circuit) {
				part(c, "U1", "", "x")
				part(c, "R1", "bom_r", "null")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.after, rewritten(t, tt.before, tt.change))
		})
	}
}

func TestRewriteKeepsTheBytesOfAnUnchangedCircuit(t *testing.T) {
	want := circuit.Parse([]byte(editBoard))
	slices.Reverse(want.Parts)
	slices.Reverse(want.Nets)

	got, err := circuit.Rewrite([]byte(editBoard), want)

	require.NoError(t, err)
	assert.Equal(t, editBoard, string(got))
}

func TestRewriteRefusesALayoutItCantEdit(t *testing.T) {
	before := "parts:\n  U1: >-\n    bom_a\n"
	want := circuit.Parse([]byte(before))
	part(&want, "U1", "bom_b", "")

	got, err := circuit.Rewrite([]byte(before), want)

	assert.ErrorContains(t, err, "sparky can't make this change in the file: part U1")
	assert.Nil(t, got)
}
