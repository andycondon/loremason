package extraction_test

import (
	_ "embed"
	"flag"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/extraction"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws/coretypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite testdata/record.md with what is rendered")

// full is a file with something in every field.
//
//go:embed testdata/full.yaml
var full string

func partType(t *testing.T) *registry.Type {
	t.Helper()
	typ, err := coretypes.Registry().Find("part")
	require.NoError(t, err)
	return typ
}

func body(t *testing.T, yaml string) string {
	t.Helper()
	f, err := extraction.Parse([]byte(yaml))
	require.NoError(t, err)
	opts, err := f.Options(partType(t), "art_7k3m9q", "2026-12-27")
	require.NoError(t, err)
	return opts.Body
}

func TestOptionsFillEverySection(t *testing.T) {
	f, err := extraction.Parse([]byte(full))
	require.NoError(t, err)
	typ := partType(t)
	opts, err := f.Options(typ, "art_7k3m9q", "2026-12-27")
	require.NoError(t, err)

	got := graph.Render(typ, "part_000000", f.Title(), time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC), opts)
	if *update {
		require.NoError(t, os.WriteFile("testdata/record.md", []byte(got), 0o644))
	}
	want, err := os.ReadFile("testdata/record.md")
	require.NoError(t, err)
	assert.Equal(t, string(want), got)

	guides := 0
	for _, line := range strings.Split(typ.Body, "\n") {
		if strings.HasPrefix(line, "_") {
			guides++
			assert.NotContains(t, got, line)
		}
	}
	assert.Positive(t, guides)
}

func TestNoErrataSaysNoneListed(t *testing.T) {
	got := body(t, "errata: []\n")
	assert.Contains(t, got, "## Errata\n\nNone listed\n")
}

func TestRatingValueForm(t *testing.T) {
	for _, c := range []struct{ entry, want string }{
		{`max: "5.5", min: "4.5", unit: V`, "min 4.5 V, max 5.5 V"},
		{`unlabelled: "250", unit: V`, "unlabelled 250 V"},
		{`unlabelled: "350 ± 5", unit: "°C"`, "unlabelled 350 ± 5 °C"},
		{`typ: short`, "typ short"},
		{`max: "800", unit: "µA", note: "the limit doubles below 10 V"`, "max 800 µA (the limit doubles below 10 V)"},
		{`statement: "as close to the input pin as possible"`, "as close to the input pin as possible"},
	} {
		got := body(t, "ratings: [{item: X, "+c.entry+"}]\n")
		assert.Contains(t, got, "\n| X | "+c.want+" |  |  |  |\n", c.entry)
	}
}

func TestJudgedNumberSaysWhy(t *testing.T) {
	got := body(t, `
ratings:
  - item: X
    max: "1.25"
    unit: A
    judged: [{in: max, reading: "1.25 A", reason: "the other values in this table use a decimal comma"}]
`)
	assert.Contains(t, got, "| max 1.25 A (read as 1.25 A: the other values in this table use a decimal comma) |")

	// Readings follow the cell's order: one reason is said once, two apiece.
	two := `
ratings:
  - item: X
    typ: "1"
    max: "1.25"
    unit: V
    judged:
      - {in: max, reading: "1.25 V", reason: %s}
      - {in: typ, reading: "1 V", reason: a}
`
	assert.Contains(t, body(t, strings.Replace(two, "%s", "a", 1)), "| typ 1 V, max 1.25 V (read as 1 V, 1.25 V: a) |")
	assert.Contains(t, body(t, strings.Replace(two, "%s", "b", 1)), "| typ 1 V, max 1.25 V (read as 1 V: a; 1.25 V: b) |")

	got = body(t, `
ratings:
  - item: X
    max: "2"
    condition: "below 1.5 V"
    page: 3
    judged: [{in: condition, reading: "1.5 V", reason: r}]
`)
	assert.Contains(t, got, "| X | max 2 | below 1.5 V | 3 |  |\n")
	assert.Contains(t, got, `- Ratings row "X", condition "below 1.5 V", page 3: read as 1.5 V: r`+"\n")

	got = body(t, `
errata:
  - id: E1
    summary: "overshoots by 1.5 V"
    judged: [{in: summary, reading: "1.5 V", reason: r}]
`)
	assert.Contains(t, got, "## Errata\n\n- E1: overshoots by 1.5 V (read as 1.5 V: r)\n")
}

func TestHeldNumberStaysHeld(t *testing.T) {
	got := body(t, `
ratings:
  - item: Reverse voltage
    min: "1,250?"
    unit: V
    page: 5
    unsettled: [{in: min, readings: ["1.25 V", "1250 V"], looked_at: "the rest of the row"}]
`)
	assert.Contains(t, got, "| min 1,250? V (unsettled) |")
	assert.Contains(t, got, `- Unsettled: Ratings row "Reverse voltage", page 5: 1.25 V or 1250 V; looked at: the rest of the row`+"\n")
}

func TestCellNotesKeepTheirOrder(t *testing.T) {
	got := body(t, `
ratings:
  - item: X
    typ: "1"
    max: "1,250?"
    unit: V
    note: "the limit doubles below 10 V"
    judged: [{in: typ, reading: "1 V", reason: a}]
    unsettled: [{in: max, readings: ["1.25 V", "1250 V"], looked_at: "the rest of the row"}]
`)
	assert.Contains(t, got, "\n| X | typ 1 V, max 1,250? V (the limit doubles below 10 V) (read as 1 V: a) (unsettled) |  |  |  |\n")
}

func TestPackageValueBothJudgedAndHeld(t *testing.T) {
	got := body(t, `
package:
  - item: Height
    value: "1.5 mm to 1,250? mm"
    judged: [{in: value, reading: "1.5 mm", reason: a}]
    unsettled: [{in: value, readings: ["1.25 mm", "1250 mm"], looked_at: "the drawing"}]
`)
	assert.Contains(t, got, "\n| Height | 1.5 mm to 1,250? mm (read as 1.5 mm: a) (unsettled) |  |  |\n")
}

func TestOptionsRefuseAChangedTemplate(t *testing.T) {
	for _, c := range []struct{ old, new, names string }{
		{"## Errata", "## Errata\n\n## Thermals", "Thermals"},
		{"## Errata", "## Faults", "Faults"},
		{"| Condition |", "| Conditions |", "Conditions"},
		{"| Item | Value | Condition |", "| Item | Value |", "Condition"},
		{"| Pin | Name | Function | Page | Read from |\n| --- | --- | --- | --- | --- |", "", "Pin"},
	} {
		typ := *partType(t)
		require.Contains(t, typ.Body, c.old)
		typ.Body = strings.Replace(typ.Body, c.old, c.new, 1)

		_, err := (&extraction.File{}).Options(&typ, "art_7k3m9q", "2026-12-27")
		assert.ErrorContains(t, err, c.names, c.new)
	}
}

func TestAnEmptyLifecycleKeepsTheTemplates(t *testing.T) {
	opts, err := (&extraction.File{}).Options(partType(t), "art_7k3m9q", "2026-12-27")
	require.NoError(t, err)

	assert.NotContains(t, opts.Values, "lifecycle")
}
