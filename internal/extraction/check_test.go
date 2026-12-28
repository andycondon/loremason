package extraction_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/extraction"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/words"
)

// right is a file Check passes, with one entry of each kind; each test changes
// one thing in it.
const right = `part:
  manufacturer: Example Corp
  part_number: EX1234
  lifecycle: active
  title_words: "linear regulator"
datasheet:
  artifact: art_7k3m9q
  decimal_marker: point
summary: "A linear regulator."
ratings:
  - {item: Supply, max: "5.5", unit: V, page: 4, read_from: text}
package:
  - {item: Package, value: "8 pins", page: 1, read_from: text}
pinout:
  - {pin: "1", name: EN, page: 3, read_from: image}
errata:
  - {id: E1, summary: "overshoots at start-up", page: 14, read_from: text}
`

// change returns right with old, which it must hold once, replaced.
func change(t *testing.T, old, new string) string {
	t.Helper()
	require.Equal(t, 1, strings.Count(right, old), old)
	return strings.Replace(right, old, new, 1)
}

func check(t *testing.T, yaml string) error {
	t.Helper()
	f, err := extraction.Parse([]byte(yaml))
	require.NoError(t, err)
	return f.Check(partType(t))
}

type refusal struct{ old, new, want string }

func assertRefused(t *testing.T, cases map[string]refusal) {
	t.Helper()
	require.NoError(t, check(t, right))
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			assert.EqualError(t, check(t, change(t, c.old, c.new)), c.want)
		})
	}
}

func TestCheckRefusesAnIncompleteEntry(t *testing.T) {
	const noPage = "no page: give the PDF page it was read from, counted from 1"
	assertRefused(t, map[string]refusal{
		"a rating with no page":       {"page: 4, ", "", "rating 1 (Supply): " + noPage},
		"a package entry with page 0": {"page: 1,", "page: 0,", "package entry 1 (Package): " + noPage},
		"a pin with no Read from flag": {
			", read_from: image", "", "pin 1 (EN): no read_from: text, image or check",
		},
		"a rating with neither a value nor a statement": {
			`max: "5.5", `, "",
			"rating 1 (Supply): neither a value (min, typ, nom, max or unlabelled) nor a statement",
		},
		"a package entry with no value": {`value: "8 pins"`, `value: "  "`, "package entry 1 (Package): no value"},
		"a pin with no name":            {"name: EN, ", "", "pin 1: no name"},
		"an erratum with no summary":    {`summary: "overshoots at start-up", `, "", "erratum 1 (E1): no summary"},
		"a rating with no item":         {"item: Supply, ", "", "rating 1: no item"},
		"a package entry with no item":  {"item: Package, ", "", "package entry 1: no item"},
		"a page below 0":                {"page: 3,", "page: -3,", "pin 1 (EN): " + noPage},
	})
}

func TestCheckAcceptsAFactWithNoValue(t *testing.T) {
	for name, c := range map[string]struct{ old, new, holds string }{
		"a layout guideline given as a statement": {
			`max: "5.5", unit: V`, `statement: "close to the input pin"`, "| Supply | close to the input pin |",
		},
		"a pin with a name":         {`pin: "1", name: EN`, "name: GND", "GND"},
		"an erratum with a summary": {"id: E1, ", "", "overshoots at start-up"},
	} {
		t.Run(name, func(t *testing.T) {
			f, err := extraction.Parse([]byte(change(t, c.old, c.new)))
			require.NoError(t, err)
			typ := partType(t)
			require.NoError(t, f.Check(typ))
			opts, err := f.Options(typ, "art_7k3m9q", "2026-12-27")
			require.NoError(t, err)
			at := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
			assert.Contains(t, graph.Render(typ, "part_000000", f.Title(), at, opts), c.holds)
		})
	}
}

func TestCheckRefusesWhatDoesNotFit(t *testing.T) {
	const held = `max: "1,250?", unit: V, page: 4, read_from: check, ` +
		`unsettled: [{in: max, readings: ["1.25 V", "1250 V"], looked_at: "the row"}]`
	const entry = `max: "5.5", unit: V, page: 4, read_from: text`
	require.NoError(t, check(t, change(t, entry, held)))
	heldBut := func(old, new, want string) refusal {
		return refusal{entry, strings.Replace(held, old, new, 1), "rating 1 (Supply): " + want}
	}
	judged := func(item, want string) refusal {
		return refusal{entry, entry + ", judged: [" + item + "]", "rating 1 (Supply): " + want}
	}
	assertRefused(t, map[string]refusal{
		"a Read from flag of guess": {
			"read_from: image", "read_from: guess", "pin 1 (EN): read_from is `guess`, not text, image or check",
		},
		"a lifecycle that a part can't have": {
			"lifecycle: active", "lifecycle: retired",
			"part.lifecycle is `retired`; a part's is active, not_recommended, obsolete or unknown",
		},
		"no words for the title": {
			`title_words: "linear regulator"`, `title_words: ""`,
			"no part.title_words: the words of the part's title after its number",
		},
		"a max of 1,250 that isn't held": {
			`max: "5.5"`, `max: "1,250"`,
			"rating 1 (Supply): max `1,250` isn't in the form of a number: digits, or digits, a point and digits; " +
				"one that can't be read safely is held, with a ? straight after it",
		},
		"no manufacturer": {
			"manufacturer: Example Corp", "manufacturer:", "no part.manufacturer: who makes the part",
		},
		"no part number": {
			"part_number: EX1234", "part_number:", "no part.part_number: the maker's number for it",
		},
		"no summary": {
			`summary: "A linear regulator."`, "", "no summary: what the part is, in a few sentences",
		},
		"no artifact": {
			"artifact: art_7k3m9q", "artifact:", "no datasheet.artifact: the ID of the datasheet's artifact",
		},
		"a decimal marker that is neither": {
			"decimal_marker: point", "decimal_marker: dot", "datasheet.decimal_marker is `dot`, not point, comma or null",
		},
		"a statement beside a value": {
			`max: "5.5", unit: V`, `max: "5.5", statement: s`,
			"rating 1 (Supply): a statement stands alone, with no min, typ, nom, max, unlabelled or unit beside it",
		},
		"a statement beside a unit": {
			`max: "5.5", unit: V`, `unit: V, statement: s`,
			"rating 1 (Supply): a statement stands alone, with no min, typ, nom, max, unlabelled or unit beside it",
		},
		"a held number with no unsettled item": heldBut(
			`, unsettled: [{in: max, readings: ["1.25 V", "1250 V"], looked_at: "the row"}]`, "",
			"max holds a held number and no unsettled item is for it"),
		"a held number not read as check": heldBut("read_from: check", "read_from: text",
			"max holds a held number, so read_from is check, not text"),
		"an unsettled item with one reading": heldBut(`, "1250 V"`, "", "unsettled item 1 needs two readings"),
		"an unsettled item that looked at nothing": heldBut(`looked_at: "the row"`, `looked_at: ""`,
			"unsettled item 1 has no looked_at"),
		"an unsettled item where nothing is held": {
			entry, entry + `, unsettled: [{in: max, readings: [a, b], looked_at: c}]`,
			"rating 1 (Supply): unsettled item 1 is in max, which holds no held number (a ? straight after it)",
		},
		"a judged item with no reading": judged("{in: max, reason: r}", "judged item 1 has no reading"),
		"a judged item with no reason":  judged(`{in: max, reading: "5.5 V"}`, "judged item 1 has no reason"),
		"a judged item in an empty field": judged("{in: min, reading: a, reason: r}",
			"judged item 1 is in `min`, which names no field with text beside it"),
		"a note at the top in no field there": {
			"ratings:", "judged: [{in: max, reading: a, reason: r}]\nratings:",
			"judged item 1 is in `max`, which names no field with text beside it",
		},
	})

	t.Run("two faults", func(t *testing.T) {
		err := check(t, change(t, "item: Supply, max: \"5.5\", unit: V, page: 4", "max: \"5.5\""))
		assert.EqualError(t, err, "rating 1: no page: give the PDF page it was read from, counted from 1\n"+
			"rating 1: no item")
	})
}

func TestCheckHoldsNumbersToTheOneForm(t *testing.T) {
	entry := func(value string) string { return change(t, `max: "5.5"`, "max: '"+value+"'") }
	for _, value := range []string{
		"short", "350 ± 5", "-0.3", "0.140", "5.50", "No.5", "4.5 to 5.5",
		"3 x 3", "3 x 10", "10 x 10", "2 × 10", "3 x 100",
	} {
		assert.NoError(t, check(t, entry(value)), value)
	}
	for value, quoted := range map[string]string{
		"1,250": "1,250", "1 250": "1 250", "1\u202f250": "1\u202f250", "1.250,5": "1.250,5",
		".5": ".5", "-.5": ".5", "1.5×10^3": "1.5×10^3", "1.5 x 10³": "1.5 x 10³", "1e-3": "1e-3",
		"10⁶": "10⁶", "about 1,250 V": "1,250",
		"1´250": "1´250", "1`250": "1`250", "1′250": "1′250", "1\u200b250": "1\u200b250",
		"10^{6}": "10^{6}", "10**6": "10**6", "1 e3": "1 e3", "1, 250": "1, 250",
		"1.5 x 10-3": "1.5 x 10-3", "1.5 x 103": "1.5 x 103", "1.5·10**-3": "1.5·10**-3",
	} {
		assert.ErrorContains(t, check(t, entry(value)), "max `"+quoted+"` isn't in the form", value)
	}
	held := `max: "10^{6}?", unit: V, page: 4, read_from: check, ` +
		`unsettled: [{in: max, readings: ["1000000 V", "106 V"], looked_at: "the row"}]`
	assert.NoError(t, check(t, change(t, `max: "5.5", unit: V, page: 4, read_from: text`, held)))
}

func TestTheFormatsExamplePassesCheck(t *testing.T) {
	assert.NoError(t, check(t, extraction.Format()))
	assert.Contains(t, extraction.Format(), "# "+words.OrList(partType(t).Values("lifecycle"))+"\n")
}
