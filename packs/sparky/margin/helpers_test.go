package margin

import (
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/sparky/sparkytest"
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
// under graph/ as testws.NewWith takes them: a supply of the given value (stated,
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
	w := testws.NewWith(t, sparkytest.Registry(t), records)
	return w, w.Load()
}

// checkRecords loads records, finds the test chain in them and checks it.
func checkRecords(t *testing.T, records map[string]string) Report {
	t.Helper()
	_, g := loadChain(t, records)
	c, err := Find(g, testChainID, nil)
	if err != nil {
		t.Fatal(err)
	}
	return Check(c)
}

// checkElements checks a chain of the given current and elements, none of them
// linked to a part.
func checkElements(t *testing.T, current string, elements ...string) Report {
	t.Helper()
	return checkRecords(t, map[string]string{
		"chain/" + testChainID + ".md": chainRecord(testChainID, current, []string{"variant A"}, elements...),
	})
}

// elements the Order, Needs and Current tests build chains from.
const (
	testSupply = "{id: e1, title: Adapter, role: supply, voltage: {value: 5 V, source: bench}}"
	testCable  = "{id: e2, title: Cable, role: series, drop: {value: 0.1 V, source: gauge}}"
	testLoad   = "{id: e3, title: Buffer, role: load, voltage: {value: 4.5 V, source: datasheet}}"
)

// stepOfID returns the step of the element with the local ID id.
func stepOfID(t *testing.T, r Report, id string) Step {
	t.Helper()
	for _, s := range r.Steps {
		if s.Element.Node.Local == id {
			return s
		}
	}
	t.Fatalf("no step %q", id)
	return Step{}
}

// wantProblem fails unless problems holds exactly the message want.
func wantProblem(t *testing.T, problems []Problem, want string) {
	t.Helper()
	if !slices.Contains(problemTexts(problems), want) {
		t.Errorf("problems = %q, want one %q", problems, want)
	}
}

// problemTexts returns the text of each problem.
func problemTexts(problems []Problem) []string {
	var out []string
	for _, p := range problems {
		out = append(out, p.Text)
	}
	return out
}

// wantNoPass fails when the report's result is Pass.
func wantNoPass(t *testing.T, r Report) {
	t.Helper()
	if r.Result == Pass {
		t.Errorf("result is Pass, want it not to be; problems %q, steps %+v", r.Problems, r.Steps)
	}
}

// str writes a quantity, "<nil>" for none.
func str(q *Quantity) string {
	if q == nil {
		return "<nil>"
	}
	return q.String()
}

// citedChain checks a chain of a stated 5 V supply, the element e2, a stated
// 0.1 V series element e4 and a stated 4.5 V load e3, at the given current and
// accepted conditions. e2 links the part testJackID, whose Ratings table has
// rows; values are the YAML fields it gives, such as
// `resistance: {value: 30 mohm, rating: Contact resistance}`. e2 is a series
// element; when values holds no resistance or drop it gets a stated 0.1 V drop.
func citedChain(t *testing.T, current string, accepts []string, rows [][3]string, values string) Report {
	t.Helper()
	if !strings.Contains(values, "resistance:") && !strings.Contains(values, "drop:") {
		values += ", drop: {value: 0.1 V, source: x}"
	}
	return checkRecords(t, map[string]string{
		"part/" + testJackID + ".md": partRecord(testJackID, "DC jack", rows...),
		"chain/" + testChainID + ".md": chainRecord(testChainID, current, accepts,
			testSupply,
			"{id: e2, title: Jack, role: series, part: "+testJackID+", "+strings.TrimPrefix(values, ", ")+"}",
			"{id: e4, title: Fuse, role: series, drop: {value: 0.1 V, source: x}}",
			testLoad),
	})
}

// wantNotChecked fails unless e2's step is NotChecked with first problem want,
// the result isn't Pass, and the voltages after it still show.
func wantNotChecked(t *testing.T, r Report, want string) {
	t.Helper()
	s := stepOfID(t, r, "e2")
	if s.Status != NotChecked || len(s.Problems) == 0 || s.Problems[0].Text != want {
		t.Errorf("e2: status %v, problems %q, want first %q", s.Status, s.Problems, want)
	}
	wantNoPass(t, r)
	if s.Out == nil {
		t.Errorf("e2 has no Out")
	}
	if e4 := stepOfID(t, r, "e4"); e4.In == nil {
		t.Errorf("e4 has no In")
	}
	if e3 := stepOfID(t, r, "e3"); e3.In == nil {
		t.Errorf("e3 has no In")
	}
}
