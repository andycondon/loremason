package margin

import (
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

func TestCellNumbers(t *testing.T) {
	tests := []struct {
		cell string
		want []float64
	}{
		{"+-25 mA", []float64{25}},
		{"±25 mA", []float64{25}},
		{"4.5-5.5 V", []float64{4.5, 5.5}},
		{"-0.5 to 7 V", []float64{-0.5, 7}},
		{"30 milliohm max", []float64{30}},
		{"4.5 to 5.5 V", []float64{4.5, 5.5}},
		{"none", nil},
	}
	for _, tc := range tests {
		if got := CellNumbers(tc.cell); !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %v, want %v", tc.cell, got, tc.want)
		}
	}
}

func TestCellPrefixes(t *testing.T) {
	tests := []struct {
		cell string
		unit Unit
		want []string
	}{
		{"30 milliohm max", Ohm, []string{"m"}},
		{"max +-25 mA", Amp, []string{"m"}},
		{"4.5 to 5.5 V", Volt, []string{""}},
		{"30 megohm min", Ohm, []string{"M"}},
		{"2 kΩ", Ohm, []string{"k"}},
		{"25 uA", Amp, []string{"u"}},
		{"25 µA", Amp, []string{"u"}},
		{"25 microamp", Amp, []string{"u"}},
		{"5 volt", Volt, []string{""}},
		{"30 mohm", Ohm, []string{"m"}},
		{"3 A at 5 V", Amp, []string{""}},
		{"3 A at 5 V", Volt, []string{""}},
		{"10 mV or 2 V", Volt, []string{"m", ""}},
		{"Supply voltage", Volt, nil},
		{"30 milliohm max", Amp, nil},
		{"4.5 to 5.5", Volt, nil},
		{"25 mAh", Amp, nil},
	}
	for _, tc := range tests {
		if got := CellPrefixes(tc.cell, tc.unit); !slices.Equal(got, tc.want) {
			t.Errorf("%q (%v): got %q, want %q", tc.cell, tc.unit, got, tc.want)
		}
	}
}
