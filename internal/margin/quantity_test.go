package margin

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// ---- ParseQuantity ----

func TestParseQuantity(t *testing.T) {
	tests := []struct {
		in     string
		value  float64
		unit   Unit
		prefix string
		number float64
	}{
		{"4.5 V", 4.5, Volt, "", 4.5},
		{"4.5V", 4.5, Volt, "", 4.5},
		{"4 A", 4, Amp, "", 4},
		{"30 mohm", 0.03, Ohm, "m", 30},
		{"30mohm", 0.03, Ohm, "m", 30},
		{"30 mΩ", 0.03, Ohm, "m", 30},
		{"2 ohm", 2, Ohm, "", 2},
		{"2 Ω", 2, Ohm, "", 2},
		{"2 Ω", 2, Ohm, "", 2}, // the ohm sign
		{"59.2 mV", 0.0592, Volt, "m", 59.2},
		{"25 uA", 25e-6, Amp, "u", 25},
		{"25 µA", 25e-6, Amp, "u", 25}, // the micro sign
		{"25 μA", 25e-6, Amp, "u", 25},
		{"2 kohm", 2000, Ohm, "k", 2},
		{"  0.11 V ", 0.11, Volt, "", 0.11},
		{"-0.5 V", -0.5, Volt, "", -0.5}, // a negative is the check's to refuse
	}
	for _, tc := range tests {
		q, err := ParseQuantity(tc.in)
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if q.Value != tc.value || q.Unit != tc.unit || q.Prefix != tc.prefix || q.Number != tc.number {
			t.Errorf("%q: got %+v, want value %v unit %v prefix %q number %v", tc.in, q, tc.value, tc.unit, tc.prefix, tc.number)
		}
	}
}

func TestParseQuantityRefusesWhatItCannotRead(t *testing.T) {
	for _, in := range []string{"4.5 W", "V", "", "ohm", "5 Mohm", "5 MV", "4.5", "4.5 v", "1 2 V", "5 mm", "5 volts"} {
		_, err := ParseQuantity(in)
		if err == nil {
			t.Errorf("%q: want an error", in)
			continue
		}
		if !strings.Contains(err.Error(), "write a number and V, A or ohm, such as 4.5 V or 30 mohm") {
			t.Errorf("%q: the error doesn't say what was expected: %v", in, err)
		}
	}
}

// ---- Below and String ----

func TestBelow(t *testing.T) {
	q := func(s string) Quantity {
		v, err := ParseQuantity(s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if !Below(q("4.361 V"), q("4.5 V")) {
		t.Error("4.361 V is below 4.5 V")
	}
	if Below(q("4.5 V"), q("4.361 V")) {
		t.Error("4.5 V isn't below 4.361 V")
	}
	if Below(q("4.5 V"), q("4.5 V")) {
		t.Error("equal isn't below")
	}
	a := Quantity{Value: 4.5 - 5e-10, Unit: Volt}
	if Below(a, q("4.5 V")) {
		t.Error("a difference within 1e-9 counts as equal")
	}
	b := Quantity{Value: 4.5 - 2e-9, Unit: Volt}
	if !Below(b, q("4.5 V")) {
		t.Error("a difference past 1e-9 is below")
	}
}

func TestStringPicksThePrefix(t *testing.T) {
	tests := []struct {
		q    Quantity
		want string
	}{
		{Quantity{Value: 0.0148, Unit: Ohm}, "14.8 mohm"},
		{Quantity{Value: 0.0592, Unit: Volt}, "59.2 mV"},
		{Quantity{Value: 4.361, Unit: Volt}, "4.361 V"},
		{Quantity{Value: 4, Unit: Amp}, "4 A"},
		{Quantity{Value: 4.75 - 0.39 - 4.5 + 4.5, Unit: Volt}, "4.36 V"},
		{Quantity{Value: 4.5 - (4.75 - 0.11 - 0.12 - 0.08 - 0.02 - 0.0592), Unit: Volt}, "139.2 mV"},
		{Quantity{Value: 25e-6, Unit: Amp}, "25 uA"},
		{Quantity{Value: 2000, Unit: Ohm}, "2 kohm"},
		{Quantity{Value: 0.99996, Unit: Volt}, "1 V"},
		{Quantity{Value: -0.0592, Unit: Volt}, "-59.2 mV"},
		{Quantity{Value: 0, Unit: Volt}, "0 V"},
		{Quantity{Value: 0, Unit: Amp}, "0 A"},
		{Quantity{Value: 0, Unit: Ohm}, "0 ohm"},
	}
	for _, tc := range tests {
		if got := tc.q.String(); got != tc.want {
			t.Errorf("%v: got %q, want %q", tc.q.Value, got, tc.want)
		}
	}
}

// ---- Reading a rating cell ----

func TestCellQuantities(t *testing.T) {
	tests := []struct {
		cell string
		want []string // unit, prefix and number of each token, as "ohm m 30"
	}{
		{"30 milliohm max", []string{"ohm m 30"}},
		{"30 mOhm", []string{"ohm m 30"}},
		{"30 m ohm", []string{"ohm m 30"}},
		{"30 MΩ", []string{"ohm M 30"}},
		{"30 megohm min", []string{"ohm M 30"}},
		{"2 kilohm", []string{"ohm k 2"}},
		{"2 kΩ", []string{"ohm k 2"}},
		{"max +-25 mA", []string{"A m 25"}},
		{"±25 µA", []string{"A u 25"}},
		{"25 microamp", []string{"A u 25"}},
		{"5 Adc", []string{"A  5"}},
		{"5 Aac", []string{"A  5"}},
		{"250 VAC", []string{"V  250"}},
		{"250 Vdc", []string{"V  250"}},
		{"5 volts", []string{"V  5"}},
		{"1,000 ohm", []string{"ohm  1000"}},
		{".5 V", []string{"V  0.5"}},
		{"-0.5 to 7 V", []string{"V  0.5", "V  7"}},
		{"4.5 to 5.5 V", []string{"V  4.5", "V  5.5"}},
		{"4.5-5.5 V", []string{"V  4.5", "V  5.5"}},
		{"10 mV or 2 V", []string{"V m 10", "V  2"}},
		{"3 A at 5 V", []string{"A  3", "V  5"}},
		{"1 to 10 mA", []string{"A m 1", "A m 10"}},
		{"TA = 25 C", nil},
		{"4.5 to 5.5", nil},
		{"Supply voltage", nil},
		{"25 mAh", nil},
		{"none", nil},
	}
	for _, tc := range tests {
		var got []string
		for _, q := range cellQuantities(tc.cell) {
			got = append(got, fmt.Sprintf("%s %s %g", q.Unit.symbol(), q.Prefix, q.Number))
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.cell, got, tc.want)
		}
	}
}

func TestCellQuantityValues(t *testing.T) {
	got := cellQuantities("30 MΩ")
	if len(got) != 1 || got[0].Value != 30e6 {
		t.Errorf("30 MΩ: %+v", got)
	}
}
