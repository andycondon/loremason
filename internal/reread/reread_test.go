package reread_test

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/extraction"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/reread"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
	"github.com/andycondon/loremason/schema"
)

const rereadTop = `
part:
  manufacturer: Example Corp
  part_number: AB12
  title_words: "switch"
datasheet:
  artifact: art_7k3m9q
  title: "AB12 sample switch"
summary: "A switch."
`

const filedHeader = `id: part_000000
title: 'Example Corp AB12: switch'
manufacturer: Example Corp
part_number: AB12
lifecycle: active
datasheets:
  - art_7k3m9q
`

func filedRecord(t *testing.T, header, body string) *graph.Node {
	t.Helper()
	rec, errs := record.Parse([]byte("---\n" + header + "---\n\n" + body))
	require.Empty(t, errs)
	return &graph.Node{File: &graph.File{Record: rec}, Fields: rec.Header}
}

func partType(t *testing.T) *registry.Type {
	t.Helper()
	typ, err := coretypes.Registry().Find("part")
	require.NoError(t, err)
	return typ
}

func readAgain(t *testing.T, yaml string, filed *graph.Node) *reread.Result {
	t.Helper()
	f, err := extraction.Parse([]byte(yaml))
	require.NoError(t, err)
	r, err := reread.New(f, partType(t), filed, "art_7k3m9q", "2026-12-27")
	require.NoError(t, err)
	return r
}

func filedRatings(rows ...string) string {
	return "## Ratings\n\n| Item | Value | Condition | Page | Read from |\n| --- | --- | --- | --- | --- |\n" +
		strings.Join(rows, "\n") + "\n"
}

func TestRereadKeepsTheWordingOfASameRow(t *testing.T) {
	r := readAgain(t, rereadTop+`
ratings:
  - {item: "Rated  current, VDE", max: "12", unit: A, condition: "TA = 25 °C", page: 3, read_from: text}
`, filedRecord(t, filedHeader, filedRatings("| Rated current, VDE | max 10 A | TA = 25 °C | 2 | text |")))

	assert.Contains(t, r.Body, "| Rated current, VDE | max 12 A | TA = 25 °C | 3 | text |")
	assert.Contains(t, r.Report(), "Values that changed:\n"+
		"- old: Ratings row: Item: Rated current, VDE; Value: max 10 A; Condition: TA = 25 °C; Page: 2; Read from: text\n"+
		"  new: Ratings row: Item: Rated current, VDE; Value: max 12 A; Condition: TA = 25 °C; Page: 3; Read from: text\n")
	assert.NotContains(t, r.Report(), "weren't matched")
	assert.True(t, r.Breaking)
}

func TestRereadListsARowThatCouldMatchTwo(t *testing.T) {
	r := readAgain(t, rereadTop+`
ratings:
  - {item: Current, max: "3", unit: A, page: 3, read_from: text}
`, filedRecord(t, filedHeader, filedRatings("| Current | max 1 A |  | 2 | text |", "| Current | max 2 A |  | 4 | text |")))

	report := r.Report()
	assert.Contains(t, report, "New rows that weren't matched:\n- Ratings row: Item: Current; Value: max 3 A; Condition: (empty); Page: 3;")
	assert.Contains(t, report, "Value: max 1 A; Condition: (empty); Page: 2;")
	assert.Contains(t, report, "Value: max 2 A; Condition: (empty); Page: 4;")
	assert.True(t, r.Breaking)
}

func TestRereadListsANewRow(t *testing.T) {
	r := readAgain(t, rereadTop+`
ratings:
  - {item: Current, max: "3", unit: A, page: 3, read_from: text}
`, filedRecord(t, filedHeader, filedRatings()))

	assert.Contains(t, r.Report(), "New rows that weren't matched:\n- Ratings row: Item: Current;")
	assert.NotContains(t, r.Report(), "Filed")
	assert.False(t, r.Breaking)
}

func TestRereadListsAFiledRow(t *testing.T) {
	r := readAgain(t, rereadTop, filedRecord(t, filedHeader, filedRatings("| Current | max 1 A | DC | 2 | text |")))

	assert.Equal(t, "Filed rows that weren't matched:\n"+
		"- Ratings row: Item: Current; Value: max 1 A; Condition: DC; Page: 2; Read from: text\n", r.Report())
	assert.NotContains(t, r.Body, "max 1 A")
	assert.True(t, r.Breaking)
}

func TestRereadListsAFactOutsideATable(t *testing.T) {
	r := readAgain(t, rereadTop, filedRecord(t, filedHeader,
		"## Ratings\n\nAll ratings assume still air.\n\n## Package and pinout\n\n- Package: SOT-23\n"))

	assert.Equal(t, "Filed text no longer in the record:\n"+
		"- Ratings: All ratings assume still air.\n"+
		"- Package and pinout: Package: SOT-23\n", r.Report())
	assert.True(t, r.Breaking)
}

func TestRereadIsBreakingWhenAFiledValueIsNoLongerSaid(t *testing.T) {
	for _, c := range []struct {
		filed, value string
		breaking     bool
	}{
		{"-0.5 to 7 V", `min: "-0.5", max: "7", unit: V`, false},
		{"-0.5 V to 7 V", `min: "-0.5", max: "7", unit: V`, false},
		{"-0.5 to 7 V", `min: "-0.5", max: "8", unit: V`, true},
		{"16 VDC", `unlabelled: "16", unit: VDC`, false},
		{"16 VDC", `unlabelled: "16", unit: V`, true},
		{"16 VDC", `max: "16", unit: VDC`, true},
		{"14 pF (typ)", `typ: "14", unit: pF`, false},
		{"1820 mA max", `max: "1820", unit: mA`, false},
		{"max 10 A", `typ: "8", max: "10", unit: A`, false},
		{"max 10 A (pulsed)", `max: "10", unit: A`, true},
		{"max 10 A", `max: "10", unit: A, note: pulsed`, false},
		{"max 10 A", `max: "10?", unit: A`, true},
		{"max 1.250 V", `max: "1250", unit: V`, true},
		{"max 1.250 V", `max: "1.25", unit: V`, false},
		{"max 2.500 V", `max: "2500", unit: V`, true},
		{"max 1,250 V", `max: "1.25", unit: V`, true},
		{"max 1,250 V", `max: "1250", unit: V`, true},
		{"max 1,234,567 V", `max: "1234567", unit: V`, false},
		{"max 10 V rms", `typ: "10", unit: V rms`, true},
		{"10 V rms", `unlabelled: "10", unit: V`, true},
		{"10 V rms", `unlabelled: "10", unit: V peak`, true},
		{"10 V rms", `unlabelled: "10", unit: V rms`, false},
		{"max 10 V rms", `typ: "5", max: "10", unit: V rms`, false},
		{"10 V peak to peak", `typ: "5", unlabelled: "10", unit: V peak to peak`, false},
	} {
		r := readAgain(t, rereadTop+`
ratings:
  - {item: Current, `+c.value+`, page: 3, read_from: text}
`, filedRecord(t, filedHeader, filedRatings("| Current | "+c.filed+" |  | 2 | image |")))

		assert.Equal(t, c.breaking, r.Breaking, "%s against %s", c.filed, c.value)
		assert.Equal(t, c.breaking, strings.Contains(r.Report(), "Values that changed"), "%s against %s", c.filed, c.value)
	}
}

func TestRereadListsAFilledCellUnderAnotherColumn(t *testing.T) {
	r := readAgain(t, rereadTop+`
ratings:
  - {item: Current, max: "1", unit: A, page: 3, read_from: text}
`, filedRecord(t, filedHeader, "## Ratings\n\n| Item | Value | Remark |\n| --- | --- | --- |\n| Current | max 1 A | derate |\n"))

	assert.Contains(t, r.Report(), "Remark: derate")
	assert.True(t, r.Breaking)
}

func TestRereadNamesAnUnsettledRowByItsKeptWording(t *testing.T) {
	r := readAgain(t, rereadTop+`
ratings:
  - item: "Voltage  at 25 °C"
    max: "1,250?"
    unit: V
    page: 5
    read_from: check
    unsettled: [{in: max, readings: ["1.25 V", "1250 V"], looked_at: "the row"}]
`, filedRecord(t, filedHeader, filedRatings("| Voltage at 25 °C | max 1,250? V (unsettled) |  | 5 | check |")))

	assert.Contains(t, r.Body, `Unsettled: Ratings row "Voltage at 25 °C", page 5:`)
	assert.False(t, r.Breaking)
}

func TestRereadListsAFiledExtractionLineTheNewFileLacks(t *testing.T) {
	r := readAgain(t, rereadTop+`
method: "read the images"
ratings:
  - item: Voltage
    max: "1,250?"
    unit: V
    page: 5
    read_from: check
    unsettled: [{in: max, readings: ["1.25 V", "1250 V"], looked_at: "the row"}]
`, filedRecord(t, filedHeader, filedRatings("| Voltage | max 1,250? V (unsettled) |  | 5 | check |")+
		"\n## Extraction\n\n- Method: pdftotext\n"+
		"- Unsettled: Ratings row \"Voltage\", page 4: 1.25 V or 1250 V; looked at: the figure\n"+
		"- Date: 2026-01-02\n- Spot check: pending\n"))

	assert.Equal(t, "Filed text no longer in the record:\n"+
		"- Extraction: Method: pdftotext\n"+
		"  now: Method: read the images\n"+
		"- Extraction: Unsettled: Ratings row \"Voltage\", page 4: 1.25 V or 1250 V; looked at: the figure\n"+
		"  now: Unsettled: Ratings row \"Voltage\", page 5: 1.25 V or 1250 V; looked at: the row\n", r.Report())
	assert.False(t, r.Breaking)
}

func TestRereadIsBreakingWhenASummaryNumberGoes(t *testing.T) {
	for summary, breaking := range map[string]bool{"An old switch.": false, "A 9 V switch.": true} {
		r := readAgain(t, rereadTop, filedRecord(t, filedHeader, "## Summary\n\n"+summary+"\n"))

		assert.Equal(t, breaking, r.Breaking, summary)
		assert.Contains(t, r.Report(), "- Summary: "+summary)
	}
}

func TestRereadIsBreakingWhenANumberInAnErratumChanges(t *testing.T) {
	r := readAgain(t, rereadTop+`
errata:
  - {id: E1, summary: "draws 1250 A"}
`, filedRecord(t, filedHeader, "## Errata\n\n- E1: draws 1.250 A\n"))

	assert.Contains(t, r.Report(), "- Errata: E1: draws 1.250 A\n")
	assert.True(t, r.Breaking)
}

func TestRereadIsBreakingWhenASummaryNumberChanges(t *testing.T) {
	r := readAgain(t, strings.Replace(rereadTop, "A switch.", "A 1250 V switch.", 1),
		filedRecord(t, filedHeader, "## Summary\n\nA 1.250 V switch.\n"))

	assert.Contains(t, r.Report(), "- Summary: A 1.250 V switch.\n")
	assert.True(t, r.Breaking)
}

func TestRereadListsATableRowUnderItsHeadings(t *testing.T) {
	r := readAgain(t, rereadTop, filedRecord(t, filedHeader,
		"## Ratings\n\n| Symbol | Max (V) | |\n| --- | --- | --- |\n| VCC | 5.5 | |\n| VIO |  | abs | 7 |\n"))

	assert.Equal(t, "Filed text no longer in the record:\n"+
		"- Ratings: Symbol: VCC; Max (V): 5.5; (no heading): (empty)\n"+
		"- Ratings: Symbol: VIO; Max (V): (empty); (no heading): abs; (no heading): 7\n", r.Report())
	assert.True(t, r.Breaking)
}

func TestRereadAddsALinkAndKeepsTheLifecycle(t *testing.T) {
	header := strings.Replace(filedHeader, "art_7k3m9q", "art_000000", 1)
	r := readAgain(t, rereadTop, filedRecord(t, header, ""))

	require.Contains(t, r.Values, "datasheets")
	assert.Equal(t, []any{"art_000000", "art_7k3m9q"}, r.Values["datasheets"].Plain())
	assert.Equal(t, "active", r.Values["lifecycle"].Plain())
	assert.NotContains(t, r.Values, "title")
	assert.False(t, r.Breaking)

	assert.NotContains(t, readAgain(t, rereadTop, filedRecord(t, filedHeader, "")).Values, "datasheets")
}

// titled is the filed header with the title given.
func titled(title string) string {
	return strings.Replace(filedHeader, "Example Corp AB12: switch", title, 1)
}

func TestRereadCorrectsARatingInTheTitle(t *testing.T) {
	r := readAgain(t, rereadTop+`
ratings:
  - {item: Current, max: "3", unit: A, page: 3, read_from: text}
`, filedRecord(t, titled("Example Corp AB12: 2 A switch"), filedRatings("| Current | max 2 A |  | 2 | text |")))

	require.Contains(t, r.Values, "title")
	assert.Equal(t, "Example Corp AB12: 3 A switch", r.Values["title"].Plain())
	assert.Contains(t, r.Report(), "Header changes:\n- title: Example Corp AB12: 2 A switch -> Example Corp AB12: 3 A switch\n")
	assert.NotContains(t, r.Report(), "to settle")
	assert.True(t, r.Breaking)
}

func TestRereadOfATitleTakingTheOneFormIsNotBreaking(t *testing.T) {
	r := readAgain(t, rereadTop+`
ratings:
  - {item: Voltage, max: "16", unit: V, page: 3, read_from: text}
`, filedRecord(t, titled("Example Corp AB12: 16.0 V switch"), filedRatings("| Voltage | max 16 V |  | 3 | text |")))

	require.Contains(t, r.Values, "title")
	assert.Equal(t, "Example Corp AB12: 16 V switch", r.Values["title"].Plain())
	assert.Equal(t, "Header changes:\n- title: Example Corp AB12: 16.0 V switch -> Example Corp AB12: 16 V switch\n", r.Report())
	assert.False(t, r.Breaking)
}

func TestRereadListsATitleRatingItCantTrace(t *testing.T) {
	const yaml = rereadTop + `
ratings:
  - {item: Input, max: "5", unit: V, page: 3, read_from: text}
  - {item: Output, max: "5", unit: V, page: 3, read_from: text}
`
	rows := filedRatings("| Input | max 5 V |  | 3 | text |", "| Output | max 5 V |  | 3 | text |",
		"| Surge | max 9 A |  | 3 | text |")
	for name, c := range map[string]struct{ title, listed string }{
		"that no row gives":     {"Example Corp AB12: 7 W switch", "7 W: no filed row gives it as a value"},
		"that two rows give":    {"Example Corp AB12: 5 V switch", "5 V: several filed rows give it"},
		"whose row has no pair": {"Example Corp AB12: 9 A switch", `9 A: the filed row "Surge" that gives it has no match`},
	} {
		t.Run(name, func(t *testing.T) {
			r := readAgain(t, yaml, filedRecord(t, titled(c.title), rows))

			assert.NotContains(t, r.Values, "title")
			assert.Contains(t, r.Report(), "Ratings in the title to settle:\n- "+c.listed)
		})
	}
}

func TestRereadRefusesAnotherPartNumber(t *testing.T) {
	f, err := extraction.Parse([]byte(rereadTop))
	require.NoError(t, err)
	filed := filedRecord(t, strings.Replace(filedHeader, "AB12\n", "CD34\n", 1), "")

	_, err = reread.New(f, partType(t), filed, "art_7k3m9q", "2026-12-27")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "AB12")
	assert.Contains(t, err.Error(), "CD34")
}

func TestRereadOfTheSameFileListsNothing(t *testing.T) {
	data, err := os.ReadFile("../extraction/testdata/full.yaml")
	require.NoError(t, err)
	full := string(data)
	// No rating of full gives the 5 V of its title, so the title loses it.
	require.Contains(t, full, "5 V, 1.25 A linear")
	traced := strings.Replace(full, "5 V, 1.25 A linear", "1.25 A linear", 1)
	f, err := extraction.Parse([]byte(traced))
	require.NoError(t, err)
	opts, err := f.Options(partType(t), "art_7k3m9q", "2026-01-02")
	require.NoError(t, err)
	rec, errs := record.Parse([]byte(graph.Render(partType(t), "part_000000", f.Title(), time.Time{}, opts)))
	require.Empty(t, errs)

	r := readAgain(t, traced, &graph.Node{File: &graph.File{Record: rec}, Fields: rec.Header})

	assert.Equal(t, "Every row was matched and nothing is left out.\n", r.Report())
	assert.False(t, r.Breaking)
}

// ---- the records that cite a row ----

// rigPack is a type that cites rows under names of its own.
var rigPack = registry.Pack{Name: "rigs", FS: fstest.MapFS{
	"types.yaml": {Data: []byte(`types:
  rig:
    prefix: rig
    layer: committing
    meaning: [title, body]
    subrecords:
      legs:
        type: leg
        cites_rows: {edge: source, item: row, condition: under, accepts: allows}
        edges:
          source: {to: [part], propagates: false}
    template: |
      legs: []
    body: |
      _What the rig is._
`)},
	"rig.json": {Data: []byte(`{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://github.com/andycondon/loremason/packs/rigs/schema/rig.json",
  "type": "object",
  "properties": {
    "id": {"type": "string"},
    "title": {"type": "string"},
    "created": {"type": "string"},
    "mentions": {"type": "array"},
    "allows": {"type": "array"},
    "legs": {"type": "array", "items": {"type": "object", "properties": {
      "id": {"type": "string"},
      "source": {},
      "pull": {"$ref": "#/$defs/reading"},
      "push": {"$ref": "#/$defs/reading"}
    }}}
  },
  "$defs": {"reading": {"type": "object", "properties": {"row": {"type": "string"}, "under": {"type": "string"}}}}
}`)},
}}

// citedPart is the filed part with the given ratings, loaded from a workspace
// that holds a rig with the given header lines, which cite it. sections follow
// the ratings in the part's body.
func citedPart(t *testing.T, ratings []string, rig string, sections ...string) *graph.Node {
	t.Helper()
	reg, err := registry.Parse(schema.FS, rigPack)
	require.NoError(t, err)
	w := testws.NewWith(t, reg, map[string]string{
		"part/part_000000.md": "---\n" + filedHeader + "---\n\n" + filedRatings(ratings...) + strings.Join(sections, ""),
		"rig/rig_7k3m9q.md":   "---\nid: rig_7k3m9q\ntitle: Bench rig\ncreated: 2026-12-27\n" + rig + "---\n",
	})
	g, ds, err := graph.Load(w.Root, reg, nil)
	require.NoError(t, err)
	require.Empty(t, ds)
	part := g.Node("part_000000")
	require.NotNil(t, part)
	return part
}

const citedHeading = "Records that cite wording whose numbers changed:\n"

func TestRereadNamesARecordThatCitesRewrittenWording(t *testing.T) {
	const was, now = "470 to 1,000 µF", "470 to 1000 µF"
	for _, c := range []struct {
		place                   string
		item, condition         string // the filed row's
		newItem, newCondition   string
		accepts, accepted, note string
	}{
		{place: "Item", item: "Load " + was, condition: "DC", newItem: "Load " + now, newCondition: "DC"},
		{place: "Condition", item: "Ripple", condition: was, newItem: "Ripple", newCondition: now},
		{
			place: "accepted Condition", item: "Ripple", condition: was, newItem: "Ripple", newCondition: now,
			accepts: "allows: ['" + was + "']\n",
			note:    "  its accepted conditions hold the old Condition too: change it there as well\n",
		},
		{
			place: "accepted Condition that stays", item: "Load " + was, condition: "DC", newItem: "Load " + now,
			newCondition: "DC", accepts: "allows: [DC]\n",
		},
	} {
		t.Run(c.place, func(t *testing.T) {
			part := citedPart(t, []string{"| " + c.item + " | max 1 A | " + c.condition + " | 2 | text |"},
				c.accepts+"legs:\n  - {id: l1, source: part_000000, pull: {row: ' "+c.item+"', under: '"+c.condition+"'}}\n")

			r := readAgain(t, rereadTop+`
ratings:
  - {item: "`+c.newItem+`", max: "1", unit: A, condition: "`+c.newCondition+`", page: 2, read_from: text}
`, part)

			assert.Equal(t, citedHeading+
				"- rig_7k3m9q (rig) Bench rig: l1, pull\n"+
				"  old: Item: "+c.item+"; Condition: "+c.condition+"\n"+
				"  new: Item: "+c.newItem+"; Condition: "+c.newCondition+"\n"+
				c.note, r.Report())
			assert.False(t, r.Breaking)
		})
	}
}

func TestRereadNamesBothRowsARecordCites(t *testing.T) {
	part := citedPart(t, []string{
		"| Ripple | max 1 A | 470 to 1,000 µF | 2 | text |",
		"| Surge | max 2 A | 1,000 µF | 2 | text |",
	}, "legs:\n  - {id: l1, source: part_000000, pull: {row: Ripple, under: '470 to 1,000 µF'}, "+
		"push: {row: Surge, under: '1,000 µF'}}\n")

	r := readAgain(t, rereadTop+`
ratings:
  - {item: Ripple, max: "1", unit: A, condition: "470 to 1000 µF", page: 2, read_from: text}
  - {item: Surge, max: "2", unit: A, condition: "1000 µF", page: 2, read_from: text}
`, part)

	assert.Contains(t, r.Report(), "l1, pull\n  old: Item: Ripple;")
	assert.Contains(t, r.Report(), "l1, push\n  old: Item: Surge;")
}

func TestRereadDoesNotNameARecordThatCitesOtherRows(t *testing.T) {
	part := citedPart(t, []string{
		"| Ripple | max 1 A | 470 to 1,000 µF | 2 | text |",
		"| Ripple | max 2 A | DC | 2 | text |",
		"| Leakage | max 3 A |  | 2 | text |",
	}, "legs:\n"+
		"  - {id: l1, source: part_000000, pull: {row: Ripple, under: DC}, push: {row: Leakage}}\n"+
		"  - {id: l2, source: part_000000, pull: {row: Ripple}, push: {row: Missing, under: '470 to 1,000 µF'}}\n"+
		"  - {id: l3, source: part_000000, pull: {row: 'Reel of 1,000'}}\n",
		"\n## Package and pinout\n\n| Item | Value | Page | Read from |\n| --- | --- | --- | --- |\n"+
			"| Reel of 1,000 | tape | 2 | text |\n")

	r := readAgain(t, rereadTop+`
ratings:
  - {item: Ripple, max: "1", unit: A, condition: "470 to 1000 µF", page: 2, read_from: text}
  - {item: Ripple, max: "2", unit: A, condition: DC, page: 2, read_from: text}
  - {item: Leakage, max: "4", unit: A, page: 2, read_from: text}
package:
  - {item: Reel of 1000, value: tape, page: 2, read_from: text}
`, part)

	assert.Contains(t, r.Body, "470 to 1000 µF")
	assert.Contains(t, r.Report(), "Values that changed:")
	// The package row is rewritten too, and a citation can't name it.
	assert.Contains(t, r.Body, "Reel of 1000")
	assert.NotContains(t, r.Report(), citedHeading)
}
