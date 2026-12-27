package margin

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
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
	for _, in := range []string{"4.5 W", "V", "", "ohm", "5 Mohm", "5 MV", "4.5", "4.5 v", "5 mm", "5 volts"} {
		_, err := ParseQuantity(in)
		if err == nil {
			t.Errorf("%q: want an error", in)
			continue
		}
		if !strings.Contains(err.Error(), "write a number and V, A or ohm, such as 4.5 V or 30 mohm") {
			t.Errorf("%q: the error doesn't say what was expected: %v", in, err)
		}
	}
	// A number not in the one form is told how to be rewritten.
	for in, number := range map[string]string{"1 2 V": "1 2", "1,5 V": "1,5", " -1e3 ohm": "1e3", ".5 V": ".5"} {
		_, err := ParseQuantity(in)
		assert.EqualError(t, err, fmt.Sprintf("can't read %q as a quantity: %s", in, howToRewrite(number)))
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
		{"1,000 ohm", nil},
		{".5 V", nil},
		{"-0.5 to 7 V", []string{"V  -0.5", "V  7"}},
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
		for _, q := range readValues(tc.cell) {
			got = append(got, fmt.Sprintf("%s %s %g", q.Unit.symbol(), q.Prefix, q.Number))
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.cell, got, tc.want)
		}
	}
}

// readValues is the values cellValues reads in cell, without the unread ones.
func readValues(cell string) []cellValue {
	read, _, _ := cellValues(cell)
	return read
}

func TestCellValuesUnread(t *testing.T) {
	tests := []struct {
		cell   string
		read   []string // each value read: unit, after ± for a plus-or-minus one, number and label
		unread []string // each number not read, written the same way, as it is in the cell
	}{
		{"max 1,5 V", nil, []string{"V 1,5 maximum"}},
		{"max 1 250 ohm", nil, []string{"ohm 1 250 maximum"}},
		{"max 1\u00a0250\u00a0ohm", nil, []string{"ohm 1\u00a0250 maximum"}},
		{"max 1\u202f250\u2009ohm", nil, []string{"ohm 1\u202f250 maximum"}},
		{"1'250 ohm", nil, []string{"ohm 1'250 no label"}},
		{"max 1e3 ohm", nil, []string{"ohm 1e3 maximum"}},
		{"max 1.5×10^-3 ohm", nil, []string{"ohm 1.5×10^-3 maximum"}},
		{"±5,5 V", nil, []string{"V 5,5 no label"}},
		// groups that aren't thousands stay one number
		{"max 1 5 ohm", nil, []string{"ohm 1 5 maximum"}},
		// the others keep their labels, signs and units
		{"min 4.5 V, max 5,5 V", []string{"V 4.5 minimum"}, []string{"V 5,5 maximum"}},
		{"max 22,5 V, min 4.5 V", []string{"V 4.5 minimum"}, []string{"V 22,5 maximum"}},
		// a range with an unread end gives no range label
		{"4.5 to 5,5 V", []string{"V 4.5 no label"}, []string{"V 5,5 no label"}},
		{"4,5 to 5.5 V", []string{"V 5.5 no label"}, []string{"V 4,5 no label"}},
		// a point after a letter, a digit or a point starts no number
		{"typ.5 V", []string{"V 5 typical"}, nil},
		{"4.5 V...5.5 V", []string{"V 4.5 minimum", "V 5.5 maximum"}, nil},
		// a name's digit is not joined to the number after it
		{"VDD1 3.3 V", []string{"V 3.3 no label"}, nil},
		{"VDD1 1,5 V", nil, []string{"V 1,5 no label"}},
		{"VDD1 250 V", nil, []string{"V 1 250 no label"}},
		{"max1 250 V", nil, []string{"V 1 250 maximum"}},
		{"minus1 250 V", nil, []string{"V 1 250 no label"}},
		{"minus 1 250 V", nil, []string{"V 1 250 no label"}},
		{"to1 250 V", nil, []string{"V 1 250 no label"}},
		// a label word, minus or to is no name
		{"max1 25 V", nil, []string{"V 1 25 maximum"}},
		{"minus1 25 V", nil, []string{"V 1 25 no label"}},
		{"to1 25 V", nil, []string{"V 1 25 no label"}},
		{"VDD_1 3.3 V", []string{"V 3.3 no label"}, nil},
		// a space inside an exponent parts no name from a number
		{"VDD1.5 e3 V", nil, []string{"V 1.5 e3 no label"}},
		{"1，5 V", nil, []string{"V 1，5 no label"}},
		// a ? straight after the digits marks a number as unsettled
		{"min 1,250? V (unsettled)", nil, []string{"V 1,250? minimum"}},
		{"min 1.250? V (unsettled)", nil, []string{"V 1.250? minimum"}},
		{"1.250?V max", nil, []string{"V 1.250? maximum"}},
		{"±1.250? V", nil, []string{"V 1.250? no label"}},
		{"VDD1 250? V", nil, []string{"V 1 250? no label"}},
		{"4.5 to 5.500? V", []string{"V 4.5 no label"}, []string{"V 5.500? no label"}},
		{"4.500? to 5.5 V", []string{"V 5.5 no label"}, []string{"V 4.500? no label"}},
		{"min 1.5×10³? V (unsettled)", nil, []string{"V 1.5×10³? minimum"}},
		{"min 1.5x10^3? V (unsettled)", nil, []string{"V 1.5x10^3? minimum"}},
		{"1.250?-2 V", []string{"V 2 no label"}, []string{"V 1.250? no label"}},
		{"5 V?", []string{"V 5 no label"}, nil},
	}
	write := func(u Unit, plusMinus bool, number string, l label) string {
		if plusMinus {
			number = "±" + number
		}
		return fmt.Sprintf("%s %s %s", u.symbol(), number, l)
	}
	for _, tc := range tests {
		read, unread, _ := cellValues(tc.cell)
		var gotRead, gotUnread []string
		for _, v := range read {
			gotRead = append(gotRead, write(v.Unit, v.plusMinus, fmt.Sprintf("%g", v.Number), v.label))
		}
		for _, v := range unread {
			number := v.number
			if v.marked {
				number += "?"
			}
			gotUnread = append(gotUnread, write(v.unit, false, number, v.label))
		}
		assert.Equal(t, tc.read, gotRead, "%q read", tc.cell)
		assert.Equal(t, tc.unread, gotUnread, "%q unread", tc.cell)
	}
}

func TestCellValuesSigns(t *testing.T) {
	tests := []struct {
		cell string
		want []string // each value's number, after ± for a plus-or-minus one, and its label if any
	}{
		// plus-or-minus
		{"±25 mA", []string{"±25"}},
		{"∓25 mA", []string{"±25"}},
		{"+-25 mA", []string{"±25"}},
		{"+/-25 mA", []string{"±25"}},
		{"-/+25 mA", []string{"±25"}},
		{"+−25 mA", []string{"±25"}},
		{"+/– 25 mA", []string{"±25"}},
		{"± 25 mA", []string{"±25"}},
		{"+ -25 mA", []string{"-25"}},
		// each minus
		{"-13 A", []string{"-13"}},
		{"−13 A", []string{"-13"}},
		{"‐13 A", []string{"-13"}},
		{"‑13 A", []string{"-13"}},
		{"‒13 A", []string{"-13"}},
		{"–13 A", []string{"-13"}},
		{"—13 A", []string{"-13"}},
		{"―13 A", []string{"-13"}},
		{"﹣13 A", []string{"-13"}},
		{"－13 A", []string{"-13"}},
		{"minus 13 A", []string{"-13"}},
		{"Minus13 A", []string{"-13"}},
		// spaces between, no-break and thin included
		{"- 13 A", []string{"-13"}},
		{"-\u00a013 A", []string{"-13"}},
		{"−\u200913 A", []string{"-13"}},
		{"-\u202f13 A", []string{"-13"}},
		// after a letter or a point
		{"max-13 A", []string{"-13 max"}},
		{"Max.-13 A", []string{"-13 max"}},
		{"max - 13 A", []string{"-13 max"}},
		// zero has no sign
		{"-0 V", []string{"0"}},
		// ranges
		{"4.5-5.5 V", []string{"4.5 min", "5.5 max"}},
		{"4.5 V - 5.5 V", []string{"4.5 min", "5.5 max"}},
		{"4.5 V – 5.5 V", []string{"4.5 min", "5.5 max"}},
		{"4.5 V- 5.5 V", []string{"4.5 min", "5.5 max"}},
		{"500 mV - 1 V", []string{"500 min", "1 max"}},
		{"-5 V to - 3 V", []string{"-5 max", "-3 min"}},
		{"-5 V to minus 3 V", []string{"-5 max", "-3 min"}},
		{"-5 V - -3 V", []string{"-5 max", "-3 min"}},
		{"±5 V to 6 V", []string{"±5", "6"}},
		// doubtful dashes are a minus
		{"Rated - 5 A max", []string{"-5 max"}},
		{"VCC-0.3 V", []string{"-0.3"}},
		{"3 A - 5 V", []string{"3", "-5"}},
		{"4.5 V -5.5 V", []string{"4.5", "-5.5"}},
		{"4.5 V − 5.5 V", []string{"4.5", "-5.5"}},
		{"4.5 V min - 5.5 V max", []string{"4.5 min", "-5.5 max"}},
		// a digit in a name starts no range
		{"VDD1-0.3 V", []string{"-0.3"}},
		{"VDD1 - 0.3 V", []string{"-0.3"}},
		{"min VDD1-0.3 V", []string{"-0.3"}},
		{"VDD_1-0.3 V", []string{"-0.3"}},
		{"VDD1 to 5.5 V", []string{"5.5"}},
		{"max4.5-5.5 V", []string{"4.5 max", "5.5"}},
		// minus signs and range dashes that look like others on screen
		{"\u00ad13 A", []string{"-13"}},
		{"\u207b13 A", []string{"-13"}},
		{"4.5\u20115.5 V", []string{"4.5 min", "5.5 max"}},
		{"4.5\u20125.5 V", []string{"4.5 min", "5.5 max"}},
	}
	for _, tc := range tests {
		var got []string
		for _, v := range readValues(tc.cell) {
			s := fmt.Sprintf("%g", v.Number)
			if v.plusMinus {
				s = "±" + s
			}
			if v.label != unlabelled {
				s += " " + v.label.word()
			}
			got = append(got, s)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.cell, got, tc.want)
		}
	}
}

func TestCellValuesInTheBaseUnit(t *testing.T) {
	got, _, _ := cellValues("30 MΩ")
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
		{"-1 to -3 V", []string{"-1 minimum", "-3 maximum"}},
		{"5.5 V - 4.5 V", []string{"5.5 maximum", "4.5 minimum"}},
		{"5.5 V to 4.5 V", []string{"5.5 maximum", "4.5 minimum"}},
		{"-5 V to 5 V", []string{"-5 no label", "5 no label"}},
		{"-0.3 V to 6 V", []string{"-0.3 no label", "6 no label"}},
		{"-5 V to -3 V", []string{"-5 maximum", "-3 minimum"}},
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
		{"min -1 V, -1.9 V (typ), max -3 V", []string{"-1 minimum", "-1.9 typical", "-3 maximum"}},
		{"5 A", []string{"5 no label"}},
		{"3 A at 5 V", []string{"3 no label", "5 no label"}},
		{"maximum 5 A (note)", []string{"5 maximum"}},
		{"5 A (see note)", []string{"5 no label"}},
	}
	for _, tc := range tests {
		var got []string
		for _, v := range readValues(tc.cell) {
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

func TestCellValuesRates(t *testing.T) {
	// each value as number and label; each rate as number and what it is per
	for _, tc := range []struct {
		cell        string
		read, rates []string
	}{
		{"13 mΩ/m", nil, []string{"13 per m"}},
		{"13 mΩ / km", nil, []string{"13 per km"}},
		{"13 mΩ∕ft", nil, []string{"13 per ft"}},
		{"13 mΩ／feet", nil, []string{"13 per feet"}},
		{"13 mΩ/inch", nil, []string{"13 per inch"}},
		{"13 mΩ/M", nil, []string{"13 per M"}},
		{"13 mΩ per meters", nil, []string{"13 per meters"}},
		{"13 mΩ max per metre", nil, []string{"13 per metre"}},
		{"13 mΩ (per metre)", nil, []string{"13 per metre"}},
		{"13 mΩ, per metre", nil, []string{"13 per metre"}},
		{"13 mΩ (max)/m", nil, []string{"13 per m"}},
		{"20 mV/℃", nil, []string{"20 per ℃"}},
		{"20 mV/K", nil, []string{"20 per K"}},
		{"20 mV per degree", nil, []string{"20 per degree"}},
		{"20 mV per degree C", nil, []string{"20 per degree C"}},
		{"20 mV/degC", nil, []string{"20 per degC"}},
		{"5 V/sec", nil, []string{"5 per sec"}},
		{"5 V per minute", nil, []string{"5 per minute"}},
		{"5 V/min", nil, []string{"5 per min"}},
		{"5 V per min 4", nil, []string{"5 per min"}},
		{"5 V/1000 hours", nil, []string{"5 per 1000 hours"}},
		{"5 V/kHz", nil, []string{"5 per kHz"}},
		{"5 V per 100 rpm", nil, []string{"5 per 100 rpm"}},
		{"5 A/mm2", nil, []string{"5 per mm2"}},
		{"5 A per sq mm", nil, []string{"5 per sq mm"}},
		{"5 V/A", nil, []string{"5 per A"}},
		{"5 A/volt", nil, []string{"5 per volt"}},
		{"5 V/ohm", nil, []string{"5 per ohm"}},
		{"5 V/mW", nil, []string{"5 per mW"}},
		{"13 Ω/1000 ft", nil, []string{"13 per 1000 ft"}},
		{"10 mV/1 A", nil, []string{"10 per 1 A"}},
		{"10 mV per 100 mA", nil, []string{"10 per 100 mA"}},
		{"5 V·µs⁻¹", nil, []string{"5 per µs"}},
		{"13 mΩ m^-1", nil, []string{"13 per m"}},
		{"5 A·mm⁻²", nil, []string{"5 per mm²"}},
		{"13 mΩ/kft", nil, []string{"13 per kft"}},
		{"13 mΩ/MFT", nil, []string{"13 per MFT"}},
		{"13 mΩ per linear foot", nil, []string{"13 per linear foot"}},
		{"13 mΩ/lin. ft", nil, []string{"13 per lin. ft"}},
		{"13 mΩ per running metre", nil, []string{"13 per running metre"}},
		{"13 mΩ per unit length", nil, []string{"13 per unit length"}},
		{"13 mΩ m-1", nil, []string{"13 per m"}},
		{"5 V µs-1", nil, []string{"5 per µs"}},
		{"5 A mm-2", nil, []string{"5 per mm²"}},
		{"13 mΩ/core/m", nil, []string{"13 per m"}},
		{"13 mΩ per conductor per metre", nil, []string{"13 per metre"}},
		{"13 mΩ (20 °C)/m", nil, []string{"13 per m"}},
		{"13 mΩ at 20 °C per metre", nil, []string{"13 per metre"}},
		{"13 mΩ at 20 °C/m", nil, []string{"13 per m"}},
		{"13 mΩ (at 20 °C per metre)", nil, []string{"13 per metre"}},
		{"13 mΩ/2 cores/m", nil, []string{"13 per m"}},
		// no rate
		{"25 mA/input", []string{"25 no label"}, nil},
		{"25 mA/channel", []string{"25 no label"}, nil},
		{"10 mV/0.5 A", []string{"10 no label", "0.5 no label"}, nil},
		{"5.5 V/min 4.5 V", []string{"5.5 no label", "4.5 minimum"}, nil},
		{"5 V percent", []string{"5 no label"}, nil},
		{"5 A per unit", []string{"5 no label"}, nil},
		{"5 A (A-1)", []string{"5 no label"}, nil},
		{"5 A, C-1", []string{"5 no label"}, nil},
		{"25 mA/pin at 25 °C", []string{"25 no label"}, nil},
		{"5 A, derate 20 mW/°C", []string{"5 no label"}, nil},
		{"5 A (derate 20 mW/°C)", []string{"5 no label"}, nil},
		{"30 mΩ, 0.4 %/°C", []string{"30 no label"}, nil},
		{"5 V, N/A", []string{"5 no label"}, nil},
		{"25 mA/pin; 20 mm/s", []string{"25 no label"}, nil},
		// the next number keeps its own
		{"25 mA/pin, 5 V/µs", []string{"25 no label"}, []string{"5 per µs"}},
		{"13 mΩ (20 °C)/m min 5 V typ 5.5 V max", []string{"5 typical", "5.5 maximum"}, []string{"13 per m"}},
		// the rate is part of the unit
		{"4.5 V/µs min 5 V typ 5.5 V max", []string{"5 typical", "5.5 maximum"}, []string{"4.5 per µs"}},
		{"4 to 5 V/µs", nil, []string{"4 per µs", "5 per µs"}},
		{"4 V to 5 V/µs", nil, []string{"4 per µs", "5 per µs"}},
		{"4 V/µs - 5 V/µs", nil, []string{"4 per µs", "5 per µs"}},
		{"5 V/µs, -3 V", []string{"-3 no label"}, []string{"5 per µs"}},
		{"4.5 V (per µs) min 5 V typ 5.5 V max", []string{"5 typical", "5.5 maximum"}, []string{"4.5 per µs"}},
		{"4.5 V/(µs) min 5 V typ 5.5 V max", []string{"5 typical", "5.5 maximum"}, []string{"4.5 per µs"}},
		{"4 V/µs to 5 V", nil, []string{"4 per µs", "5 per µs"}},
	} {
		t.Run(tc.cell, func(t *testing.T) {
			read, unread, rates := cellValues(tc.cell)
			var values, per []string
			for _, v := range read {
				values = append(values, fmt.Sprintf("%g %s", v.Number, v.label))
			}
			for _, r := range rates {
				per = append(per, fmt.Sprintf("%g per %s", r.Number, r.per))
			}
			assert.Equal(t, tc.read, values)
			assert.Equal(t, tc.rates, per)
			assert.Empty(t, unread)
		})
	}

	t.Run("a rate that isn't read", func(t *testing.T) {
		for _, cell := range []string{"13,5 mΩ/m", "13? mΩ/m"} {
			read, unread, rates := cellValues(cell)
			assert.Empty(t, read, cell)
			assert.Len(t, unread, 1, cell)
			assert.Empty(t, rates, cell)
		}
	})

	t.Run("a rate is no end of a rating", func(t *testing.T) {
		with := readValues("min -1 V, max -3 V, -2 V/µs")
		without := readValues("min -1 V, max -3 V")
		if assert.Len(t, with, 2) && assert.Len(t, without, 2) {
			assert.Equal(t, without[0].ends, with[0].ends)
			assert.Equal(t, without[1].ends, with[1].ends)
		}
	})
}
