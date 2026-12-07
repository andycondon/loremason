package margin

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
)

// IDs of the records testChain writes.
const (
	testChainID = "chain_c1c1c1"
	testJackID  = "part_j1j1j1"
	testBufID   = "part_b1b1b1"
)

// partRecord writes a part with a Ratings table whose rows are {Item, Value,
// Condition}, under the columns the part template has.
func partRecord(id, title string, rows ...[3]string) string {
	var b strings.Builder
	b.WriteString("---\nid: " + id + "\ntitle: " + title + "\nmanufacturer: Acme\npart_number: " + id + "\nlifecycle: active\ndatasheets: []\ncreated: 2026-11-22\n---\n\n## Summary\n\nA part.\n\n## Ratings\n\n")
	b.WriteString("| Item | Value | Condition | Page | Read from |\n| --- | --- | --- | --- | --- |\n")
	for _, r := range rows {
		b.WriteString("| " + r[0] + " | " + r[1] + " | " + r[2] + " | 1 | text |\n")
	}
	return b.String()
}

// chainRecord writes a chain with a current, the conditions it accepts and its
// elements, each one YAML flow map such as
// `{id: e1, title: Adapter, role: supply, voltage: {value: 5 V, source: bench}}`.
func chainRecord(id, current string, accepts []string, elements ...string) string {
	var b strings.Builder
	b.WriteString("---\nid: " + id + "\ntitle: 5 V rail\ncurrent: \"" + current + "\"\naccepts: [" + strings.Join(accepts, ", ") + "]\npart_of: []\n")
	if len(elements) == 0 {
		b.WriteString("elements: []\n")
	} else {
		b.WriteString("elements:\n")
	}
	for _, e := range elements {
		b.WriteString("  - " + e + "\n")
	}
	b.WriteString("created: 2026-11-22\n---\n\nA chain.\n")
	return b.String()
}

// testChain returns the records of the generic test chain, keyed by their path
// under graph/ as testws.New takes them: a supply of the given value (stated,
// "bench measurement"); a jack whose part row `Contact resistance | 30 milliohm
// max` is cited as 30 mohm; stated drops for a cable (0.11 V), a fuse (0.08 V)
// and a holder (0.02 V); a stated 14.8 mohm switch; and a buffer load whose part
// row `Supply voltage | 4.5 to 5.5 V | variant A` is cited as 4.5 V under that
// condition, which the chain accepts. It carries 4 A. With a 4.75 V supply the
// buffer is short at 4.361 V.
func testChain(supply string) map[string]string {
	return map[string]string{
		"part/" + testJackID + ".md": partRecord(testJackID, "DC jack", [3]string{"Contact resistance", "30 milliohm max", ""}),
		"part/" + testBufID + ".md":  partRecord(testBufID, "Buffer", [3]string{"Supply voltage", "4.5 to 5.5 V", "variant A"}),
		"chain/" + testChainID + ".md": chainRecord(testChainID, "4 A", []string{"variant A"},
			"{id: e1, title: Wall adapter, role: supply, voltage: {value: "+supply+", source: bench measurement}}",
			"{id: e2, title: DC jack contact, role: series, part: "+testJackID+", resistance: {value: 30 mohm, rating: Contact resistance}}",
			"{id: e3, title: Cable, role: series, drop: {value: 0.11 V, source: 16 AWG at 13 mohm/m}}",
			"{id: e4, title: Fuse, role: series, drop: {value: 0.08 V, source: fuse datasheet}}",
			"{id: e5, title: Holder, role: series, drop: {value: 0.02 V, source: holder datasheet}}",
			"{id: e6, title: Switch, role: series, resistance: {value: 14.8 mohm, source: switch datasheet}}",
			"{id: e7, title: Buffer supply, role: load, part: "+testBufID+", voltage: {value: 4.5 V, rating: Supply voltage, condition: variant A}}",
		),
	}
}

// loadChain writes records into a testws workspace and returns it with its
// loaded graph.
func loadChain(t *testing.T, records map[string]string) (*testws.Workspace, *graph.Graph) {
	t.Helper()
	w := testws.New(t, records)
	return w, w.Load()
}
