package circuit_test

import (
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/sparky/circuit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	sheetID     = "art_a1a1a1"
	sheetURL    = "https://example.com/qb125.pdf"
	otherLineID = "bom_q1q1q1"
)

// datasheetRecord writes a datasheet's artifact, with no web address when url
// is empty.
func datasheetRecord(id, url string) string {
	where := "kind: page\nurl: " + url
	if url == "" {
		where = "kind: file\npath: datasheets/qb125.pdf"
	}
	return "---\nid: " + id + "\ntitle: QB125 datasheet\n" + where + "\ncreated: 2026-11-22\n---\n"
}

// numberedPart writes the buffer's part with its number, the list of its
// datasheets, and what follows its pin table.
func numberedPart(number, datasheets, after string) string {
	field := ""
	if number != "" {
		field = "part_number: " + number + "\n"
	}
	return "---\nid: " + bufferPartID + "\ntitle: The buffer\nmanufacturer: Acme\n" + field +
		"lifecycle: active\ndatasheets: " + datasheets + "\ncreated: 2026-11-22\n---\n\n## Package and pinout\n\n" +
		bufferPins() + "\n" + after
}

// orderRows is a table of values with the given rows.
func orderRows(rows string) string {
	return "| Item | Value | Page | Read from |\n| --- | --- | --- | --- |\n" + rows
}

// packageRows list the buffer's packages, and footprint is drawn for one.
const (
	packageRows = "| Package | TSSOP-14 | 1 | text |\n| Package | VQFN-14 | 1 | text |\n"
	footprint   = "Package_SO:TSSOP-14_4.4x5mm_P0.65mm"
)

// qb125 is the scenarios' background: U1 on the line "Buffer", whose selected
// part is QB125 with one datasheet.
func qb125(t *testing.T) *testws.Workspace {
	t.Helper()
	w := buffer(t, bufferPins())
	w.Write("part/"+bufferPartID+".md", numberedPart("QB125", "["+sheetID+"]",
		orderRows(packageRows+"| Orderable QB125PWR | active | 2 | text |\n")))
	w.Write("artifact/"+sheetID+".md", datasheetRecord(sheetID, sheetURL))
	return w
}

// compareRecords checks the intended circuit, which has to have no faults, and
// compares the drawn parts with the records.
func compareRecords(t *testing.T, w *testws.Workspace, text string, drawn ...circuit.DrawnPart) circuit.Records {
	t.Helper()
	r := check(w, text)
	require.Empty(t, said(r))
	return circuit.CompareRecords(r, circuit.Drawing{Parts: drawn})
}

func drawnU1(number, datasheet string) circuit.DrawnPart {
	return circuit.DrawnPart{Ref: "U1", PartNumber: number, Footprint: footprint, Datasheet: datasheet}
}

func TestDrawingMatchesTheRecords(t *testing.T) {
	// The scenario "The drawing matches the records".
	got := compareRecords(t, qb125(t), header, drawnU1("QB125", sheetURL))
	assert.Equal(t, circuit.Records{}, got)
}

func TestFootprintIsForAPackageTheRecordDoesntList(t *testing.T) {
	// The scenario "The footprint is for a package the record doesn't list".
	drawn := drawnU1("QB125", "")
	drawn.Footprint = "Package_TO_SOT_SMD:SOT-23-5"

	got := compareRecords(t, qb125(t), header, drawn)

	assert.Equal(t, circuit.Records{Differences: []string{
		"U1: its footprint, Package_TO_SOT_SMD:SOT-23-5, is for none of the packages in the record of its selected part, " +
			bufferPartID + ", which lists TSSOP-14 and VQFN-14",
	}}, got)
}

func TestSparkyCantTellWhichPackageAFootprintIsFor(t *testing.T) {
	// The scenario "sparky can't tell which package a footprint is for".
	drawn := drawnU1("QB125", "")
	drawn.Footprint = "Custom:Buffer_Module"

	got := compareRecords(t, qb125(t), header, drawn)

	assert.Equal(t, circuit.Records{Warnings: []string{
		"U1: its footprint, Custom:Buffer_Module, wasn't checked against its packages, since sparky knows no package by that name",
	}}, got)
}

func TestPartNumberHasToBeTheSelectedParts(t *testing.T) {
	// The scenario "The part number has to be the selected part's".
	t.Run("an order code the record lists", func(t *testing.T) {
		got := compareRecords(t, qb125(t), header, drawnU1("QB125PWR", ""))
		assert.Equal(t, circuit.Records{}, got)
	})
	for name, number := range map[string]string{"another part's number": "QB1250", "a number that differs inside": "QB1G125"} {
		t.Run(name, func(t *testing.T) {
			got := compareRecords(t, qb125(t), header, drawnU1(number, ""))
			assert.Equal(t, circuit.Records{Differences: []string{
				"U1: the drawing's part number is " + number + ", and the selected part's is QB125",
			}}, got)
		})
	}
}

func TestPartNumberRules(t *testing.T) {
	listed := []struct{ name, number, after, drawn string }{
		{"the record's own number", "QB125", "", "QB125"},
		{"a number of digits alone", "65600001009", "", "65600001009"},
		{"a code in the Value cell", "QB125", orderRows("| Order code | tape: QB125PWR, reel | 2 | text |\n"), "QB125PWR"},
		{"a code in a list", "QB125", "- Ordering information: `QB125PWR`\n", "QB125PWR"},
		{"a code on a list item's next line", "QB125", "- Orderable:\n  QB125DR\n", "QB125DR"},
	}
	for _, c := range listed {
		t.Run(c.name, func(t *testing.T) {
			w := qb125(t)
			w.Write("part/"+bufferPartID+".md", numberedPart(c.number, "[]", c.after))
			assert.Empty(t, compareRecords(t, w, header, drawnU1(c.drawn, "")).Differences)
		})
	}

	const hint = "; if it is an order code of this part, list it in " + bufferPartID +
		" under \"Package and pinout\", in a row such as `| Orderable QB125DR | … |`"
	refused := []struct{ name, number, after, drawn, want string }{
		{"an order code the record doesn't list", "QB125", "", "QB125DR",
			"U1: the drawing's part number is QB125DR, and the selected part's is QB125" + hint},
		{"a code in brackets", "QB125", orderRows("| Orderable | QB125 (not QB125DR) | 2 | text |\n"), "QB125DR",
			"U1: the drawing's part number is QB125DR, and the selected part's is QB125" + hint},
		{"a code a bracket touches", "QB125", orderRows("| Orderable | QB125DR(old) | 2 | text |\n"), "QB125DR",
			"U1: the drawing's part number is QB125DR, and the selected part's is QB125" + hint},
		{"a code in another row", "QB125", orderRows("| Marking | QB125DR | 2 | text |\n"), "QB125DR",
			"U1: the drawing's part number is QB125DR, and the selected part's is QB125" + hint},
		{"a code in fenced lines", "QB125", "```\n- Orderable: QB125DR\n```\n", "QB125DR",
			"U1: the drawing's part number is QB125DR, and the selected part's is QB125" + hint},
		{"a code in a fence that holds a shorter one", "QB125", "````\n```\n- Orderable: QB125DR\n````\n", "QB125DR",
			"U1: the drawing's part number is QB125DR, and the selected part's is QB125" + hint},
		{"a code in a comment", "QB125", "<!--\n- Orderable: QB125DR\n-->\n", "QB125DR",
			"U1: the drawing's part number is QB125DR, and the selected part's is QB125" + hint},
		{"a listed variant that is another part", "65600001009", orderRows("| Orderable | 65600001409 | 2 | text |\n"), "65600001409",
			"U1: the drawing's part number is 65600001409, and the selected part's is 65600001009"},
		{"a listed code that goes on with a digit", "QB125", orderRows("| Orderable | QB1250 | 2 | text |\n"), "QB1250",
			"U1: the drawing's part number is QB1250, and the selected part's is QB125"},
		{"a family name", "1N5817", orderRows("| Orderable | 1N581x | 2 | text |\n"), "1N581x",
			"U1: the drawing's part number is 1N581x, and the selected part's is 1N5817"},
		{"no drawn number", "QB125", "", "",
			"U1: the drawing gives no part number in its MPN field, and the selected part's is QB125"},
		{"a record with no number", "", "", "QB125",
			"U1: the record of its selected part, " + bufferPartID + ", gives no part number to compare the drawing's with"},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			w := qb125(t)
			w.Write("part/"+bufferPartID+".md", numberedPart(c.number, "[]", c.after))
			assert.Equal(t, []string{c.want}, compareRecords(t, w, header, drawnU1(c.drawn, "")).Differences)
		})
	}
}

func TestDatasheetLinkHasToBeTheSelectedParts(t *testing.T) {
	// The scenario "The datasheet link has to be the selected part's".
	t.Run("another datasheet's address", func(t *testing.T) {
		got := compareRecords(t, qb125(t), header, drawnU1("QB125", "https://example.com/other.pdf"))
		assert.Equal(t, circuit.Records{Differences: []string{
			"U1: the drawing's datasheet link is https://example.com/other.pdf, and the selected part's datasheet is at " + sheetURL,
		}}, got)
	})
	t.Run("no link", func(t *testing.T) {
		assert.Equal(t, circuit.Records{}, compareRecords(t, qb125(t), header, drawnU1("QB125", "")))
	})
}

func TestDatasheetLinkRules(t *testing.T) {
	for name, c := range map[string]struct {
		link string
		same bool
	}{
		"http, the host's case, a fragment and a slash": {"HTTP://Example.COM/qb125.pdf/#page=2", true},
		"the path's case": {"https://example.com/QB125.pdf", false},
		"a query":         {sheetURL + "?rev=b", false},
		"no scheme":       {"example.com/qb125.pdf", false},
	} {
		t.Run(name, func(t *testing.T) {
			got := compareRecords(t, qb125(t), header, drawnU1("QB125", c.link))
			assert.Equal(t, c.same, len(got.Differences) == 0, got.Differences)
			assert.Empty(t, got.Warnings)
		})
	}

	const second = "art_b2b2b2"
	two := func(t *testing.T, url string) *testws.Workspace {
		t.Helper()
		w := qb125(t)
		w.Write("part/"+bufferPartID+".md", numberedPart("QB125", "["+sheetID+", "+second+"]", orderRows(packageRows)))
		w.Write("artifact/"+second+".md", datasheetRecord(second, url))
		return w
	}
	t.Run("the second of two datasheets", func(t *testing.T) {
		w := two(t, "https://example.com/second.pdf")
		assert.Equal(t, circuit.Records{}, compareRecords(t, w, header, drawnU1("QB125", "https://example.com/second.pdf")))
	})
	t.Run("a datasheet with no web address", func(t *testing.T) {
		got := compareRecords(t, two(t, ""), header, drawnU1("QB125", "https://example.com/other.pdf"))
		assert.Equal(t, circuit.Records{Warnings: []string{
			"U1: its datasheet link wasn't checked, since a datasheet of its selected part, " + bufferPartID + ", has no web address",
		}}, got)
	})
	t.Run("no datasheet", func(t *testing.T) {
		w := qb125(t)
		w.Write("part/"+bufferPartID+".md", numberedPart("QB125", "[]", orderRows(packageRows)))
		got := compareRecords(t, w, header, drawnU1("QB125", sheetURL))
		assert.Equal(t, circuit.Records{Warnings: []string{
			"U1: its datasheet link wasn't checked, since the record of its selected part, " + bufferPartID + ", has no datasheet",
		}}, got)
	})
}

const (
	withQ1    = header + "  Q1: " + otherLineID + "\n"
	notChosen = "Q1: its BOM line, " + otherLineID + " (\"A line\"), has candidates and none is selected"
)

func TestBOMLineWithCandidatesNeedsASelectedOne(t *testing.T) {
	// The scenario "A BOM line with candidates needs a selected one".
	for name, c := range map[string]struct {
		candidates []string
		want       []string
	}{
		"one candidate, not selected": {[]string{candidate("c1", otherPartID, "proposed")}, []string{notChosen}},
		"two candidates, both set aside": {
			[]string{candidate("c1", otherPartID, "set_aside"), candidate("c2", bufferPartID, "set_aside")},
			[]string{notChosen},
		},
		"no candidates": {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			w := qb125(t)
			w.Write("bom-line/"+otherLineID+".md", lineRecord(otherLineID, c.candidates...))
			// Drawn or not, the line says the same, and nothing else of the part.
			for _, drawn := range [][]circuit.DrawnPart{
				{drawnU1("QB125", "")},
				{drawnU1("QB125", ""), {Ref: "Q1", PartNumber: "X", Datasheet: "https://example.com/x.pdf"}},
			} {
				assert.Equal(t, circuit.Records{Differences: c.want}, compareRecords(t, w, withQ1, drawn...))
			}
		})
	}
}

func TestReportNamesEveryPartThatDiffers(t *testing.T) {
	// The scenario "The report names every part that differs".
	w := qb125(t)
	w.Write("bom-line/"+otherLineID+".md", lineRecord(otherLineID, candidate("c1", otherPartID, "proposed")))

	got := compareRecords(t, w, withQ1, drawnU1("QB1250", "https://example.com/other.pdf"))

	assert.Equal(t, circuit.Records{Differences: []string{
		"U1: the drawing's part number is QB1250, and the selected part's is QB125",
		"U1: the drawing's datasheet link is https://example.com/other.pdf, and the selected part's datasheet is at " + sheetURL,
		notChosen,
	}}, got)
}

func TestPartInOnlyOneOfDrawingAndCircuitIsNotCompared(t *testing.T) {
	got := compareRecords(t, qb125(t), header, circuit.DrawnPart{Ref: "U9", PartNumber: "X"})
	assert.Equal(t, circuit.Records{}, got)
}

func TestPartWhosePinsArentNumberedIsStillCompared(t *testing.T) {
	w := qb125(t)
	w.Edit("part/"+bufferPartID+".md", bufferPins(), "")

	got := compareRecords(t, w, header, drawnU1("QB1250", ""))

	assert.Equal(t, []string{"U1: the drawing's part number is QB1250, and the selected part's is QB125"}, got.Differences)
}
