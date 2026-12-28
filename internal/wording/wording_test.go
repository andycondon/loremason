package wording

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSameTextKeepsTheFiledWording(t *testing.T) {
	for name, c := range map[string]struct{ filed, read, kept string }{
		"spacing":                    {"TA=20°C", "TA = 20 °C", "TA=20°C"},
		"one degree symbol":          {"20 ℃", "20 °C", "20 ℃"},
		"one micro sign":             {"5 μF", "5 µF", "5 μF"},
		"one ohm":                    {"5 \u2126", "5 \u03a9", "5 \u2126"},
		"a minus sign":               {"\u221240 °C", "-40 °C", "\u221240 °C"},
		"grouped":                    {"470 to 1,000 µF", "470 to 1000 µF", "470 to 1000 µF"},
		"decimal comma":              {"1,000 V", "1 V", "1 V"},
		"point as printed":           {"1.250 V", "1250 V", "1250 V"},
		"zeros dropped from filed":   {"VCC = 5.0 V", "VCC = 5 V", "VCC = 5 V"},
		"zeros dropped from read":    {"5 V", "5.00 V", "5 V"},
		"a plus sign":                {"-40 to +85 °C", "-40 to 85 °C", "-40 to +85 °C"},
		"filed is in the one form":   {"1000 h", "1,000 h", "1000 h"},
		"the only rewriting":         {"0,5 A", "0,5 A", "0.5 A"},
		"a rewriting of filed":       {"1 000 h", "1,000 h", "1000 h"},
		"held, same digits":          {"1,250 V", "1,250? V", "1,250? V"},
		"held in filed only":         {"1,250? V", "1250 V", "1250 V"},
		"a name as written":          {"see Table 6.10", "see Table 6.10", "see Table 6.10"},
		"times sign is no letter":    {"2x1,000 µF", "2x1000 µF", "2x1000 µF"},
		"a number joined to letters": {"VCC1 = 5.0 V", "VCC1 = 5 V", "VCC1 = 5 V"},
	} {
		t.Run(name, func(t *testing.T) {
			kept, same := Same(c.filed, c.read)
			assert.True(t, same)
			assert.Equal(t, c.kept, kept)
		})
	}
}

func TestSameTextTellsTextsApart(t *testing.T) {
	for name, c := range map[string]struct{ filed, read string }{
		"space parts words":       {"ab", "a b"},
		"space parts a name":      {"VCC1", "VCC 1"},
		"case":                    {"5 mW", "5 MW"},
		"another symbol":          {"< 5 V", "≤ 5 V"},
		"a minus":                 {"-5 V", "5 V"},
		"a plus that adds":        {"1+5", "1 5"},
		"another number":          {"1,000 V", "100 V"},
		"the one form's point":    {"1250 V", "1.250 V"},
		"held, other digits":      {"1250 V", "1,250? V"},
		"held, zeros":             {"5.0 V", "5? V"},
		"a table":                 {"Table 6.10", "Table 6.1"},
		"a short form":            {"Rev. 2.0", "Rev. 2"},
		"a page":                  {"page 1,000", "page 1000"},
		"joined to letters":       {"E1.0", "E1"},
		"word order":              {"DC, 5 V", "5 V, DC"},
		"a word added":            {"5 V", "5 V DC"},
		"a mark that is not held": {"why?", "why"},
	} {
		t.Run(name, func(t *testing.T) {
			_, same := Same(c.filed, c.read)
			assert.False(t, same)
		})
	}
}
