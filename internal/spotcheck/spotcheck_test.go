package spotcheck_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/partrecord"
	"github.com/andycondon/loremason/internal/spotcheck"
)

const spotHead = "| Item | Record says | Sheet says | Page | Verdict |\n| --- | --- | --- | --- | --- |\n"

func spotRows(n int, verdict string) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "| Item %d | 1 V | 1 V | 4 | %s |\n", i+1, verdict)
	}
	return b.String()
}

const spotBody = `## Summary

A switch.

- Spot check: pending

## Extraction

- Date: 2026-12-27
- Spot check: pending
`

func readSpotCheck(t *testing.T, report string) *spotcheck.Report {
	t.Helper()
	c, err := spotcheck.Read(report)
	require.NoError(t, err)
	return c
}

// spotLine is what the filed record's pending line in Extraction becomes, with
// everything else in the body kept.
func spotLine(t *testing.T, c *spotcheck.Report, line string) {
	t.Helper()
	got, err := c.Record(partrecord.Body(spotBody), "ev_a1b2c3")
	require.NoError(t, err)
	want := strings.Replace(spotBody, "27\n- Spot check: pending", "27\n"+line, 1)
	assert.Equal(t, partrecord.Body(want).Body(), got)
}

func TestSpotCheckRecordSaysHowTheCheckWent(t *testing.T) {
	report := spotHead + spotRows(10, "confirmed") + spotRows(1, "wrong") + spotRows(1, "not found")
	spotLine(t, readSpotCheck(t, report), "- Spot check: 12 values checked, 1 wrong, 1 not found (ev_a1b2c3)")
}

func TestSpotCheckWithNothingWrong(t *testing.T) {
	report := "Checked.\n\n" + spotHead + spotRows(1, "confirmed") + "\nSampled 1, confirmed 1.\n"
	c := readSpotCheck(t, report)
	spotLine(t, c, "- Spot check: 1 value checked, none wrong (ev_a1b2c3)")
	assert.Equal(t, report, c.Evidence(""))
}

func TestSpotCheckEvidenceKeepsTheReportAndSaysWhatWasFixed(t *testing.T) {
	report := spotHead + spotRows(1, "wrong") + "\nOutside the sample: the title.\n"
	assert.Equal(t, report+"\n## What was fixed\n\nThe maximum, now 6 V.\n",
		readSpotCheck(t, report).Evidence("The maximum, now 6 V.\n"))
}

func TestReadSpotCheckCounts(t *testing.T) {
	report := "| item | VERDICT |\n|---|---|\n" +
		"| a | **Confirmed** (see note 1) |\n" +
		"| b | _not found_ on cited page |\n" +
		"| c | Wrong: says 5 V |\n\n" +
		"More:\n\n" + spotHead + spotRows(2, "confirmed") +
		"\n| Count | Number |\n| --- | --- |\n| sampled | 40 |\n\nSampled 40, confirmed 40.\n"
	c := readSpotCheck(t, report)
	assert.Equal(t, [3]int{3, 1, 1}, [3]int{c.Confirmed, c.Wrong, c.NotFound})
}

func TestReadSpotCheckRefuses(t *testing.T) {
	const (
		lost  = "| Lost | 1 V | 2 V | 4 | wrong |"
		gone  = "| Gone | 1 V | 2 V | 4 | not found |"
		head  = "| Item | Record says | Sheet says | Page | Verdict |"
		delim = "| --- | --- | --- | --- | --- |"
	)
	noTable := func(line string) string { return fmt.Sprintf("the line %q is in no table", line) }
	good := spotHead + spotRows(1, "confirmed")
	for name, test := range map[string]struct {
		report string
		says   []string
	}{
		"no table":          {"All confirmed.\n", []string{"no table with a Verdict column"}},
		"no verdict column": {"| Item |\n| --- |\n| a |\n", []string{"no table with a Verdict column"}},
		"no rows":           {spotHead, []string{"has no rows"}},
		"unreadable rows": {
			spotHead + spotRows(1, "confirmed") +
				"| Odd | 1 V | 1 V | 4 | wrongly |\n| Pipe | a | b | 1 V | 4 | confirmed |\n",
			[]string{
				`table 1, row 2 ("Odd | 1 V"): the verdict "wrongly"`,
				`table 1, row 3 ("Pipe | a"): it has 6 cells and the heading has 5`,
			},
		},
		"a row cut off its table": {
			spotHead + spotRows(1, "confirmed") + "\n| Lost | 1 V | 2 V | 4 | wrong |\n",
			[]string{`"| Lost | 1 V | 2 V | 4 | wrong |" is in no table`},
		},
		"a text line between two rows": {
			good + "A note.\n" + lost + "\n",
			[]string{noTable(lost)},
		},
		"several rows cut off together": {
			good + "\n" + lost + "\n  " + gone + "\n",
			[]string{noTable(lost), noTable(gone)},
		},
		"a row after a list item": {
			good + "- A note.\n" + lost + "\n",
			[]string{noTable(lost)},
		},
		"a second table with no delimiter row": {
			good + "\nMore:\n" + head + "\n" + lost + "\n",
			[]string{noTable(head), noTable(lost)},
		},
		"a second table in a code fence": {
			good + "\n```\n" + spotHead + lost + "\n```\n",
			[]string{noTable(head), noTable(delim), noTable(lost)},
		},
		"a row cut off before the first table": {
			lost + "\n\n" + good,
			[]string{noTable(lost)},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := spotcheck.Read(test.report)
			require.Error(t, err)
			for _, says := range test.says {
				assert.ErrorContains(t, err, says)
			}
		})
	}
}

func TestSpotCheckRecordRefusesARecordWithNoPendingLine(t *testing.T) {
	c := readSpotCheck(t, spotHead+spotRows(1, "confirmed"))
	filed := partrecord.Body("## Summary\n\n- Spot check: pending\n\n## Extraction\n\n- Spot check: 1 value checked, none wrong (ev_000000)\n")
	_, err := c.Record(filed, "ev_a1b2c3")
	assert.ErrorContains(t, err, `the line "- Spot check: pending" exactly once, and holds it 0 times`)
}
