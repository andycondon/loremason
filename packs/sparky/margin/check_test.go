package margin

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// ---- Order ----

func TestOrderNeedsAnElement(t *testing.T) {
	r := checkElements(t, "4 A")
	wantProblem(t, r.Problems, "the chain has no elements")
	wantNoPass(t, r)
	if r.Result != NotChecked {
		t.Errorf("result = %v", r.Result)
	}
}

func TestOrderStartsWithASupply(t *testing.T) {
	r := checkElements(t, "4 A", testCable, testLoad)
	wantProblem(t, r.Problems, "the chain must start with a supply, but e2 (Cable) is a series")
	wantNoPass(t, r)
	if s := stepOfID(t, r, "e3"); s.Status != NotChecked {
		t.Errorf("load after an unknown voltage = %v", s.Status)
	}
}

func TestOrderOnlyTheFirstIsASupply(t *testing.T) {
	r := checkElements(t, "4 A", testSupply, "{id: e4, title: Spare, role: supply, voltage: {value: 5 V, source: bench}}", testLoad)
	wantProblem(t, r.Problems, "e4 (Spare) is a supply, but only the first element can be")
	wantNoPass(t, r)
}

func TestOrderEndsWithALoad(t *testing.T) {
	r := checkElements(t, "4 A", testSupply, testCable)
	wantProblem(t, r.Problems, "the chain must end with a load, but e2 (Cable) is a series")
	wantNoPass(t, r)
}

func TestOrderKnowsEveryRole(t *testing.T) {
	r := checkElements(t, "4 A", testSupply, "{id: e2, title: Gizmo, role: widget}", testLoad)
	wantProblem(t, r.Problems, "e2 (Gizmo) has no known role (supply, series or load)")
	wantNoPass(t, r)
	if s := stepOfID(t, r, "e2"); s.Status != NotChecked {
		t.Errorf("unknown role = %v", s.Status)
	}
	if s := stepOfID(t, r, "e3"); s.Status != NotChecked || s.In != nil {
		t.Errorf("load after an unknown role: status %v, in %s", s.Status, str(s.In))
	}
}

// ---- Current ----

func TestCurrentProblems(t *testing.T) {
	_, parseErr := ParseQuantity("lots")
	resistor := "{id: e2, title: Switch, role: series, resistance: {value: 15 mohm, source: datasheet}}"
	rated := "{id: e2, title: Fuse, role: series, drop: {value: 0.1 V, source: datasheet}, current_rating: {value: 3 A, source: datasheet}}"
	cases := []struct{ name, current, want string }{
		{"empty", "", "the chain's `current` is empty: give the current at full load, such as 4 A"},
		{"parse", "lots", "the chain's `current`: " + parseErr.Error()},
		{"unit", "4 V", "the chain's `current` is 4 V, not in A"},
		{"zero", "0 A", "the chain's `current` is 0 A; it must be above zero"},
		{"negative", "-1 A", "the chain's `current` is -1 A, below zero"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := checkElements(t, tc.current, testSupply, resistor, rated2(rated), testLoad)
			wantProblem(t, r.Problems, tc.want)
			wantNoPass(t, r)
			sw := stepOfID(t, r, "e2")
			if sw.Status != NotChecked || !strings.Contains(strings.Join(problemTexts(sw.Problems), "|"), "the chain's current isn't known") {
				t.Errorf("series resistance: status %v, problems %q", sw.Status, sw.Problems)
			}
			if sw.Current != nil {
				t.Errorf("current = %s", str(sw.Current))
			}
			if ld := stepOfID(t, r, "e3"); ld.Status != NotChecked || ld.In != nil {
				t.Errorf("load after a resistance with no current: status %v, in %s", ld.Status, str(ld.In))
			}
		})
	}
}

// rated2 renames the rated fuse e4 so a chain can hold it beside e2.
func rated2(fuse string) string {
	return strings.Replace(fuse, "id: e2", "id: e4", 1)
}

func TestACurrentRatingNeedsTheCurrent(t *testing.T) {
	rated := "{id: e2, title: Fuse, role: series, drop: {value: 0.1 V, source: datasheet}, current_rating: {value: 3 A, source: datasheet}}"
	r := checkElements(t, "", testSupply, rated, testLoad)
	s := stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "the chain's current isn't known")
	if s.Status != NotChecked {
		t.Errorf("status = %v", s.Status)
	}
	if str(s.Out) != "4.9 V" { // a drop that needs no current still gives the voltage after it
		t.Errorf("out = %s", str(s.Out))
	}
	wantNoPass(t, r)
}

// ---- Needs ----

func TestNeedsMessages(t *testing.T) {
	_, parseErr := ParseQuantity("abc")
	s := func(extra string) string { // a series element e2 with extra fields
		return "{id: e2, title: Cable, role: series, " + extra + "}"
	}
	sup := func(extra string) string {
		return "{id: e1, title: Adapter, role: supply, " + extra + "}"
	}
	load := func(extra string) string {
		return "{id: e3, title: Buffer, role: load, " + extra + "}"
	}
	v := func(x string) string { return "{value: " + x + ", source: x}" }
	cases := []struct {
		name  string
		chain []string
		id    string // the element that is not checked
		want  string
	}{
		{"supply needs voltage", []string{sup(""), testCable, testLoad}, "e1", "e1 (Adapter) needs `voltage`"},
		{"load needs voltage", []string{testSupply, testCable, load("")}, "e3", "e3 (Buffer) needs `voltage`"},
		{"series needs a value", []string{testSupply, s(""), testLoad}, "e2", "e2 (Cable) needs `resistance` or `drop`"},
		{"series has both", []string{testSupply, s("resistance: " + v("10 mohm") + ", drop: " + v("0.1 V")), testLoad}, "e2", "e2 (Cable) has both `resistance` and `drop`; give one"},
		{"supply takes no drop", []string{sup("voltage: " + v("5 V") + ", drop: " + v("0.1 V")), testCable, testLoad}, "e1", "e1 (Adapter) is a supply, which takes no `drop`"},
		{"supply takes no resistance", []string{sup("voltage: " + v("5 V") + ", resistance: " + v("1 ohm")), testCable, testLoad}, "e1", "e1 (Adapter) is a supply, which takes no `resistance`"},
		{"series takes no voltage", []string{testSupply, s("drop: " + v("0.1 V") + ", voltage: " + v("5 V")), testLoad}, "e2", "e2 (Cable) is a series, which takes no `voltage`"},
		{"load takes no current rating", []string{testSupply, testCable, load("voltage: " + v("4.5 V") + ", current_rating: " + v("4 A"))}, "e3", "e3 (Buffer) is a load, which takes no `current_rating`"},
		{"does not parse", []string{sup("voltage: " + v("abc")), testCable, testLoad}, "e1", "`voltage` of e1 (Adapter): " + parseErr.Error()},
		{"voltage not in V", []string{sup("voltage: " + v("5 A")), testCable, testLoad}, "e1", "`voltage` of e1 (Adapter) is 5 A, not in V"},
		{"drop not in V", []string{testSupply, s("drop: " + v("2 ohm")), testLoad}, "e2", "`drop` of e2 (Cable) is 2 ohm, not in V"},
		{"resistance not in ohm", []string{testSupply, s("resistance: " + v("2 V")), testLoad}, "e2", "`resistance` of e2 (Cable) is 2 V, not in ohm"},
		{"current rating not in A", []string{testSupply, s("drop: " + v("0.1 V") + ", current_rating: " + v("3 V")), testLoad}, "e2", "`current_rating` of e2 (Cable) is 3 V, not in A"},
		{"drop below zero", []string{testSupply, s("drop: " + v("-0.1 V")), testLoad}, "e2", "`drop` of e2 (Cable) is -0.1 V, below zero"},
		{"resistance below zero", []string{testSupply, s("resistance: " + v("-1 mohm")), testLoad}, "e2", "`resistance` of e2 (Cable) is -1 mohm, below zero"},
		{"supply voltage zero", []string{sup("voltage: " + v("0 V")), testCable, testLoad}, "e1", "`voltage` of e1 (Adapter) is 0 V; it must be above zero"},
		{"load voltage zero", []string{testSupply, testCable, load("voltage: " + v("0 V"))}, "e3", "`voltage` of e3 (Buffer) is 0 V; it must be above zero"},
		{"current rating zero", []string{testSupply, s("drop: " + v("0.1 V") + ", current_rating: " + v("0 A")), testLoad}, "e2", "`current_rating` of e2 (Cable) is 0 A; it must be above zero"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := checkElements(t, "4 A", tc.chain...)
			step := stepOfID(t, r, tc.id)
			wantProblem(t, step.Problems, tc.want)
			if step.Status != NotChecked {
				t.Errorf("status = %v, want NotChecked", step.Status)
			}
			wantNoPass(t, r)
		})
	}
}

func TestAnUncheckedStepMakesLaterVoltagesUnknown(t *testing.T) {
	bad := "{id: e2, title: Cable, role: series}"
	next := "{id: e4, title: Fuse, role: series, drop: {value: 0.1 V, source: x}}"
	r := checkElements(t, "4 A", testSupply, bad, next, testLoad)
	if s := stepOfID(t, r, "e2"); s.In == nil || s.Out != nil || s.Drop != nil {
		t.Errorf("failed step: in %s, drop %s, out %s", str(s.In), str(s.Drop), str(s.Out))
	}
	s := stepOfID(t, r, "e4")
	if s.In != nil || s.Out != nil || s.Status != Pass {
		t.Errorf("later series: in %s, out %s, status %v", str(s.In), str(s.Out), s.Status)
	}
	if str(s.Drop) != "100 mV" {
		t.Errorf("later drop = %s", str(s.Drop))
	}
	ld := stepOfID(t, r, "e3")
	wantProblem(t, ld.Problems, "e3 (Buffer) can't be checked because the voltage reaching it isn't known")
	if ld.Status != NotChecked || ld.In != nil || ld.Margin != nil {
		t.Errorf("load: status %v, in %s, margin %s", ld.Status, str(ld.In), str(ld.Margin))
	}
	wantNoPass(t, r)
}

// ---- Scenarios: Drop, Shortfall, Stated, Result ----

func TestMarginsAreShown(t *testing.T) {
	r := checkRecords(t, testChain("4.75 V"))
	if len(r.Problems) != 0 {
		t.Fatalf("problems = %q", r.Problems)
	}
	want := []struct{ id, in, drop, out, margin string }{
		{"e1", "4.75 V", "<nil>", "<nil>", "<nil>"},
		{"e2", "4.75 V", "120 mV", "4.63 V", "<nil>"},
		{"e3", "4.63 V", "110 mV", "4.52 V", "<nil>"},
		{"e4", "4.52 V", "80 mV", "4.44 V", "<nil>"},
		{"e5", "4.44 V", "20 mV", "4.42 V", "<nil>"},
		{"e6", "4.42 V", "59.2 mV", "4.361 V", "<nil>"},
		{"e7", "4.361 V", "<nil>", "<nil>", "-139.2 mV"},
	}
	if len(r.Steps) != len(want) {
		t.Fatalf("%d steps", len(r.Steps))
	}
	for i, w := range want {
		s := r.Steps[i]
		got := []string{str(s.In), str(s.Drop), str(s.Out), str(s.Margin)}
		if id := s.Element.Node.Fields.Text("id"); id != w.id || strings.Join(got, " ") != w.in+" "+w.drop+" "+w.out+" "+w.margin {
			t.Errorf("step %d %s = %q, want %v", i, id, got, w)
		}
		if str(s.Current) != "4 A" {
			t.Errorf("step %s current = %s", w.id, str(s.Current))
		}
	}
	if got := r.Steps[1].How; got != "30 mohm × 4 A; Contact resistance, "+testJackID {
		t.Errorf("jack how = %q", got)
	}
	if got := r.Steps[5].How; got != "14.8 mohm × 4 A; stated: switch datasheet" {
		t.Errorf("switch how = %q", got)
	}
	if got := r.Steps[6].How; got != "Supply voltage, "+testBufID {
		t.Errorf("buffer how = %q", got)
	}
	if got := r.Steps[0].How; got != "stated: bench measurement" {
		t.Errorf("supply how = %q", got)
	}
}

func TestRatedStepsShowTheirRating(t *testing.T) {
	rated := "{id: e2, title: Fuse, role: series, drop: {value: 0.1 V, source: datasheet}, current_rating: {value: 5 A, source: datasheet}}"
	r := checkElements(t, "4 A", testSupply, rated, testLoad)
	if s := stepOfID(t, r, "e2"); str(s.Rating) != "5 A" || s.Status != Pass {
		t.Errorf("rating = %s, status %v", str(s.Rating), s.Status)
	}
	if s := stepOfID(t, r, "e1"); s.Rating != nil {
		t.Errorf("unrated step has rating %s", str(s.Rating))
	}
}

func TestAShortfallAtTheLowestRatedPart(t *testing.T) {
	r := checkRecords(t, testChain("4.75 V"))
	s := stepOfID(t, r, "e7")
	if str(s.In) != "4.361 V" || s.Status != Short {
		t.Errorf("buffer: in %s, status %v", str(s.In), s.Status)
	}
	wantProblem(t, s.Problems, "4.361 V reaches it, below its 4.5 V minimum, short by 139.2 mV")
	if r.Result != Short {
		t.Errorf("result = %v", r.Result)
	}
	for _, id := range []string{"e1", "e2", "e3", "e4", "e5", "e6"} {
		if s := stepOfID(t, r, id); s.Status != Pass {
			t.Errorf("%s = %v", id, s.Status)
		}
	}
}

func TestAStatedValueIsShownAsStated(t *testing.T) {
	r := checkRecords(t, testChain("4.75 V"))
	s := stepOfID(t, r, "e3")
	if s.How != "stated: 16 AWG at 13 mohm/m" || len(s.Problems) != 0 || s.Element.Part != nil || s.Status != Pass {
		t.Errorf("cable: how %q, problems %q, part %v, status %v", s.How, s.Problems, s.Element.Part, s.Status)
	}
}

func TestAChainWithEnoughMarginPasses(t *testing.T) {
	r := checkRecords(t, testChain("5.0 V"))
	for _, s := range r.Steps {
		if s.Status != Pass {
			t.Errorf("%s = %v %q", s.Element.Node.Fields.Text("id"), s.Status, s.Problems)
		}
	}
	if r.Result != Pass || len(r.Problems) != 0 {
		t.Errorf("result = %v, problems %q", r.Result, r.Problems)
	}
	if s := stepOfID(t, r, "e7"); str(s.In) != "4.611 V" || str(s.Margin) != "110.8 mV" {
		t.Errorf("buffer: in %s, margin %s", str(s.In), str(s.Margin))
	}
}

func TestACurrentOverARatingIsShort(t *testing.T) {
	fuse := func(rating string) string {
		return "{id: e2, title: Fuse, role: series, drop: {value: 0.1 V, source: datasheet}, current_rating: {value: " + rating + ", source: datasheet}}"
	}
	r := checkElements(t, "4 A", testSupply, fuse("3 A"), testLoad)
	s := stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "4 A runs through it, above its 3 A rating")
	if s.Status != Short || r.Result != Short {
		t.Errorf("fuse %v, result %v", s.Status, r.Result)
	}
	r = checkElements(t, "4 A", testSupply, fuse("4 A"), testLoad)
	if s := stepOfID(t, r, "e2"); s.Status != Pass || len(s.Problems) != 0 || r.Result != Pass {
		t.Errorf("equal rating: %v %q, result %v", s.Status, s.Problems, r.Result)
	}
	r = checkElements(t, "4 A", testSupply, fuse("4.0 A"), testLoad)
	if r.Result != Pass {
		t.Errorf("4.0 A rating: result %v", r.Result)
	}
}

func TestNoRecordAndNoStatedValueIsNotChecked(t *testing.T) {
	r := checkElements(t, "4 A", testSupply, "{id: e2, title: Mystery switch, role: series}", testLoad)
	s := stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "e2 (Mystery switch) needs `resistance` or `drop`")
	if s.Status != NotChecked {
		t.Errorf("status = %v", s.Status)
	}
	if ld := stepOfID(t, r, "e3"); ld.Status != NotChecked {
		t.Errorf("later load = %v", ld.Status)
	}
	wantNoPass(t, r)
}

// ---- Never pass by accident ----

func TestNothingPassesByAccident(t *testing.T) {
	var s Status
	if s == Pass {
		t.Error("the zero Status is Pass")
	}
	if (Report{}).Result == Pass {
		t.Error("the zero Report passes")
	}
	rated := "{id: e2, title: Cable, role: series, drop: {value: 0.1 V, source: x}}"
	cases := []struct {
		name, current string
		chain         []string
	}{
		{"no load", "4 A", []string{testSupply, rated}},
		{"first isn't a supply", "4 A", []string{rated, testLoad}},
		{"empty current", "", []string{testSupply, rated, testLoad}},
		{"no elements", "4 A", nil},
		{"only a supply", "4 A", []string{testSupply}},
		{"stated negative drop", "4 A", []string{testSupply, "{id: e2, title: Cable, role: series, drop: {value: -0.1 V, source: x}}", testLoad}},
		{"supply with a drop", "4 A", []string{"{id: e1, title: Adapter, role: supply, voltage: {value: 5 V, source: x}, drop: {value: 0.1 V, source: x}}", rated, testLoad}},
		{"series with both", "4 A", []string{testSupply, "{id: e2, title: Cable, role: series, drop: {value: 0.1 V, source: x}, resistance: {value: 1 mohm, source: x}}", testLoad}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantNoPass(t, checkElements(t, tc.current, tc.chain...))
		})
	}
	// the control: the same chain with nothing wrong passes
	if r := checkElements(t, "4 A", testSupply, rated, testLoad); r.Result != Pass {
		t.Errorf("control chain: %v %q", r.Result, r.Problems)
	}
}

// ---- Floats ----

func TestAMarginZeroOnPaperPasses(t *testing.T) {
	r := checkElements(t, "4 A",
		"{id: e1, title: Adapter, role: supply, voltage: {value: 4.51 V, source: x}}",
		"{id: e2, title: Cable, role: series, drop: {value: 0.03 V, source: x}}",
		"{id: e3, title: Buffer, role: load, voltage: {value: 4.48 V, source: x}}")
	if r.Result != Pass {
		t.Errorf("result = %v, steps %+v", r.Result, r.Steps)
	}
}

// ---- Reads only records ----

func TestCheckReadsOnlyRecords(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	deps := strings.Fields(string(out))
	if len(deps) == 0 {
		t.Fatal("go list printed no packages")
	}
	forbidden := map[string]bool{
		"net": true, "net/http": true, "os/exec": true,
		"github.com/andycondon/loremason/packs/foreman":            true,
		"github.com/andycondon/loremason/packs/foreman/tracker":    true,
		"github.com/andycondon/loremason/packs/foreman/issues":     true,
		"github.com/andycondon/loremason/packs/foreman/issuecache": true,
		"github.com/andycondon/loremason/internal/index":           true,
	}
	for _, d := range deps {
		if forbidden[d] {
			t.Errorf("packs/sparky/margin depends on %s", d)
		}
	}
}

// ---- Citations ----

func TestCitationMessages(t *testing.T) {
	jack := [][3]string{{"Contact resistance", "30 milliohm max", ""}, {"Cold resistance", "20 milliohm", "cold"}}
	res := func(extra string) string { return "resistance: {value: 30 mohm" + extra + "}" }
	cases := []struct {
		name, values string
		rows         [][3]string
		want         string
	}{
		{"neither", res(""), jack, "`resistance` of e2 (Jack) needs exactly one of `rating` or `source`"},
		{"both", res(", rating: Contact resistance, source: x"), jack, "`resistance` of e2 (Jack) needs exactly one of `rating` or `source`"},
		{"condition with a source", res(", source: x, condition: cold"), jack, "`condition` of e2 (Jack) goes with a rating, not a stated value"},
		{"no part rows", res(", rating: Contact resistance"), nil, "part_j1j1j1 states no rating `Contact resistance`"},
		{"no rating", res(", rating: Wiper noise"), jack, "part_j1j1j1 states no rating `Wiper noise`"},
		{"only at", res(", rating: Cold resistance"), jack, "part_j1j1j1 gives `Cold resistance` only at cold, not at no condition"},
		{"only at, cited condition", res(", rating: Contact resistance, condition: hot"), jack, "part_j1j1j1 gives `Contact resistance` only at no condition, not at hot"},
		{"number", "resistance: {value: 0.03 ohm, rating: Contact resistance}", jack, "part_j1j1j1's value for `Contact resistance` is `30 milliohm max`, which doesn't hold 0.03 ohm"},
		{"prefix", "resistance: {value: 30 uohm, rating: Contact resistance}", jack, "part_j1j1j1's value for `Contact resistance` is `30 milliohm max`, in mohm, not uohm"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantNotChecked(t, citedChain(t, "4 A", []string{"cold", "hot"}, tc.rows, tc.values), tc.want)
		})
	}
}

func TestCitationConditionNotAccepted(t *testing.T) {
	rows := [][3]string{{"Supply voltage", "4.5 to 5.5 V", "variant B"}}
	v := "resistance: {value: 4.5 mohm, rating: Supply voltage, condition: variant B}"
	wantNotChecked(t, citedChain(t, "4 A", []string{"variant A", "variant C"}, rows, v),
		"`resistance` of e2 (Jack) is rated at variant B, which the chain doesn't accept (it accepts: variant A, variant C)")
	wantNotChecked(t, citedChain(t, "4 A", nil, rows, v),
		"`resistance` of e2 (Jack) is rated at variant B, which the chain doesn't accept (it accepts none)")
}

func TestCitationNeedsAPartWithRatings(t *testing.T) {
	cite := "{id: e2, title: Jack, role: series, resistance: {value: 30 mohm, rating: Contact resistance}}"
	r := checkElements(t, "4 A", testSupply, cite, testLoad)
	s := stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "`resistance` of e2 (Jack) cites a rating, but has no part record")
	if s.Status != NotChecked || s.Out == nil {
		t.Errorf("status %v, out %s", s.Status, str(s.Out))
	}
	wantNoPass(t, r)

	// a link to a record that isn't a part
	r = checkRecords(t, map[string]string{
		"chain/" + testChainID + ".md": chainRecord(testChainID, "4 A", nil, testSupply,
			"{id: e2, title: Jack, role: series, part: "+testChainID+", resistance: {value: 30 mohm, rating: Contact resistance}}", testLoad),
	})
	s = stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "`resistance` of e2 (Jack) cites a rating, but links to "+testChainID+", which has no Ratings table")
	if s.Status != NotChecked || s.Out == nil {
		t.Errorf("status %v, out %s", s.Status, str(s.Out))
	}
	wantNoPass(t, r)
}

func TestACitationFailureComesBeforeAShortfall(t *testing.T) {
	rows := [][3]string{{"Max current", "3 A", ""}}
	r := citedChain(t, "4 A", nil, rows, "drop: {value: 0.1 V, source: x}, current_rating: {value: 3 A, rating: Wrong}")
	s := stepOfID(t, r, "e2")
	if s.Status != NotChecked || len(s.Problems) != 2 || !strings.Contains(s.Problems[0].Text, "states no rating") || !strings.Contains(s.Problems[1].Text, "above its 3 A rating") {
		t.Errorf("status %v, problems %q", s.Status, s.Problems)
	}
	wantNoPass(t, r)
}

func TestAStatedValueIsNeverComparedWithThePart(t *testing.T) {
	r := citedChain(t, "4 A", nil, [][3]string{{"Contact resistance", "30 milliohm max", ""}}, "resistance: {value: 99 ohm, source: bench}")
	s := stepOfID(t, r, "e2")
	for _, p := range s.Problems {
		if strings.Contains(p.Text, "part_j1j1j1") {
			t.Errorf("problem %q compares a stated value with the part", p.Text)
		}
	}
	if s.How != "99 ohm × 4 A; stated: bench" {
		t.Errorf("how = %q", s.How)
	}
}

func TestCellReading(t *testing.T) {
	cases := []struct {
		name, cell, field, cited, current, want string // want "" is a pass
	}{
		{"milliohm max", "30 milliohm max", "resistance", "30 mohm", "4 A", ""},
		{"milliohm, micro", "30 milliohm max", "resistance", "30 uohm", "4 A", "part_j1j1j1's value for `Item` is `30 milliohm max`, in mohm, not uohm"},
		{"milliohm, ohm", "30 milliohm max", "resistance", "0.03 ohm", "4 A", "part_j1j1j1's value for `Item` is `30 milliohm max`, which doesn't hold 0.03 ohm"},
		{"max +-25 mA", "max +-25 mA", "current_rating", "25 mA", "20 mA", ""},
		{"megohm min", "30 megohm min", "resistance", "30 ohm", "4 A", "part_j1j1j1's value for `Item` is `30 megohm min`, in Mohm, not ohm"},
		{"range low end", "4.5 to 5.5 V", "voltage", "4.5 V", "4 A", ""},
		{"5 A", "5 A", "current_rating", "5 A", "4 A", ""},
		{"4.0 A", "4.0 A", "current_rating", "4 A", "3 A", ""},
		{"mOhm", "30 mOhm", "resistance", "30 mohm", "4 A", ""},
		{"250 VAC", "250 VAC", "voltage", "250 V", "4 A", ""},
		{"1,000 ohm", "1,000 ohm", "resistance", "1000 ohm", "1 A", ""},
		{"mOhm, micro", "30 mOhm max", "resistance", "30 uohm", "4 A", "part_j1j1j1's value for `Item` is `30 mOhm max`, in mohm, not uohm"},
		{"Adc, kA", "5 Adc", "current_rating", "5 kA", "4 A", "part_j1j1j1's value for `Item` is `5 Adc`, in A, not kA"},
		{"milliohm, as current", "30 milliohm max", "current_rating", "30 A", "4 A", "part_j1j1j1's value for `Item` is `30 milliohm max`, which gives no value in A"},
		{"temperature, not current", "max +-1 uA (TA = 25 C: max +-0.1)", "current_rating", "25 uA", "1 uA", "part_j1j1j1's value for `Item` is `max +-1 uA (TA = 25 C: max +-0.1)`, which doesn't hold 25 uA"},
		{"thousands", "1,000 ohm", "resistance", "1 ohm", "1 A", "part_j1j1j1's value for `Item` is `1,000 ohm`, which doesn't hold 1 ohm"},
		{"leading point", ".5 V", "voltage", "5 V", "4 A", "part_b1b1b1's value for `Item` is `.5 V`, which doesn't hold 5 V"},
		{"VAC, mV", "250 VAC", "voltage", "250 mV", "4 A", "part_b1b1b1's value for `Item` is `250 VAC`, in V, not mV"},
		{"MΩ, mohm", "30 MΩ", "resistance", "30 mohm", "4 A", "part_j1j1j1's value for `Item` is `30 MΩ`, in Mohm, not mohm"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := [][3]string{{"Item", tc.cell, ""}}
			value := tc.field + ": {value: " + tc.cited + ", rating: Item}"
			var r Report
			if tc.field == "voltage" { // a load cites its minimum
				r = checkRecords(t, map[string]string{
					"part/" + testBufID + ".md": partRecord(testBufID, "Buffer", rows...),
					"chain/" + testChainID + ".md": chainRecord(testChainID, tc.current, nil, testSupply,
						"{id: e2, title: Jack, role: load, part: "+testBufID+", voltage: {value: "+tc.cited+", rating: Item}}"),
				})
			} else {
				r = citedChain(t, tc.current, nil, rows, value)
			}
			s := stepOfID(t, r, "e2")
			if tc.want == "" {
				// a load citing its minimum may still be short of it; the cell is read
				if s.Status == NotChecked || (tc.field != "voltage" && (len(s.Problems) != 0 || s.Status != Pass)) {
					t.Errorf("status %v, problems %q", s.Status, s.Problems)
				}
				return
			}
			if s.Status != NotChecked {
				t.Errorf("status = %v", s.Status)
			}
			wantProblem(t, s.Problems, tc.want)
			wantNoPass(t, r)
		})
	}
}

func TestSeriesDropFromRating(t *testing.T) {
	r := citedChain(t, "4 A", nil, [][3]string{{"Contact resistance", "20 milliohm max", ""}}, "resistance: {value: 20 mohm, rating: Contact resistance}")
	s := stepOfID(t, r, "e2")
	if len(s.Problems) != 0 || str(s.Drop) != "80 mV" || s.Status != Pass {
		t.Fatalf("drop %s, status %v, problems %q", str(s.Drop), s.Status, s.Problems)
	}
	if want := volts(s.In.Value - 0.08); s.Out == nil || Below(*s.Out, want) || Below(want, *s.Out) {
		t.Errorf("out = %s, want in less 80 mV", str(s.Out))
	}
	if s.How != "20 mohm × 4 A; Contact resistance, "+testJackID {
		t.Errorf("how = %q", s.How)
	}
}

func TestACitedConditionTheChainAccepts(t *testing.T) {
	rows := [][3]string{{"Contact  resistance", "4.5 mohm", "variant   A"}}
	r := citedChain(t, "4 A", []string{"variant A"}, rows, "resistance: {value: 4.5 mohm, rating: Contact resistance, condition: variant A}")
	if s := stepOfID(t, r, "e2"); len(s.Problems) != 0 {
		t.Errorf("problems %q", s.Problems)
	}
}

func TestACitedCurrentRating(t *testing.T) {
	cite := func(rating string, rows [][3]string) Step {
		r := citedChain(t, "4 A", nil, rows, "current_rating: {value: "+rating+", rating: Max current}")
		return stepOfID(t, r, "e2")
	}
	if s := cite("4 A", [][3]string{{"Max current", "4.0 A", ""}}); s.Status != Pass || len(s.Problems) != 0 {
		t.Errorf("4 A against 4.0 A: %v %q", s.Status, s.Problems)
	}
	s := cite("3 A", [][3]string{{"Max current", "3 A", ""}})
	wantProblem(t, s.Problems, "4 A runs through it, above its 3 A rating")
	if s.Status != Short {
		t.Errorf("3 A at 4 A: %v", s.Status)
	}
}

func TestALoadNeedsFailureKeepsLaterVoltages(t *testing.T) {
	r := checkElements(t, "4 A", testSupply,
		"{id: e2, title: Early load, role: load, voltage: {value: abc, source: x}}",
		"{id: e5, title: Cable, role: series, drop: {value: 0.1 V, source: gauge}}",
		"{id: e4, title: Buffer, role: load, voltage: {value: 4.5 V, source: x}}")
	if s := stepOfID(t, r, "e2"); s.Status != NotChecked || s.In == nil {
		t.Errorf("early load: %v, in %s", s.Status, str(s.In))
	}
	if s := stepOfID(t, r, "e4"); s.In == nil || str(s.In) != "4.9 V" || s.Status != Pass {
		t.Errorf("later load: %v, in %s", s.Status, str(s.In))
	}
	wantNoPass(t, r)
}

func TestStatusStrings(t *testing.T) {
	for s, want := range map[Status]string{Pass: "pass", Short: "short", NotChecked: "not checked"} {
		if s.String() != want {
			t.Errorf("%d = %q, want %q", int(s), s.String(), want)
		}
	}
}

func TestAShortfallOfOneMicrovoltIsShort(t *testing.T) {
	r := checkElements(t, "4 A", "{id: e1, title: Supply, role: supply, voltage: {value: 4.499999 V, source: x}}", testLoad)
	s := stepOfID(t, r, "e3")
	if s.Status != Short {
		t.Errorf("status = %v, problems %q", s.Status, s.Problems)
	}
	if r.Result != Short {
		t.Errorf("result = %v", r.Result)
	}
}

func TestABadCurrentRatingDoesNotHideALaterShortfall(t *testing.T) {
	r := checkElements(t, "4 A", "{id: e1, title: Supply, role: supply, voltage: {value: 4 V, source: x}, current_rating: {value: 3 V, source: x}}", testLoad)
	if s := stepOfID(t, r, "e1"); s.Status != NotChecked {
		t.Errorf("supply = %v", s.Status)
	}
	s := stepOfID(t, r, "e3")
	if s.In == nil || s.Status != Short {
		t.Errorf("load: in %s, status %v, problems %q", str(s.In), s.Status, s.Problems)
	}
}

// ---- Labels ----

// onResistance is the row the label tests cite, at a condition the chain accepts.
func onResistance(cell string) [][3]string { return [][3]string{{"On-resistance", cell, "variant A"}} }

// citeResistance checks a chain whose jack e2 cites its On-resistance, as
// resistance, with the value given.
func citeResistance(t *testing.T, cell, value string) Report {
	t.Helper()
	return citedChain(t, "4 A", []string{"variant A"}, onResistance(cell),
		"resistance: {value: "+value+", rating: On-resistance, condition: variant A}")
}

func TestATypicalResistanceIsRefused(t *testing.T) {
	r := citeResistance(t, "11.8 mΩ (typ), max 14.8 mΩ", "11.8 mohm")
	s := stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "`resistance` of e2 (Jack) is 11.8 mohm, which part_j1j1j1 labels typical in `On-resistance`; the chain needs its maximum: cite the cell's maximum, or state the value with `source:` saying why")
	if s.Status != NotChecked || s.Drop != nil || s.Out != nil {
		t.Errorf("status %v, drop %s, out %s", s.Status, str(s.Drop), str(s.Out))
	}
	if e4 := stepOfID(t, r, "e4"); e4.In != nil {
		t.Errorf("the step after a refused value has In %s", str(e4.In))
	}
	wantNoPass(t, r)
}

func TestAMaximumResistanceIsAccepted(t *testing.T) {
	r := citeResistance(t, "11.8 mΩ (typ), max 14.8 mΩ", "14.8 mohm")
	s := stepOfID(t, r, "e2")
	if len(s.Problems) != 0 || len(s.Warnings) != 0 || str(s.Drop) != "59.2 mV" {
		t.Errorf("problems %q, warnings %q, drop %s", s.Problems, s.Warnings, str(s.Drop))
	}
}

func TestTheSameNumberLabelledTwiceIsAccepted(t *testing.T) {
	r := citeResistance(t, "typ 14.8 mΩ, max 14.8 mΩ", "14.8 mohm")
	s := stepOfID(t, r, "e2")
	if len(s.Problems) != 0 || len(s.Warnings) != 0 || str(s.Drop) != "59.2 mV" {
		t.Errorf("problems %q, warnings %q, drop %s", s.Problems, s.Warnings, str(s.Drop))
	}
}

func TestSeveralWrongLabelsAreAllNamed(t *testing.T) {
	r := citeResistance(t, "typ 14.8 mΩ, nom 14.8 mΩ", "14.8 mohm")
	wantProblem(t, stepOfID(t, r, "e2").Problems, "`resistance` of e2 (Jack) is 14.8 mohm, which part_j1j1j1 labels typical and nominal in `On-resistance`; the chain needs its maximum: cite the cell's maximum, or state the value with `source:` saying why")
}

func TestATypicalDropIsRefused(t *testing.T) {
	r := citedChain(t, "4 A", []string{"variant A"}, [][3]string{{"Drop", "typ 0.1 V, max 0.2 V", "variant A"}},
		"drop: {value: 0.1 V, rating: Drop, condition: variant A}")
	s := stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "`drop` of e2 (Jack) is 0.1 V, which part_j1j1j1 labels typical in `Drop`; the chain needs its maximum: cite the cell's maximum, or state the value with `source:` saying why")
	if s.Status != NotChecked || s.Drop != nil || s.Out != nil {
		t.Errorf("status %v, drop %s, out %s", s.Status, str(s.Drop), str(s.Out))
	}
	if e4 := stepOfID(t, r, "e4"); e4.In != nil {
		t.Errorf("the step after a refused drop has In %s", str(e4.In))
	}
	wantNoPass(t, r)
}

func TestTheSameNumberLabelledDifferentlyInTwoRows(t *testing.T) {
	cite := func(second string) Report {
		return citedChain(t, "4 A", []string{"variant A"},
			[][3]string{{"On-resistance", "typ 14.8 mΩ", "variant A"}, {"On-resistance", second, "variant A"}},
			"resistance: {value: 14.8 mohm, rating: On-resistance, condition: variant A}")
	}
	s := stepOfID(t, cite("max 14.8 mΩ"), "e2")
	if len(s.Problems) != 0 || len(s.Warnings) != 0 || str(s.Drop) != "59.2 mV" {
		t.Errorf("problems %q, warnings %q, drop %s", s.Problems, s.Warnings, str(s.Drop))
	}
	s = stepOfID(t, cite("nom 14.8 mΩ"), "e2")
	wantProblem(t, s.Problems, "`resistance` of e2 (Jack) is 14.8 mohm, which part_j1j1j1 labels typical and nominal in `On-resistance`; the chain needs its maximum: cite the cell's maximum, or state the value with `source:` saying why")
}

func TestAWordAfterAConditionLabelsTheNextNumber(t *testing.T) {
	r := citeResistance(t, "at 4 A typ 11.8 mΩ max 14.8 mΩ", "11.8 mohm")
	s := stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "`resistance` of e2 (Jack) is 11.8 mohm, which part_j1j1j1 labels typical in `On-resistance`; the chain needs its maximum: cite the cell's maximum, or state the value with `source:` saying why")
	if s.Status != NotChecked {
		t.Errorf("status %v", s.Status)
	}
}

func TestATrailingLabelBeforeAConditionIsKept(t *testing.T) {
	r := citeResistance(t, "11.8 mΩ typ (VGS = 10 V), 14.8 mΩ max (VGS = 10 V)", "11.8 mohm")
	s := stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "`resistance` of e2 (Jack) is 11.8 mohm, which part_j1j1j1 labels typical in `On-resistance`; the chain needs its maximum: cite the cell's maximum, or state the value with `source:` saying why")
}

func TestALabelWordBeforeANumberWithNoUnit(t *testing.T) {
	r := citeResistance(t, "typ 14.8, max 14.8 mΩ", "14.8 mohm")
	s := stepOfID(t, r, "e2")
	if len(s.Problems) != 0 || str(s.Drop) != "59.2 mV" {
		t.Errorf("problems %q, drop %s", s.Problems, str(s.Drop))
	}
}

func TestASuppliesTypicalVoltageIsRefused(t *testing.T) {
	records := func(value string) map[string]string {
		return map[string]string{
			"part/" + testJackID + ".md": partRecord(testJackID, "Regulator", [3]string{"Output", "min 4.75 V, typ 5 V, max 5.25 V", ""}),
			"chain/" + testChainID + ".md": chainRecord(testChainID, "4 A", nil,
				"{id: e1, title: Regulator, role: supply, part: "+testJackID+", voltage: {value: "+value+", rating: Output}}",
				testCable, testLoad),
		}
	}
	r := checkRecords(t, records("5 V"))
	s := stepOfID(t, r, "e1")
	wantProblem(t, s.Problems, "`voltage` of e1 (Regulator) is 5 V, which part_j1j1j1 labels typical in `Output`; the chain needs its minimum: cite the cell's minimum, or state the value with `source:` saying why")
	if s.Status != NotChecked || s.In != nil {
		t.Errorf("status %v, in %s", s.Status, str(s.In))
	}
	if c := stepOfID(t, r, "e2"); c.In != nil || c.Out != nil {
		t.Errorf("the cable after a refused supply has In %s, Out %s", str(c.In), str(c.Out))
	}
	wantNoPass(t, r)

	r = checkRecords(t, records("4.75 V"))
	s = stepOfID(t, r, "e1")
	if len(s.Problems) != 0 || len(s.Warnings) != 0 || str(s.In) != "4.75 V" {
		t.Errorf("minimum: problems %q, warnings %q, in %s", s.Problems, s.Warnings, str(s.In))
	}
}

func TestALoadCitesItsMinimumVoltage(t *testing.T) {
	for _, cell := range []string{"min 4.5 V, max 5.5 V", "4.5 to 5.5 V"} {
		r := checkRecords(t, map[string]string{
			"part/" + testBufID + ".md": partRecord(testBufID, "Buffer", [3]string{"Supply voltage", cell, ""}),
			"chain/" + testChainID + ".md": chainRecord(testChainID, "4 A", nil, testSupply, testCable,
				"{id: e3, title: Buffer, role: load, part: "+testBufID+", voltage: {value: 4.5 V, rating: Supply voltage}}"),
		})
		s := stepOfID(t, r, "e3")
		if len(s.Problems) != 0 || len(s.Warnings) != 0 || str(s.Margin) != "400 mV" || r.Result != Pass {
			t.Errorf("%q: problems %q, warnings %q, margin %s, result %v", cell, s.Problems, s.Warnings, str(s.Margin), r.Result)
		}
	}
	// the highest voltage of the cell is not its minimum
	for _, cell := range []string{"min 4.5 V, max 5.5 V", "4.5 to 5.5 V"} {
		r := checkRecords(t, map[string]string{
			"part/" + testBufID + ".md": partRecord(testBufID, "Buffer", [3]string{"Supply voltage", cell, ""}),
			"chain/" + testChainID + ".md": chainRecord(testChainID, "4 A", nil, testSupply, testCable,
				"{id: e3, title: Buffer, role: load, part: "+testBufID+", voltage: {value: 5.5 V, rating: Supply voltage}}"),
		})
		s := stepOfID(t, r, "e3")
		wantProblem(t, s.Problems, "`voltage` of e3 (Buffer) is 5.5 V, which part_b1b1b1 labels maximum in `Supply voltage`; the chain needs its minimum: cite the cell's minimum, or state the value with `source:` saying why")
		if s.Margin != nil {
			t.Errorf("%q: margin %s from a refused value", cell, str(s.Margin))
		}
	}
}

func TestATypicalCurrentRatingIsRefused(t *testing.T) {
	r := citedChain(t, "4 A", nil, [][3]string{{"Max current", "typ 5 A", ""}}, "current_rating: {value: 5 A, rating: Max current}")
	s := stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "`current_rating` of e2 (Jack) is 5 A, which part_j1j1j1 labels typical in `Max current`; the chain needs its maximum: cite the cell's maximum, or state the value with `source:` saying why")
	if s.Status != NotChecked || s.Rating != nil {
		t.Errorf("status %v, rating %s", s.Status, str(s.Rating))
	}
	if str(s.Out) != "4.9 V" { // a current rating doesn't block the voltage
		t.Errorf("out = %s", str(s.Out))
	}
	wantNoPass(t, r)
}

func TestAnUnlabelledNumberIsUsedWithAWarning(t *testing.T) {
	cite := func(current string) Report {
		return citedChain(t, current, nil, [][3]string{{"Max current", "5 A", ""}}, "current_rating: {value: 5 A, rating: Max current}")
	}
	r := cite("4 A")
	s := stepOfID(t, r, "e2")
	want := "`current_rating` of e2 (Jack) is 5 A, which part_j1j1j1 gives in `Max current` with no min, typ or max; the chain needs its maximum: if the datasheet labels it max, add `max` to the cell (with `mason revise` if the part is sealed); otherwise state the value with `source:`"
	if !slices.Equal(s.Warnings, []string{want}) || len(s.Problems) != 0 || s.Status != Pass || str(s.Rating) != "5 A" {
		t.Errorf("warnings %q, problems %q, status %v, rating %s", s.Warnings, s.Problems, s.Status, str(s.Rating))
	}
	if r.Result != Pass || r.Warnings() != 1 {
		t.Errorf("result %v, warnings %d", r.Result, r.Warnings())
	}
	// the number is still used: an over-current is found
	r = cite("6 A")
	s = stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "6 A runs through it, above its 5 A rating")
	if s.Status != Short || len(s.Warnings) != 1 {
		t.Errorf("status %v, warnings %q", s.Status, s.Warnings)
	}
}

func TestALabelIsNotReadForAStatedValue(t *testing.T) {
	r := citedChain(t, "4 A", nil, [][3]string{{"On-resistance", "typ 14.8 mΩ", ""}}, "resistance: {value: 14.8 mohm, source: bench}")
	s := stepOfID(t, r, "e2")
	if len(s.Problems) != 0 || len(s.Warnings) != 0 || s.How != "14.8 mohm × 4 A; stated: bench" || r.Warnings() != 0 {
		t.Errorf("problems %q, warnings %q, how %q", s.Problems, s.Warnings, s.How)
	}
}

// A bare label word between two numbers labels the second, so 4.5 V has no
// label and 5.5 V is the maximum.
func TestACitationReadsABareWordBetweenNumbers(t *testing.T) {
	load := func(cited string) Step {
		rows := [][3]string{{"Supply voltage", "4.5 V max 5.5 V", ""}}
		r := checkRecords(t, map[string]string{
			"part/" + testBufID + ".md": partRecord(testBufID, "Buffer", rows...),
			"chain/" + testChainID + ".md": chainRecord(testChainID, "4 A", nil, testSupply,
				"{id: e2, title: Buffer, role: load, part: "+testBufID+", voltage: {value: "+cited+", rating: Supply voltage}}"),
		})
		return stepOfID(t, r, "e2")
	}
	s := load("5.5 V") // a load needs the minimum, and 5.5 V is the maximum
	if s.Status != NotChecked {
		t.Errorf("5.5 V as a load's voltage: status %v, problems %q", s.Status, s.Problems)
	}
	wantProblem(t, s.Problems, "`voltage` of e2 (Buffer) is 5.5 V, which part_b1b1b1 labels maximum in `Supply voltage`; the chain needs its minimum: cite the cell's minimum, or state the value with `source:` saying why")
	s = load("4.5 V") // 4.5 V has no label
	if len(s.Warnings) == 0 {
		t.Errorf("4.5 V: no warning, problems %q", s.Problems)
	}

	series := func(cited string) Step {
		rows := [][3]string{{"Resistance", "11.8 mΩ max 14.8 mΩ", ""}}
		return stepOfID(t, citedChain(t, "4 A", nil, rows, "resistance: {value: "+cited+", rating: Resistance}"), "e2")
	}
	if s := series("14.8 mohm"); s.Status == NotChecked || len(s.Problems) != 0 || len(s.Warnings) != 0 {
		t.Errorf("14.8 mohm: status %v, problems %q, warnings %q", s.Status, s.Problems, s.Warnings)
	}
	if s := series("11.8 mohm"); len(s.Warnings) == 0 {
		t.Errorf("11.8 mohm: no warning, status %v, problems %q", s.Status, s.Problems)
	}
}
