package ratingcell_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/andycondon/loremason/internal/ratingcell"
)

func TestClaims(t *testing.T) {
	value := func(l ratingcell.Label, text string) ratingcell.Claim {
		return ratingcell.Claim{Kind: ratingcell.Value, Label: l, Text: text}
	}
	note := func(text string) ratingcell.Claim { return ratingcell.Claim{Kind: ratingcell.Note, Text: text} }
	text := func(s string) ratingcell.Claim { return ratingcell.Claim{Text: s} }
	const none, lo, typ, hi = ratingcell.Unlabelled, ratingcell.Min, ratingcell.Typ, ratingcell.Max

	for cell, want := range map[string][]ratingcell.Claim{
		"":                                nil,
		"min 4.5 V, max 5.5 V":            {value(lo, "4.5 V"), value(hi, "5.5 V")},
		"5 A maximum":                     {value(hi, "5 A")},
		"14 pF (typ)":                     {value(typ, "14 pF")},
		"16 V (at 85 °C)":                 {note("at 85 °C"), value(none, "16 V")},
		"4.5 to 5.5 V":                    {value(lo, "4.5 V"), value(hi, "5.5 V")},
		"4.5-5.5V":                        {value(lo, "4.5 V"), value(hi, "5.5V")},
		"5.5 V to 4.5 V":                  {value(lo, "4.5 V"), value(hi, "5.5 V")},
		"500 mV to 1 V":                   {value(lo, "500 mV"), value(hi, "1 V")},
		"1.2 kV - 900 V":                  {value(lo, "900 V"), value(hi, "1.2 kV")},
		"5.5 VDC to 4.5 V":                {value(lo, "4.5 V"), value(hi, "5.5 VDC")},
		"10 mm to 2 cm":                   {text("10 mm to 2 cm")},
		"4.5 ~ 5.5 V":                     {value(lo, "4.5 V"), value(hi, "5.5 V")},
		"5 A ~6 A":                        {text("5 A ~6 A")},
		"1,250 V to 800 V":                {value(lo, "1,250 V"), value(hi, "800 V")},
		"-40 to -10 °C":                   {value(lo, "-40 °C"), value(hi, "-10 °C")},
		"5 V -3 V":                        {text("5 V -3 V")},
		"1.5e-3 A":                        {value(none, "1.5e-3 A")},
		"5 V peak to peak":                {value(none, "5 V peak to peak")},
		"5 V total 3":                     {text("5 V total 3")},
		"< 5 V":                           {value(none, "< 5 V")},
		"4.5 to 5.5 V max":                {text("4.5 to 5.5 V max")},
		"11.8 mΩ typ 14.8 mΩ max":         {text("11.8 mΩ typ 14.8 mΩ max")},
		"max 5 V, see the derating graph": {text("max 5 V, see the derating graph")},
	} {
		t.Run(cell, func(t *testing.T) { assert.Equal(t, want, ratingcell.Claims(cell)) })
	}
}

func TestTextClaimsReadNoValue(t *testing.T) {
	assert.Equal(t, []ratingcell.Claim{{Kind: ratingcell.Note, Text: "typ"}, {Text: "output, 5 V"}},
		ratingcell.TextClaims("output, 5 V (typ)"))
}
