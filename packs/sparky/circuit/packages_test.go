package circuit_test

import (
	"testing"

	"github.com/andycondon/loremason/packs/sparky/circuit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// judged compares U1, drawn with a footprint, against a record whose pinout
// section holds what is given after its pin table.
func judged(t *testing.T, after, drawnFootprint string) circuit.Records {
	t.Helper()
	w := qb125(t)
	w.Write("part/"+bufferPartID+".md", numberedPart("QB125", "[]", after))
	drawn := drawnU1("QB125", "")
	drawn.Footprint = drawnFootprint
	return compareRecords(t, w, header, drawn)
}

// packageRow is a table with one Package row of the given value.
func packageRow(value string) string {
	return orderRows("| Package | " + value + " | 1 | text |\n")
}

func TestFootprintThatIsForAListedPackage(t *testing.T) {
	const (
		ti   = "PW (TSSOP, 14), body 5.00 mm x 4.40 mm (nom); RGY (VQFN, 14), body 3.50 mm x 3.50 mm (nom)"
		logi = "DBV (SOT-23, 5): package 2.9 mm x 2.8 mm, body 2.9 mm x 1.6 mm. DCK (SC-70, 5): package 2 mm x 2.1 mm. " +
			"DRL (SOT-553, 5): package 1.6 mm x 1.6 mm. Nominal values"
		smb = "DO-214AA (SMB J-Bend), molded plastic body over glass passivated junction"
	)
	for name, c := range map[string]struct{ after, footprint string }{
		"a TI row":                   {packageRow(ti), "Package_SO:TSSOP-14_4.4x5mm_P0.65mm"},
		"a row's second package":     {packageRow(ti), "Package_DFN_QFN:VQFN-14-1EP_3.5x3.5mm_P0.5mm"},
		"a first sentence":           {packageRow(logi), "Package_TO_SOT_SMD:SOT-23-5"},
		"a later sentence":           {packageRow(logi), "Package_TO_SOT_SMD:SOT-353_SC-70-5"},
		"a count in the name":        {packageRow(logi), "Package_TO_SOT_SMD:SOT-553"},
		"a count in words":           {packageRow("SO-8 (8 pins)"), "Package_SO:SOIC-8_3.9x4.9mm_P1.27mm"},
		"a count in words alone":     {packageRow("SOIC, 8 pins"), "Package_SO:SO-8_3.9x4.9mm_P1.27mm"},
		"a count before dimensions":  {packageRow("QFN-60, 7 x 7 mm"), "Package_DFN_QFN:QFN-60-1EP_7x7mm_P0.4mm"},
		"either name":                {packageRow("PW (SOP/TSSOP, 14)"), "TSSOP-14_4.4x5mm_P0.65mm"},
		"either name, the other":     {packageRow("PW (SOP/TSSOP, 14)"), "SOP-14"},
		"DO-214AA is SMB":            {packageRow(smb), "Diode_SMD:D_SMB"},
		"DO-214AB is SMC":            {packageRow("DO-214AB"), "Diode_SMD:D_SMC"},
		"DO-214AC is SMA":            {packageRow("DO-214AC"), "Diode_SMD:D_SMA"},
		"DO-41 among other pieces":   {packageRow("DO-41 (Plastic), axial leads"), "Diode_THT:D_DO-41_SOD81_P10.16mm_Horizontal"},
		"SOT-353 is SC-70 with 5":    {packageRow("SC-70-5"), "SOT-353"},
		"SOT-363 is SC-70 with 6":    {packageRow("SC-70, 6 pins"), "SOT-363"},
		"SOT-563 has 6":              {packageRow("SOT-563"), "SOT-563"},
		"DIP and PDIP are one":       {packageRow("N (PDIP, 14)"), "Package_DIP:DIP-14_W7.62mm"},
		"plain SOT-23 has 3 pins":    {packageRow("SOT-23, 3 pins"), "Package_TO_SOT_SMD:SOT-23"},
		"a list line":                {"- Package: TSSOP-14\n", footprint},
		"a wrapped list line":        {"- Packages: D (SOIC, 14); DB (SSOP, 14);\nPW (TSSOP, 14)\n", footprint},
		"a list line of a variant":   {"- Packages, QB125: PW (TSSOP, 14) (page 1)\n", footprint},
		"beside an unknown package":  {packageRow("W (CFP, 14); PW (TSSOP, 14)"), footprint},
		"a pair that differs beside": {packageRow("SOP-14; TSSOP-14"), footprint},
		"a pin count before a name":  {packageRow("8-pin SOIC"), "SOIC-8"},
		"two names joined by and":    {packageRow("SOIC-14 and TSSOP-14"), footprint},
		"an own row beside another's": {
			"- Packages, QC999: D (SOIC, 14)\n- Packages, QB125: PW (TSSOP, 14)\n", footprint,
		},
		"an own row that goes on from the number": {
			"- Packages, QB125: D (SOIC, 14)\n- Packages, QB125A: PW (TSSOP, 14)\n", footprint,
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, circuit.Records{}, judged(t, c.after, c.footprint))
		})
	}
}

func TestFootprintThatIsForNoListedPackage(t *testing.T) {
	for name, c := range map[string]struct{ after, footprint, listed string }{
		"another count":               {packageRow("TSSOP-14"), "TSSOP-16", "TSSOP-14"},
		"another name":                {packageRow("TSSOP-14"), "SOIC-14", "TSSOP-14"},
		"TSSOP is not SSOP":           {packageRow("SSOP-14"), "TSSOP-14", "SSOP-14"},
		"loose names, other counts":   {packageRow("SOIC-14"), "SOP-16", "SOIC-14"},
		"plain SOT-23 has 3 pins":     {packageRow("SOT-23-5"), "SOT-23", "SOT-23-5"},
		"two DO packages":             {packageRow("DO-214AA (SMB J-Bend)"), "D_SMA", "DO-214AA and SMB"},
		"a dimension is no pin count": {packageRow("SOIC-8"), "QFN-7x7mm", "SOIC-8"},
		"several, each once":          {packageRow("SOP/TSSOP, 14"), "SOT-23-5", "SOP-14 and TSSOP-14"},
		"another part's row": {
			"- Packages, QC999: D (SOIC, 14)\n- Packages, QB125: PW (TSSOP, 14)\n", "SOIC-14", "TSSOP-14",
		},
		"another part's unknown package": {
			"- Packages, QC999: W (CFP, 14)\n- Packages, QB125: PW (TSSOP, 14)\n", "SOT-23-5", "TSSOP-14",
		},
		"a description after a semicolon": {packageRow("TSSOP-14; body 5.00 mm x 4.40 mm"), "SOT-23-5", "TSSOP-14"},
		"a qualified name":                {packageRow("PowerPAK SO-8"), "TSSOP-14", "PowerPAK SO-8"},
	} {
		t.Run(name, func(t *testing.T) {
			got := judged(t, c.after, c.footprint)
			assert.Equal(t, circuit.Records{Differences: []string{
				"U1: its footprint, " + c.footprint + ", is for none of the packages in the record of its selected part, " +
					bufferPartID + ", which lists " + c.listed,
			}}, got)
		})
	}
}

func TestFootprintThatCantBeChecked(t *testing.T) {
	const (
		cantTell = "since sparky can't tell whether it is for one that the record"
		noName   = "since sparky knows no package by that name"
		notAll   = "since sparky doesn't know every package that the record"
		none     = "since the record of its selected part, " + bufferPartID + ", lists none under \"Package and pinout\""
	)
	for name, c := range map[string]struct{ after, footprint, why string }{
		"no count in the record":        {packageRow("SOT-23"), "SOT-23", cantTell},
		"no count in the footprint":     {packageRow("TSSOP-14"), "TSSOP", cantTell},
		"a dimension after a name":      {packageRow("QFN, 7 x 7 mm"), "QFN-7", cantTell},
		"SOP and SOIC":                  {packageRow("SOIC-14"), "SOP-14", cantTell},
		"SOP and SSOP":                  {packageRow("SSOP-14"), "SOP-14", cantTell},
		"SOP and TSSOP":                 {packageRow("SOP-14"), "TSSOP-14", cantTell},
		"QFN and VQFN":                  {packageRow("VQFN-14"), "QFN-14", cantTell},
		"QFN and WQFN":                  {packageRow("QFN-14"), "WQFN-14", cantTell},
		"MSOP and VSSOP":                {packageRow("MSOP-8"), "VSSOP-8", cantTell},
		"a listed name it doesn't know": {packageRow("W (CFP, 14); TSSOP-14"), "SOIC-14", notAll},
		"a later unknown package":       {packageRow("TSSOP-14. W (CFP, 14)"), "SOIC-14", notAll},
		"only unknown packages":         {packageRow("Top SMD 5050 style, 4 pads"), "SOIC-4", notAll},
		"part of a longer word":         {packageRow("DFN2x2_8L, 8 pins"), "DFN-8", notAll},
		"no packages listed":            {"", footprint, none},
		"not the package quantities":    {"- Package quantities: TSSOP-14 2000\n", footprint, none},
		"no name in the footprint":      {packageRow("TSSOP-14"), "Package_SO:Custom", noName},
		"a name only in the library":    {packageRow("TSSOP-14"), "TSSOP-14:Custom", noName},
		"a name after a hyphen":         {packageRow("DFN-8"), "U-DFN-8", noName},
		"a qualified footprint":         {packageRow("SO-8 (8 pins)"), "Package_SO:PowerPAK_SO-8_Single", cantTell},
		"a qualified record":            {packageRow("PowerPAK SO-8"), "Package_SO:SOIC-8_3.9x4.9mm_P1.27mm", cantTell},
		"a piece before the name":       {packageRow("DIP-14"), "Oscillator_DIP-14", cantTell},
		"a later counted word":          {packageRow("TSSOP-14; SO8"), "SOIC-8", notAll},
	} {
		t.Run(name, func(t *testing.T) {
			got := judged(t, c.after, c.footprint)
			assert.Empty(t, got.Differences)
			require.Len(t, got.Warnings, 1)
			assert.Contains(t, got.Warnings[0], "U1: its footprint, "+c.footprint+", wasn't checked against its packages, "+c.why)
		})
	}
}

func TestPartWithNoFootprintDrawnIsWarnedOf(t *testing.T) {
	got := judged(t, packageRow("TSSOP-14"), "")
	assert.Equal(t, circuit.Records{Warnings: []string{
		"U1: its footprint wasn't checked against its packages, since the drawing gives it none",
	}}, got)
}
