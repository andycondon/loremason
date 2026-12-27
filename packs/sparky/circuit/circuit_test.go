package circuit_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/sparky/circuit"
)

func TestParseReadsBothFormsOfAPart(t *testing.T) {
	c := circuit.Parse([]byte(`---
parts:
  U1: bom_aaaaaa
  R2: {line: bom_bbbbbb, value: 330}
  R3:
    line: bom_bbbbbb
    value: 0.10
  R4:
  R5: {value: 10k}
nets:
  SIGNAL: [U1.1A, R2.1]
  POWER:
    - A1.3V3 (OUT)
    - J1.-
    - A1.GND / AGND
    - U1.1.2
unconnected: [U1.1OE (overbar)]
`))

	assert.Empty(t, c.Faults)
	assert.Equal(t, []circuit.Part{
		{Ref: "U1", BOMLine: "bom_aaaaaa", At: 3},
		{Ref: "R2", BOMLine: "bom_bbbbbb", Value: "330", At: 4},
		{Ref: "R3", BOMLine: "bom_bbbbbb", Value: "0.10", At: 5},
		{Ref: "R4", At: 8},
		{Ref: "R5", Value: "10k", At: 9},
	}, c.Parts)
	assert.Equal(t, []circuit.Net{
		{Name: "SIGNAL", At: 11, Pins: []circuit.Pin{{Part: "U1", Name: "1A", At: 11}, {Part: "R2", Name: "1", At: 11}}},
		{Name: "POWER", At: 12, Pins: []circuit.Pin{
			{Part: "A1", Name: "3V3 (OUT)", At: 13},
			{Part: "J1", Name: "-", At: 14},
			{Part: "A1", Name: "GND / AGND", At: 15},
			{Part: "U1", Name: "1.2", At: 16},
		}},
	}, c.Nets)
	assert.Equal(t, []circuit.Pin{{Part: "U1", Name: "1OE (overbar)", At: 17}}, c.Unconnected)
}

func TestParseFaults(t *testing.T) {
	const part = "parts: {U1: bom_aaaaaa}\n"
	for _, tc := range []struct {
		name, text string
		at         int
		says       string
	}{
		{"not YAML", "parts:\n  U1: [\n", 2, "the file isn't valid YAML"},
		{"not a map", "- U1\n", 1, "the file must be a list of `field: value` lines"},
		{"a part twice", "parts:\n  U1: bom_aaaaaa\n  U1: bom_bbbbbb\n", 3, "`U1` appears twice"},
		{"a second document", part + "---\nnets: {}\n", 2, "a second YAML document"},
		{"an unknown key", part + "net: {}\n", 2, "did you mean `nets`?"},
		{"parts misspelled", "part: {U1: bom_aaaaaa}\n", 1, "did you mean `parts`?"},
		{"the selected part", "parts:\n  U1:\n    line: bom_aaaaaa\n    part: part_cccccc\n", 4, "U1: `part` isn't a key of a part"},
		{"an empty file", "", 1, "lists no parts"},
		{"no parts", "nets: {}\n", 1, "lists no parts"},
		{"empty parts", "nets: {}\nparts: {}\n", 2, "lists no parts"},
		{"parts as a list", "parts:\n  - U1: bom_aaaaaa\n", 1, "`parts` must be a map"},
		{"a part as a list", "parts:\n  U1: [bom_aaaaaa]\n", 2, "U1: write its BOM line's ID"},
		{"a value as a list", "parts:\n  U1: {line: bom_aaaaaa, value: [1]}\n", 2, "U1: write `value` as one value"},
		{"nets as a list", part + "nets:\n  - [U1.1]\n", 2, "`nets` must be a map"},
		{"a net that is one pin", part + "nets:\n  SIGNAL: U1.1\n", 3, "net SIGNAL must be a list of pins"},
		{"a net with nothing", part + "nets:\n  SIGNAL:\n", 3, "net SIGNAL has no pins"},
		{"a net with an empty list", part + "nets:\n  A: []\n", 3, "net A has no pins"},
		{"unconnected as a map", part + "unconnected: {U1: 1}\n", 2, "`unconnected` must be a list of pins"},
		{"a pin as a map", part + "unconnected:\n  - U1: 1A\n", 3, "write each pin as `<part>.<pin>`"},
		{"a pin with no dot", part + "unconnected:\n  - U1\n", 3, "`U1` isn't a pin"},
		{"a pin with no part", part + "unconnected:\n  - .1A\n", 3, "`.1A` isn't a pin"},
		{"a pin with no name", part + "unconnected:\n  - U1.\n", 3, "`U1.` isn't a pin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := circuit.Parse([]byte(tc.text))

			require.Len(t, c.Faults, 1)
			assert.Equal(t, tc.at, c.Faults[0].At)
			assert.Contains(t, c.Faults[0].Text, tc.says)
		})
	}
}
