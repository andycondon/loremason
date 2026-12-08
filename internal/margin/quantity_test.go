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

func TestCellValuesQuantities(t *testing.T) {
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
		for _, q := range cellValues(tc.cell) {
			got = append(got, fmt.Sprintf("%s %s %g", q.Unit.symbol(), q.Prefix, q.Number))
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.cell, got, tc.want)
		}
	}
}

func TestCellValuesInTheBaseUnit(t *testing.T) {
	got := cellValues("30 MΩ")
	if len(got) != 1 || got[0].Value != 30e6 {
		t.Errorf("30 MΩ: %+v", got)
	}
}

func TestCellValuesLabels(t *testing.T) {
	tests := []struct {
		cell string
		want []string // number and label of each value, as "4.5 minimum"
	}{
		{"min 4.5 V, typ 5 V, max 5.5 V", []string{"4.5 minimum", "5 typical", "5.5 maximum"}},
		{"MINIMUM 4.5 V, Typical 5 V, Nominal 5.1 V, MAX 5.5 V", []string{"4.5 minimum", "5 typical", "5.1 nominal", "5.5 maximum"}},
		{"max 9.2 V (heading says at Ipp)", []string{"9.2 maximum"}},
		{"unlabelled 250 V", []string{"250 no label"}},
		{"nom 30 mΩ", []string{"30 nominal"}},
		{"max +-25 mA", []string{"25 maximum"}},
		{"11.8 mΩ (typ), max 14.8 mΩ", []string{"11.8 typical", "14.8 maximum"}},
		{"30 milliohm max", []string{"30 maximum"}},
		{"100 mV max", []string{"100 maximum"}},
		{"30 megohm min", []string{"30 minimum"}},
		{"4.5 V max 5.5 V", []string{"4.5 no label", "5.5 maximum"}},
		{"4.5 V min 5.5 V max", []string{"4.5 minimum", "5.5 maximum"}},
		{"4.5 V max 5.5 V typ", []string{"4.5 maximum", "5.5 typical"}},
		{"4.5 V max 5.5 V (typ)", []string{"4.5 maximum", "5.5 typical"}},
		{"4.5 V min 5 V typ 5.5 V max", []string{"4.5 minimum", "5 typical", "5.5 maximum"}},
		{"5.5 V max 4.5 V min", []string{"5.5 maximum", "4.5 minimum"}},
		{"5 V typ 4.5 to 5.5 V", []string{"5 typical", "4.5 minimum", "5.5 maximum"}},
		{"5 V typ 4.5 V to 5.5 V", []string{"5 typical", "4.5 minimum", "5.5 maximum"}},
		{"5 A typ 3 V max", []string{"5 typical", "3 maximum"}},
		{"4.5 V min 5 V typ 5.5 V", []string{"4.5 no label", "5 minimum", "5.5 typical"}},
		{"4.5 V max. 5.5 V", []string{"4.5 no label", "5.5 maximum"}},
		{"4.5 V max: 5.5 V", []string{"4.5 no label", "5.5 maximum"}},
		{"at 4 A typ 11.8 mΩ max 14.8 mΩ", []string{"4 no label", "11.8 typical", "14.8 maximum"}},
		{"VGS 4.5 V typ 11.8 mΩ max 14.8 mΩ", []string{"4.5 no label", "11.8 typical", "14.8 maximum"}},
		{"4 A typ 11.8 mΩ max 14.8 mΩ", []string{"4 no label", "11.8 typical", "14.8 maximum"}},
		{"11.8 mΩ typ (VGS = 10 V)", []string{"11.8 typical", "10 no label"}},
		{"30 milliohm max at 100 mA", []string{"30 maximum", "100 no label"}},
		{"30 mΩ max, at 2 A", []string{"30 maximum", "2 no label"}},
		{"30 mΩ max 2 A", []string{"30 no label", "2 maximum"}},
		{"30 mΩ max at 1 A, 50 mΩ max at 5 A", []string{"30 maximum", "1 no label", "50 maximum", "5 no label"}},
		{"-1 to -3 V", []string{"1 minimum", "3 maximum"}},
		{"5.5 V - 4.5 V", []string{"5.5 maximum", "4.5 minimum"}},
		{"5.5 V to 4.5 V", []string{"5.5 maximum", "4.5 minimum"}},
		{"-5 V to 5 V", []string{"5 no label", "5 no label"}},
		{"-0.3 V to 6 V", []string{"0.3 no label", "6 no label"}},
		{"-5 V to -3 V", []string{"5 maximum", "3 minimum"}},
		{"4.5 V...5.5 V", []string{"4.5 minimum", "5.5 maximum"}},
		{"typ.5 V", []string{"5 typical"}},
		{"Typ.: 5 V", []string{"5 typical"}},
		{"(max) 5 A", []string{"5 maximum"}},
		{"[min] 4.5 V (max) 5.5 V", []string{"4.5 minimum", "5.5 maximum"}},
		{"min 4.5 V max 5.5 V", []string{"4.5 minimum", "5.5 maximum"}},
		{"min 4.5 V, max 5.5 V", []string{"4.5 minimum", "5.5 maximum"}},
		{"4.5 V min, 5.5 V max", []string{"4.5 minimum", "5.5 maximum"}},
		{"11.8 mΩ typ 14.8 mΩ max", []string{"11.8 typical", "14.8 maximum"}},
		{"11.8 mΩ typ; max 14.8 mΩ", []string{"11.8 typical", "14.8 maximum"}},
		{"typ. 11.8 mΩ, max. 14.8 mΩ", []string{"11.8 typical", "14.8 maximum"}},
		{"11.8 mΩ (typ.), 14.8 mΩ (max.)", []string{"11.8 typical", "14.8 maximum"}},
		{"Typ: 11.8 mΩ; Max: 14.8 mΩ", []string{"11.8 typical", "14.8 maximum"}},
		{"Max. 5 A", []string{"5 maximum"}},
		{"max: 5 A", []string{"5 maximum"}},
		{"minimum: 4.5 V", []string{"4.5 minimum"}},
		{"5 mΩ (Max.)", []string{"5 maximum"}},
		{"5 mΩ [max]", []string{"5 maximum"}},
		{"5 V typ 1 % accuracy", []string{"5 typical"}},
		{"30 mΩ max 25 °C", []string{"30 maximum"}},
		{"5 A max -40 °C", []string{"5 maximum"}},
		{"max 5 A at 25 °C", []string{"5 maximum"}},
		{"max 5, typ 3 A", []string{"3 typical"}},
		{"max 5 mV", []string{"5 maximum"}},
		{"4.5 V to 5.5 V", []string{"4.5 minimum", "5.5 maximum"}},
		{"4.5 V - 5.5 V", []string{"4.5 minimum", "5.5 maximum"}},
		{"4.5 to 5.5 V max", []string{"4.5 no label", "5.5 maximum"}},
		{"3 A to 5 V", []string{"3 no label", "5 no label"}},
		{"4.5 to 5.5 V", []string{"4.5 minimum", "5.5 maximum"}},
		{"4.5-5.5 V", []string{"4.5 minimum", "5.5 maximum"}},
		{"typ 4.5 to 5.5 V", []string{"4.5 typical", "5.5 no label"}},
		{"<5 mΩ (no test current given)", []string{"5 maximum"}},
		{"≤ 5 mΩ", []string{"5 maximum"}},
		{"<= 5 mΩ", []string{"5 maximum"}},
		{">2 V", []string{"2 minimum"}},
		{"≥ 2 V", []string{"2 minimum"}},
		{">= 2 V", []string{"2 minimum"}},
		{"min -1 V, -1.9 V (typ), max -3 V", []string{"1 minimum", "1.9 typical", "3 maximum"}},
		{"5 A", []string{"5 no label"}},
		{"3 A at 5 V", []string{"3 no label", "5 no label"}},
		{"maximum 5 A (note)", []string{"5 maximum"}},
		{"5 A (see note)", []string{"5 no label"}},
	}
	for _, tc := range tests {
		var got []string
		for _, v := range cellValues(tc.cell) {
			got = append(got, fmt.Sprintf("%g %s", v.Number, v.label))
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.cell, got, tc.want)
		}
	}
}

func TestLabelStrings(t *testing.T) {
	for l, want := range map[label]string{unlabelled: "no label", labelMin: "minimum", labelTyp: "typical", labelNom: "nominal", labelMax: "maximum"} {
		if got := l.String(); got != want {
			t.Errorf("%d: got %q, want %q", l, got, want)
		}
	}
}
