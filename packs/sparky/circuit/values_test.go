package circuit_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/andycondon/loremason/packs/sparky/circuit"
)

// valued is intended with a value for R2.
func valued(value string) string {
	return strings.Replace(intended, "R2: "+pullLineID, fmt.Sprintf("R2: {line: %s, value: %q}", pullLineID, value), 1)
}

// drawnWith is the drawing that matches intended, with a value for a part.
func drawnWith(ref, value string) circuit.Drawing {
	d := drawing(boardRefs, sameNets()...)
	for i := range d.Parts {
		if d.Parts[i].Ref == ref {
			d.Parts[i].Value = value
		}
	}
	return d
}

func TestTheSameValueMayBeWrittenAnotherWay(t *testing.T) {
	for _, tc := range []struct {
		intended, drawn string
		passes          bool
	}{
		{"330", "330", true},
		{"330", "330 ohm", true},
		{"10k", "10 kΩ", true},
		{"0.1uF", "100 nF", true},
		{"4k7", "4.7k", true},
		{"330", "330k", false},
		{"10k", "100k", false},
		{"1 mΩ", "1 MΩ", false},
		{"0.1uF", "0.1 ohm", false},
		{"red LED", "blue LED", false},
	} {
		t.Run(tc.intended+" and "+tc.drawn, func(t *testing.T) {
			said := compare(t, buffer(t, fivePins()), valued(tc.intended), drawnWith("R2", tc.drawn))

			if tc.passes {
				assert.Empty(t, said)
				return
			}
			assert.Equal(t, []string{fmt.Sprintf("R2's value is %q in the intended circuit and %q in the drawing",
				tc.intended, tc.drawn)}, said)
		})
	}
}

func TestEachRuleOfTheSameValue(t *testing.T) {
	w := buffer(t, fivePins())
	for _, tc := range []struct {
		intended, drawn string
		same            bool
	}{
		// space, text and numbers
		{" 10k ", "10k", true},
		{"Port 1", " Port 1 ", true},
		{"010", "10", true},
		{"4.70k", "4700", true},
		{"0.1", "0.10000000000000000001", false},
		// prefixes
		{"1000p", "1n", true},
		{"1uF", "1000000 pF", true},
		{"1u", "1\u00b5", true},
		{"1u", "1\u03bc", true},
		{"10K", "10 k", true},
		{"1G", "1000M ohm", false}, // 1G has no known unit
		{"1G ohm", "1000M", true},
		{"1000 mohm", "1", true},
		{"1m", "1M", false},
		{"1mF", "1MF", false},
		{"1P", "1p", false},
		// units
		{"5 ohms", "5Ohm", true},
		{"5 Ohms", "5\u03a9", true},
		{"5 \u2126", "5R", true},
		{"5 R", "5", false},
		{"5 OHM", "5", false},
		{"5kR", "5k", false},
		{"1 H", "1000mH", true},
		{"1 kHz", "1000Hz", true},
		{"5 V", "5000mV", true},
		{"2 A", "2000mA", true},
		{"1 W", "1000mW", true},
		{"5V", "5A", false},
		{"5F", "5H", false},
		{"5 hz", "5Hz", false},
		// a prefix or R for the point
		{"4R7", "4.7", true},
		{"4R7", "4.7 ohm", true},
		{"4u7F", "4.7uF", true},
		{"4M7", "4700k", true},
		{"4m7", "4.7m", false},
		{"4m7", "4.7 mohm", false},
		{"4k 7", "4.7k", false},
		{"4.5k7", "4.57k", false},
		{"4R7F", "4.7F", false},
		// a prefix for the point needs a unit that no part name ends in
		{"4u7H", "4.7uH", true},
		{"4m7 ohm", "4.7 mohm", true},
		{"4m7Hz", "4.7mHz", true},
		{" 1n5400", "1n5400 ", true},
		{"1n5400", "1n540", false},
		{"2n3900", "2n390", false},
		{"2n2220A", "2n222A", false},
		{"1n5400 50V", "1n540 50V", false},
		// space that isn't ASCII
		{"10\u00a0k", "10k", true},
		{"10k\u00a0ohm", "10k", true},
		{"1000uF\u00a016V", "1000uF 16V", true},
		// no unit
		{"100n", "0.1u", true},
		{"100n", "100nF", false},
		{"100n", "100 nohm", false},
		// several in a row
		{"1000uF 16V", "1000 uF 16 V", true},
		{"1000uF 16V", "1mF  16V", true},
		{"1000uF 16V", "1000uF 25V", false},
		{"1000uF 16V", "16V 1000uF", false},
		{"1000uF 16V", "1000uF", false},
		{"10k 5", "10000 5", false},
		{"1 000 ohm", "1 0 ohm", false},
		{"1000uF16V", "1000uF 16V", false},
		// text
		{"4,7k", "4.7k", false},
		{".1uF", "0.1uF", false},
		{"10k 1%", "10000 1%", false},
		{"1N5819", "1n5819", false},
		{"-5V", "5V", false},
		{"Header", "header", false},
	} {
		t.Run(tc.intended+" and "+tc.drawn, func(t *testing.T) {
			said := compare(t, w, valued(tc.intended), drawnWith("R2", tc.drawn))

			assert.Equal(t, tc.same, len(said) == 0, said)
		})
	}
}

func TestTheDrawingLeavesAValueEmpty(t *testing.T) {
	said := compare(t, buffer(t, fivePins()), valued("10k"), drawnWith("R2", ""))

	assert.Equal(t, []string{`R2's value is "10k" in the intended circuit, and the drawing gives it none`}, said)
}

func TestTheIntendedCircuitGivesAPartNoValue(t *testing.T) {
	text := strings.Replace(intended, "parts:\n", "parts:\n  D3: "+pullLineID+"\n", 1)
	d := drawing(boardRefs+" D3", sameNets()...)
	d.Parts[len(d.Parts)-1].Value = "Indicator"

	assert.Empty(t, compare(t, buffer(t, fivePins()), text, d))
}

func TestAPartInOnlyOneOfTheTwoGetsNoValueSentence(t *testing.T) {
	text := strings.Replace(intended, "parts:\n", "parts:\n  R9: {line: "+pullLineID+", value: 1k}\n", 1)
	d := drawing(boardRefs+" R8", sameNets()...)
	d.Parts[len(d.Parts)-1].Value = "2k"

	said := compare(t, buffer(t, fivePins()), text, d)

	assert.Equal(t, []string{"R9 is missing from the drawing", "R8 is missing from the intended circuit"}, said)
}

func TestValuesComeAfterMissingPartsAndBeforeNets(t *testing.T) {
	text := strings.Replace(valued("10k"), "parts:\n", "parts:\n  R9: "+pullLineID+"\n", 1)
	text = strings.Replace(text, "R3: "+pullLineID, "R3: {line: "+pullLineID+", value: 2k}", 1)
	d := drawing(boardRefs, changed([]string{"A1.1 U1.2 R2.1"}, "U1.2 R2.1", "A1.1")...)

	said := compare(t, buffer(t, fivePins()), text, d)

	assert.Equal(t, []string{
		"R9 is missing from the drawing",
		`R2's value is "10k" in the intended circuit, and the drawing gives it none`,
		`R3's value is "2k" in the intended circuit, and the drawing gives it none`,
		"net IN1: the drawing leaves A1.1 off the net",
	}, said)
}
