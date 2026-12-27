package reread

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/andycondon/loremason/internal/extraction"
	"github.com/andycondon/loremason/internal/retitle"
)

// retitled works out the title of a part read again, with the rows of the filed
// ratings and package tables and the new file.
func retitled(part string, f extraction.File, filed, pkg, title string) (string, []retitle.Unsettled) {
	f.Part.PartNumber = part
	body := ratingsHead + filed
	if pkg != "" {
		body += "\n" + packageHead + pkg
	}
	return matchBody(&f, body).titled().Title(title)
}

func TestTitleKeepsItsWordsInTheOneForm(t *testing.T) {
	f := extraction.File{
		Part:    extraction.Part{TitleWords: "low ESR aluminium capacitor"},
		Ratings: []extraction.Rating{{Item: "Capacitance", Unlabelled: "1000", Unit: "µF"}, {Item: "Voltage", Max: "16", Unit: "V"}},
	}
	got, unsure := retitled("UVR1C102", f,
		"| Capacitance | 1000 µF |  | 1 | text |\n| Voltage | max 16.0 V |  | 1 | text |\n", "",
		"Nichicon UVR1C102: radial electrolytic, 1,000 µF, 16.0 V")
	assert.Equal(t, "Nichicon UVR1C102: radial electrolytic, 1000 µF, 16 V", got)
	assert.Empty(t, unsure)
}

func TestTitleTakesAChangedRating(t *testing.T) {
	f := extraction.File{Ratings: []extraction.Rating{{Item: "On resistance", Max: "50", Unit: "mΩ"}, {Item: "Current", Max: "5", Unit: "A"}}}
	got, unsure := retitled("AO3400", f,
		"| On resistance | max 30 mΩ |  | 2 | text |\n| Current | max 5 A |  | 2 | text |\n", "",
		"AOS AO3400: N-channel MOSFET, 30 mΩ, 5 A")
	assert.Equal(t, "AOS AO3400: N-channel MOSFET, 50 mΩ, 5 A", got)
	assert.Empty(t, unsure)
}

func TestTitleLeavesThePartNumberAlone(t *testing.T) {
	f := extraction.File{Ratings: []extraction.Rating{{Item: "Standoff voltage", Max: "5", Unit: "V"}}}
	got, unsure := retitled("SMBJ5.0A", f, "| Standoff voltage | max 5.0 V |  | 1 | text |\n", "",
		"Littelfuse SMBJ5.0A: TVS diode, 5.0 V")
	assert.Equal(t, "Littelfuse SMBJ5.0A: TVS diode, 5 V", got)
	assert.Empty(t, unsure)
}

func TestTitleRules(t *testing.T) {
	// Each case files one Value per row, and reads rows of the same items.
	type cell struct{ filed, read string }
	tests := []struct {
		name, title, want string
		rows              []cell
		unsure            []string
		why               string
	}{
		{name: "a number in a name", title: "1N5819 SO-8 3-state rev 2, 5 V", rows: []cell{{"5 V", "6 V"}}, want: "1N5819 SO-8 3-state rev 2, 6 V"},
		{name: "DC before a number", title: "relay DC5V", rows: []cell{{"5 V", "6 V"}}, want: "relay DC6V"},
		{name: "a hyphen to a unit", title: "relay 12V-24V", rows: []cell{{"12 V", "12 V"}, {"24 V", "26 V"}}, want: "relay 12V-26V"},
		{name: "the part number again", title: "X 7 V: fits PN 7, 7 V", rows: []cell{{"7 V", "8 V"}}, want: "X 7 V: fits PN 7, 8 V"},
		{name: "two ratings around a slash", title: "rail 3.3V/5V", rows: []cell{{"3.3 V", "3.3 V"}, {"5 V", "6 V"}}, want: "rail 3.3V/6V"},
		{name: "a range with one end changed", title: "reg 4.5 to 5.5 V", rows: []cell{{"4.5 to 5.5 V", "4.5 to 6 V"}}, want: "reg 4.5 to 6 V"},
		{name: "a hyphen range is no minus", title: "reg 2.7-6.0 V", rows: []cell{{"2.7 to 6 V", "2.7 to 6 V"}}, want: "reg 2.7-6 V"},
		{name: "a range of two rows", title: "reg 2.7-6 V", rows: []cell{{"2.7 V", "2.7 V"}, {"6 V", "6 V"}}, unsure: []string{"2.7-6 V"}, why: "no filed row"},
		{name: "a size", title: "fuse 5x20 mm", rows: []cell{{"5x20 mm", "5x20 mm"}}, want: "fuse 5x20 mm"},
		{name: "a size that changed", title: "fuse 5x20 mm", rows: []cell{{"5x20 mm", "5x25 mm"}}, unsure: []string{"5x20 mm"}, why: "size"},
		{name: "a sign kept", title: "cold to -40 °C", rows: []cell{{"min -40 °C", "min -55 °C"}}, want: "cold to -55 °C"},
		{name: "a sign that differs", title: "cold to -40 °C", rows: []cell{{"-40 °C", "40 °C"}}, unsure: []string{"-40 °C"}, why: "sign"},
		{name: "a sign that the row lacks", title: "tol ±5 %", rows: []cell{{"5 %", "5 %"}}, unsure: []string{"±5 %"}, why: "no filed row"},
		{name: "the same label", title: "LDO 6 V", rows: []cell{{"min 2 V, max 6 V", "min 3 V, max 6 V"}}, want: "LDO 6 V"},
		{name: "another label", title: "LDO 6 V", rows: []cell{{"max 6 V", "typ 7 V"}}, unsure: []string{"6 V"}, why: "place"},
		{name: "no label and one value each", title: "LDO 6 V", rows: []cell{{"6 V", "max 7 V"}}, want: "LDO 7 V"},
		{name: "no label and two new values", title: "LDO 6 V", rows: []cell{{"6 V", "min 2 V, max 7 V"}}, unsure: []string{"6 V"}, why: "place"},
		{name: "a decimal is not a thousand", title: "ref 1.250 V", rows: []cell{{"1.250 V", "1.250 V"}}, want: "ref 1.250 V"},
		{name: "a decimal is not the thousand filed", title: "ref 1.250 V", rows: []cell{{"1250 V", "1250 V"}}, unsure: []string{"1.250 V"}, why: "no filed row"},
		{name: "either reading of a comma", title: "cap 1,000 µF", rows: []cell{{"1000 µF", "1000 µF"}}, want: "cap 1000 µF"},
		{name: "a number that only may be the same", title: "cap 1,000 µF", rows: []cell{{"1,000 µF", "1000 µF"}}, want: "cap 1000 µF"},
		{name: "ohm and its sign", title: "res 10 ohm", rows: []cell{{"10 Ω", "12 Ω"}}, want: "res 12 ohm"},
		{name: "a unit of two words", title: "out 5 V rms", rows: []cell{{"5 V rms", "6 V rms"}}, want: "out 6 V rms"},
		{name: "another unit filed", title: "out 5 V", rows: []cell{{"5 V rms", "5 V rms"}}, unsure: []string{"5 V"}, why: "no filed row"},
		{name: "a number in a note", title: "out 5 V", rows: []cell{{"9 V (5 V typical)", "9 V"}}, unsure: []string{"5 V"}, why: "no filed row"},
		{name: "two rows give it", title: "out 5.0 V", rows: []cell{{"5 V", "5 V"}, {"5 V", "5 V"}}, unsure: []string{"5.0 V"}, why: "several filed rows"},
		{name: "a held new value", title: "out 5 V", rows: []cell{{"5 V", "6? V"}}, unsure: []string{"5 V"}, why: "not settled"},
		{name: "a new unit", title: "out 5 V", rows: []cell{{"5 V", "5 mV"}}, unsure: []string{"5 V"}, why: "another unit"},
		{name: "a held title number", title: "out 5? V", rows: []cell{{"5 V", "5 V"}}, unsure: []string{"5? V"}, why: "not settled"},
		{name: "a new number with two readings", title: "out 5 V", rows: []cell{{"5 V", "1,500 V"}}, unsure: []string{"5 V"}, why: "more than one way"},
		{name: "a changed rating given twice", title: "out 5 V, 5 V", rows: []cell{{"5 V", "6 V"}}, unsure: []string{"5 V", "5 V"}, why: "more than once"},
		{name: "two readings are not rewritten", title: "cap 1,000 µF", rows: nil, unsure: []string{"1,000 µF"}, why: "no filed row"},
		{name: "a rating after a package name", title: "SOT-23 3.3 V LDO", rows: []cell{{"3.3 V", "3 V"}}, want: "SOT-23 3 V LDO"},
		{name: "a whole rating after a package name", title: "SO-8 5 V regulator", rows: []cell{{"5 V", "6 V"}}, want: "SO-8 6 V regulator"},
		{name: "a rating after a long package name", title: "TO-220 100 V MOSFET", rows: []cell{{"100 V", "80 V"}}, want: "TO-220 80 V MOSFET"},
		{name: "the one form after a package name", title: "SO-8 5.0 V", rows: []cell{{"5 V", "5 V"}}, want: "SO-8 5 V"},
		{name: "a grouped number after a package name", title: "SO-8 1 000 µF", rows: []cell{{"1000 µF", "1000 µF"}}, want: "SO-8 1000 µF"},
		{name: "a number before a rating", title: "Class 2 100 W supply", rows: []cell{{"100 W", "100 W"}}, unsure: []string{"2"}, why: "no filed row"},
		{name: "a number before a changed rating", title: "Class 2 100 W supply", rows: []cell{{"100 W", "120 W"}}, want: "Class 2 120 W supply", unsure: []string{"2"}, why: "no filed row"},
		{name: "a spaced thousand", title: "cap 1 000 µF", rows: []cell{{"1000 µF", "1000 µF"}}, want: "cap 1000 µF"},
		{name: "a spaced thousand in a cell", title: "cap 1000 µF", rows: []cell{{"1 000 µF", "1 000 µF"}}},
		{name: "one number or two, both given", title: "amp 2 100 W", rows: []cell{{"2100 W", "2100 W"}, {"100 W", "120 W"}}, unsure: []string{"2 100 W"}, why: "one number or two"},
		{name: "one number or two, neither given", title: "amp 2 100 W", rows: []cell{{"5 V", "5 V"}}, unsure: []string{"2 100 W"}, why: "no filed row"},
		{name: "a rating after a pin count", title: "3-pin 5 V regulator", rows: []cell{{"5 V", "6 V"}}, want: "3-pin 6 V regulator"},
		{name: "a rating after a pin count, with another", title: "4-pin 12 V fan, 2 A", rows: []cell{{"12 V", "24 V"}, {"2 A", "2 A"}}, want: "4-pin 24 V fan, 2 A"},
		{name: "a rating after a number and pin", title: "8 pin 5V regulator", rows: []cell{{"5 V", "6 V"}}, want: "8 pin 6V regulator", unsure: []string{"8"}, why: "no filed row"},
		{name: "a number that may be a name", title: "board rev 2 A", rows: []cell{{"2 A", "3 A"}}, unsure: []string{"2 A"}, why: "part of a name"},
		{name: "a number that is a name", title: "board rev 2A", rows: []cell{{"2 A", "3 A"}}},
		{name: "DC-DC after a unit", title: "24 V DC-DC converter", rows: []cell{{"24 V", "12 V"}}, want: "12 V DC-DC converter"},
		{name: "DC-DC beside a row in V DC", title: "24 V DC-DC converter", rows: []cell{{"24 V", "12 V"}, {"5 V DC", "5 V DC"}}, want: "12 V DC-DC converter"},
		{name: "AC/DC beside a row in V AC", title: "230 V AC/DC supply", rows: []cell{{"230 V", "240 V"}, {"5 V AC", "5 V AC"}}, want: "240 V AC/DC supply"},
		{name: "DC as part of the unit", title: "relay 24 V DC", rows: []cell{{"24 V DC", "12 V DC"}}, want: "relay 12 V DC"},
		{name: "peak-to-peak is not a plain volt", title: "out 5 V peak-to-peak", rows: []cell{{"5 V", "6 V"}}, unsure: []string{"5 V peak"}, why: "no filed row"},
		{name: "a unit in words", title: "5-amp fuse", rows: []cell{{"5 A", "6 A"}}, unsure: []string{"5-amp"}, why: "spelled out"},
		{name: "a plural unit in words", title: "fuse, 5-Watts", rows: []cell{{"5 W", "5 W"}}, unsure: []string{"5-Watts"}, why: "spelled out"},
		{name: "a bound that differs", title: "out <5 V", rows: []cell{{"<5 V", ">6 V"}}, unsure: []string{"5 V"}, why: "sign or bound"},
		{name: "another count of numbers", title: "out 5 V", rows: []cell{{"5 V", "5/6 V"}}, unsure: []string{"5 V"}, why: "can't be compared"},
		{name: "two places of a row that now differ", title: "out 5 V", rows: []cell{{"min 5 V, max 5 V", "min 5 V, max 6 V"}}, unsure: []string{"5 V"}, why: "now differ"},
	}
	items := []string{"First", "Second"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filed, f := "", extraction.File{}
			for i, c := range tt.rows {
				filed += "| " + items[i] + " | " + c.filed + " |  | 1 | text |\n"
				f.Ratings = append(f.Ratings, extraction.Rating{Item: items[i], Statement: c.read})
			}
			got, unsure := retitled("PN 7", f, filed, "", tt.title)

			want := tt.want
			if want == "" {
				want = tt.title
			}
			assert.Equal(t, want, got)
			var texts []string
			for _, u := range unsure {
				texts = append(texts, u.Text)
				assert.Contains(t, u.Why, tt.why)
			}
			assert.Equal(t, tt.unsure, texts)
		})
	}
}

func TestTitleWithOtherRows(t *testing.T) {
	const filed = "| Voltage | 5 V |  | 1 | text |\n"
	higher := extraction.File{Ratings: []extraction.Rating{{Item: "Voltage", Unlabelled: "6", Unit: "V"}}}

	t.Run("a row with no match", func(t *testing.T) {
		got, unsure := retitled("PN7", extraction.File{}, filed, "", "out 5 V")
		assert.Equal(t, "out 5 V", got)
		assert.Equal(t, []retitle.Unsettled{{Text: "5 V", Why: `the filed row "Voltage" that gives it has no match in the new reading`}}, unsure)
	})
	t.Run("the old number in another cell", func(t *testing.T) {
		got, unsure := retitled("PN7", higher, filed+"| Current | 1 A | at 5 V | 1 | text |\n", "", "out 5 V")
		assert.Equal(t, "out 5 V", got)
		assert.Len(t, unsure, 1)
	})
	t.Run("the old number after a package name in another cell", func(t *testing.T) {
		got, unsure := retitled("PN7", higher, filed+"| Current | 1 A | SO-8 5 V | 1 | text |\n", "", "out 5 V")
		assert.Equal(t, "out 5 V", got)
		assert.Len(t, unsure, 1)
	})
	t.Run("the old number in what may be two numbers", func(t *testing.T) {
		got, unsure := retitled("PN7", higher, filed+"| Current | 1 A | class 2 5 V | 1 | text |\n", "", "out 5 V")
		assert.Equal(t, "out 5 V", got)
		assert.Len(t, unsure, 1)
	})
	t.Run("the old number in a pinout cell", func(t *testing.T) {
		got, unsure := retitled("PN7", higher, filed+"\n"+pinHead+"| 1 | VIN | 5 V input | 1 | text |\n", "", "out 5 V")
		assert.Equal(t, "out 5 V", got)
		assert.Len(t, unsure, 1)
	})
	t.Run("a package code before a rating", func(t *testing.T) {
		f := extraction.File{Ratings: []extraction.Rating{{Item: "Resistance", Unlabelled: "12", Unit: "kΩ"}}}
		got, unsure := retitled("PN7", f, "| Resistance | 10 kΩ |  | 1 | text |\n", "| Package | 0603 | 1 | text |\n", "0603 10 kΩ resistor")
		assert.Equal(t, "0603 12 kΩ resistor", got)
		assert.Empty(t, unsure)
	})
	t.Run("the old number in another section", func(t *testing.T) {
		got, unsure := retitled("PN7", higher, filed+"\n## Notes\n\nRuns from 5 V.\n", "", "out 5 V")
		assert.Equal(t, "out 5 V", got)
		assert.Len(t, unsure, 1)
	})
	t.Run("the old number in the summary", func(t *testing.T) {
		got, unsure := retitled("PN7", higher, filed+"\n## Summary\n\nRuns from 5 V.\n", "", "out 5 V")
		assert.Equal(t, "out 6 V", got)
		assert.Empty(t, unsure)
	})
	t.Run("a package code", func(t *testing.T) {
		got, unsure := retitled("PN7", higher, filed, "| Size | 0603 | 1 | text |\n", "0603 part, 5 V")
		assert.Equal(t, "0603 part, 6 V", got)
		assert.Empty(t, unsure)
	})
	t.Run("a number that no Package row gives", func(t *testing.T) {
		_, unsure := retitled("PN7", higher, filed, "", "0603 part, 5 V")
		assert.Len(t, unsure, 1)
	})
}
