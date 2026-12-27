package margin

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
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
		{"load needs voltage or total", []string{testSupply, testCable, load("")}, "e3", "e3 (Buffer) needs `voltage` or `total`"},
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
		{"resistance below zero", []string{testSupply, s("resistance: " + v("-1 mohm")), testLoad}, "e2", "`resistance` of e2 (Cable) is -1 mohm, below zero"},
		{"supply voltage zero", []string{sup("voltage: " + v("0 V")), testCable, testLoad}, "e1", "`voltage` of e1 (Adapter) is 0 V; it can't be zero"},
		{"load voltage zero", []string{testSupply, testCable, load("voltage: " + v("0 V"))}, "e3", "`voltage` of e3 (Buffer) is 0 V; it can't be zero"},
		{"current rating zero", []string{testSupply, s("drop: " + v("0.1 V") + ", current_rating: " + v("0 A")), testLoad}, "e2", "`current_rating` of e2 (Cable) is 0 A; it can't be zero"},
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

// ---- Negative voltages, drops and current ratings ----

// supplyOf, dropOf and loadOf are elements e1, e2 and e3 with a stated value.
func supplyOf(v string) string {
	return "{id: e1, title: Supply, role: supply, voltage: {value: " + v + ", source: x}}"
}

func dropOf(v string) string {
	return "{id: e2, title: Cable, role: series, drop: {value: " + v + ", source: x}}"
}

func loadOf(v string) string {
	return "{id: e3, title: Buffer, role: load, voltage: {value: " + v + ", source: x}}"
}

func TestALoadOnANegativeRailIsComparedBySize(t *testing.T) {
	cases := []struct {
		name, needs, margin string
		status              Status
		want                []string
	}{
		{"spare", "-10 V", "1 V", Pass, nil},
		{"none to spare", "-11 V", "0 V", Pass, nil},
		{"short", "-11.5 V", "-500 mV", Short, []string{"-11 V reaches it, closer to zero than the -11.5 V it needs, short by 500 mV"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := checkElements(t, "4 A", supplyOf("-12 V"), dropOf("1 V"), loadOf(tc.needs))
			s := stepOfID(t, r, "e3")
			assert.Equal(t, "-11 V", str(s.In))
			assert.Equal(t, tc.margin, str(s.Margin))
			assert.Equal(t, tc.status, s.Status)
			assert.Equal(t, tc.status, r.Result)
			assert.Equal(t, tc.want, problemTexts(s.Problems))
		})
	}
}

func TestADropOfEitherSignGoesTowardZero(t *testing.T) {
	cases := []struct{ name, supply, drop, load, out string }{
		{"positive rail, positive drop", "5 V", "1.2 V", "3 V", "3.8 V"},
		{"positive rail, negative drop", "5 V", "-1.2 V", "3 V", "3.8 V"},
		{"negative rail, positive drop", "-5 V", "1.2 V", "-3 V", "-3.8 V"},
		{"negative rail, negative drop", "-5 V", "-1.2 V", "-3 V", "-3.8 V"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := checkElements(t, "4 A", supplyOf(tc.supply), dropOf(tc.drop), loadOf(tc.load))
			s := stepOfID(t, r, "e2")
			assert.Equal(t, tc.drop, str(s.Drop))
			assert.Equal(t, tc.out, str(s.Out))
			assert.Equal(t, Pass, r.Result)
		})
	}
}

func TestAResistanceGoesTowardZeroOnANegativeRail(t *testing.T) {
	cases := []struct{ name, supply, load, drop, out string }{
		{"negative rail", "-5 V", "-4 V", "200 mV", "-4.8 V"},
		{"positive rail", "5 V", "4 V", "200 mV", "4.8 V"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := checkElements(t, "2 A", supplyOf(tc.supply),
				"{id: e2, title: Cable, role: series, resistance: {value: 100 mohm, source: x}}", loadOf(tc.load))
			s := stepOfID(t, r, "e2")
			assert.Equal(t, tc.drop, str(s.Drop))
			assert.Equal(t, tc.out, str(s.Out))
			assert.Equal(t, Pass, r.Result)
		})
	}
}

func TestANegativeCurrentRatingIsComparedBySize(t *testing.T) {
	cases := []struct {
		name, current string
		status        Status
		want          []string
	}{
		{"under", "4 A", Pass, nil},
		{"equal", "13 A", Pass, nil},
		{"over", "14 A", Short, []string{"14 A runs through it, above its 13 A rating"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := checkElements(t, tc.current, supplyOf("-12 V"),
				"{id: e2, title: Fuse, role: series, drop: {value: 1 V, source: x}, current_rating: {value: -13 A, source: x}}", loadOf("-10 V"))
			s := stepOfID(t, r, "e2")
			assert.Equal(t, "-13 A", str(s.Rating))
			assert.Equal(t, tc.status, s.Status)
			assert.Equal(t, tc.status, r.Result)
			assert.Equal(t, tc.want, problemTexts(s.Problems))
		})
	}
}

func TestAResistanceOrACurrentCannotBeNegative(t *testing.T) {
	resistor := func(v string) string {
		return "{id: e2, title: Cable, role: series, resistance: {value: " + v + ", source: x}}"
	}
	cases := []struct{ name, current, resistance, want string }{
		{"resistance", "4 A", "-30 mohm", "`resistance` of e2 (Cable) is -30 mohm, below zero"},
		{"current", "-4 A", "30 mohm", "the chain's `current` is -4 A, below zero"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := checkElements(t, tc.current, supplyOf("-12 V"), resistor(tc.resistance), loadOf("-10 V"))
			problems := append(stepOfID(t, r, "e2").Problems, r.Problems...)
			assert.Contains(t, problemTexts(problems), tc.want)
			assert.Nil(t, stepOfID(t, r, "e2").Out)
			assert.NotEqual(t, Pass, r.Result)
		})
	}
}

func TestALoadOnTheOtherSideOfZeroIsRefused(t *testing.T) {
	gap := "{id: e2, title: Cable, role: series}"
	cases := []struct {
		name, supply, series, needs, want string // want "" says nothing about signs
	}{
		{"negative load on a positive rail", "5 V", dropOf("1 V"), "-0.3 V", "e3 (Buffer) needs -300 mV, but the supply gives 5 V: their signs differ"},
		{"positive load on a negative rail", "-12 V", dropOf("1 V"), "10 V", "e3 (Buffer) needs 10 V, but the supply gives -12 V: their signs differ"},
		{"a voltage between is unknown", "-12 V", gap, "10 V", "e3 (Buffer) needs 10 V, but the supply gives -12 V: their signs differ"},
		{"the supply's voltage can't be used", "0 V", dropOf("1 V"), "-10 V", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := checkElements(t, "4 A", supplyOf(tc.supply), tc.series, loadOf(tc.needs))
			s := stepOfID(t, r, "e3")
			assert.Equal(t, NotChecked, s.Status)
			assert.Nil(t, s.Margin)
			assert.Equal(t, NotChecked, r.Result)
			if tc.want == "" {
				assert.NotContains(t, strings.Join(problemTexts(s.Problems), "|"), "signs differ")
				return
			}
			assert.Contains(t, problemTexts(s.Problems), tc.want)
			for _, p := range s.Problems {
				assert.Equal(t, NotChecked, p.Status, p.Text)
			}
		})
	}
}

func TestADropBiggerThanTheVoltageIsNeverAPass(t *testing.T) {
	second := "{id: e4, title: Fuse, role: series, drop: {value: 1 V, source: x}}"
	over := func(drop, in string) []string {
		return []string{"its drop of " + drop + " is bigger in size than the " + in + " reaching it, so the voltage runs out and leaves 0 V"}
	}
	cases := []struct {
		name, supply, series, load string
		want                       []string // e2's problems
	}{
		{"positive rail", "5 V", dropOf("6 V"), "0.5 V", over("6 V", "5 V")},
		{"negative rail", "-5 V", dropOf("6 V"), "-0.5 V", over("6 V", "-5 V")},
		{"negative drop", "-5 V", dropOf("-6 V"), "-0.5 V", over("6 V", "-5 V")},
		{"resistance", "-5 V", "{id: e2, title: Cable, role: series, resistance: {value: 2 ohm, source: x}}", "-0.5 V", over("8 V", "-5 V")},
		{"a drop equal to the voltage", "-5 V", dropOf("5 V"), "-0.5 V", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := checkElements(t, "4 A", supplyOf(tc.supply), tc.series, second, loadOf(tc.load))
			first := stepOfID(t, r, "e2")
			assert.Equal(t, "0 V", str(first.Out))
			assert.Equal(t, tc.want, problemTexts(first.Problems))
			later := stepOfID(t, r, "e4")
			assert.Equal(t, "0 V", str(later.Out))
			assert.Empty(t, later.Problems)
			assert.Equal(t, Short, stepOfID(t, r, "e3").Status)
			assert.Equal(t, Short, r.Result)
		})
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
		{"1,000 ohm", "1,000 ohm", "resistance", "1000 ohm", "1 mA", "part_j1j1j1's value for `Item` is `1,000 ohm`, which doesn't hold 1000 ohm; `1,000 ohm` has a number that isn't read: " + howToRewrite("1,000") + ", in the part record (with `mason revise` if it is sealed)"},
		{"mOhm, micro", "30 mOhm max", "resistance", "30 uohm", "4 A", "part_j1j1j1's value for `Item` is `30 mOhm max`, in mohm, not uohm"},
		{"Adc, kA", "5 Adc", "current_rating", "5 kA", "4 A", "part_j1j1j1's value for `Item` is `5 Adc`, in A, not kA"},
		{"milliohm, as current", "30 milliohm max", "current_rating", "30 A", "4 A", "part_j1j1j1's value for `Item` is `30 milliohm max`, which gives no value in A"},
		{"temperature, not current", "max +-1 uA (TA = 25 C: max +-0.1)", "current_rating", "25 uA", "1 uA", "part_j1j1j1's value for `Item` is `max +-1 uA (TA = 25 C: max +-0.1)`, which doesn't hold 25 uA"},
		{"thousands", "1,000 ohm", "resistance", "1 ohm", "1 A", "part_j1j1j1's value for `Item` is `1,000 ohm`, which doesn't hold 1 ohm; `1,000 ohm` has a number that isn't read: " + howToRewrite("1,000") + ", in the part record (with `mason revise` if it is sealed)"},
		{"leading point", ".5 V", "voltage", "5 V", "4 A", "part_b1b1b1's value for `Item` is `.5 V`, which doesn't hold 5 V; `.5 V` has a number that isn't read: " + howToRewrite(".5") + ", in the part record (with `mason revise` if it is sealed)"},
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

// ---- Signs ----

// citeRating checks a chain at the given current whose series part has a rating
// that reads cell, cited as a current rating of cited.
func citeRating(t *testing.T, current, cell, cited string) Report {
	t.Helper()
	return citedChain(t, current, nil, [][3]string{{"Item", cell, ""}}, "current_rating: {value: "+cited+", rating: Item}")
}

func TestANumberWithItsRowsSignMatches(t *testing.T) {
	for _, tc := range []struct{ cell, cited string }{
		{"max -13 A", "-13 A"},
		{"max −13 A", "-13 A"},
		{"max 13 A", "13 A"},
	} {
		t.Run(tc.cell+" as "+tc.cited, func(t *testing.T) {
			s := stepOfID(t, citeRating(t, "4 A", tc.cell, tc.cited), "e2")
			if len(s.Problems) != 0 || len(s.Warnings) != 0 || s.Status != Pass {
				t.Errorf("status %v, problems %q, warnings %q", s.Status, s.Problems, s.Warnings)
			}
		})
	}
}

func TestANumberWithTheOtherSignDoesNotMatch(t *testing.T) {
	for _, tc := range []struct{ cell, cited, gives string }{
		{"max -13 A", "13 A", "-13 A, not 13 A"},
		{"max −13 A", "13 A", "-13 A, not 13 A"},
		{"max 13 A", "-13 A", "13 A, not -13 A"},
	} {
		t.Run(tc.cell+" as "+tc.cited, func(t *testing.T) {
			wantNotChecked(t, citeRating(t, "4 A", tc.cell, tc.cited),
				"part_j1j1j1's value for `Item` is `"+tc.cell+"`, where the sign differs: it gives "+tc.gives)
		})
	}
}

func TestALoadCannotPassOnANegativeLimitCitedWithoutItsSign(t *testing.T) {
	r := checkRecords(t, map[string]string{
		"part/" + testBufID + ".md": partRecord(testBufID, "Buffer", [3]string{"Input voltage", "min -0.3 V", ""}),
		"chain/" + testChainID + ".md": chainRecord(testChainID, "4 A", nil, testSupply,
			"{id: e2, title: Buffer, role: load, part: "+testBufID+", voltage: {value: 0.3 V, rating: Input voltage}}"),
	})
	s := stepOfID(t, r, "e2")
	wantProblem(t, s.Problems, "part_b1b1b1's value for `Input voltage` is `min -0.3 V`, where the sign differs: it gives -0.3 V, not 0.3 V")
	if s.Status != NotChecked {
		t.Errorf("status %v", s.Status)
	}
	wantNoPass(t, r)
}

func TestAPlusOrMinusNumberMatchesEitherSign(t *testing.T) {
	for _, cell := range []string{"max ±25 mA", "max +-25 mA"} {
		for _, cited := range []string{"25 mA", "-25 mA"} {
			t.Run(cell+" as "+cited, func(t *testing.T) {
				s := stepOfID(t, citeRating(t, "20 mA", cell, cited), "e2")
				if len(s.Problems) != 0 || s.Status != Pass {
					t.Errorf("status %v, problems %q", s.Status, s.Problems)
				}
			})
		}
	}
}

// ---- The one form ----

func TestANumberNotInTheOneFormInAChainIsNotRead(t *testing.T) {
	for _, tc := range []struct{ number, field, rewrite string }{
		{"1,5 V", "drop", `write "1,5" as 1.5`},
		{"1 250 V", "drop", `write "1 250" as 1250`},
		{"1e3 ohm", "resistance", `write "1e3" as 1000`},
	} {
		t.Run(tc.number, func(t *testing.T) {
			r := checkElements(t, "4 A", testSupply,
				"{id: e2, title: Cable, role: series, "+tc.field+": {value: '"+tc.number+"', source: x}}", testLoad)
			s := stepOfID(t, r, "e2")
			assert.Equal(t, NotChecked, s.Status)
			assert.Contains(t, strings.Join(problemTexts(s.Problems), "|"), tc.rewrite)
			wantNoPass(t, r)
			assert.Len(t, r.Steps, 3)
		})
	}
}

// citeRow checks a chain that cites v in a field of its unit from a row holding
// cell: volts as a load's minimum, amps as a current rating, ohms as a
// resistance.
func citeRow(t *testing.T, cell, v string) Report {
	t.Helper()
	switch {
	case strings.HasSuffix(v, " V"):
		return checkRecords(t, map[string]string{
			"part/" + testBufID + ".md": partRecord(testBufID, "Buffer", [3]string{"Item", cell, ""}),
			"chain/" + testChainID + ".md": chainRecord(testChainID, "1 mA", nil, testSupply,
				"{id: e2, title: Jack, role: load, part: "+testBufID+", voltage: {value: "+v+", rating: Item}}"),
		})
	case strings.HasSuffix(v, " A"):
		return citeRating(t, "1 mA", cell, v)
	}
	return citedChain(t, "1 mA", nil, [][3]string{{"Item", cell, ""}}, "resistance: {value: "+v+", rating: Item}")
}

// citeHeld checks a chain of the given supply whose load e2 cites, as its
// voltage, the value v of the row Item of a part with rows.
func citeHeld(t *testing.T, supply, v string, rows ...[3]string) Report {
	t.Helper()
	return checkRecords(t, map[string]string{
		"part/" + testBufID + ".md": partRecord(testBufID, "Buffer", rows...),
		"chain/" + testChainID + ".md": chainRecord(testChainID, "1 mA", nil, supplyOf(supply),
			"{id: e2, title: Jack, role: load, part: "+testBufID+", voltage: {value: "+v+", rating: Item}}"),
	})
}

func TestAnUnsettledNumberCannotPass(t *testing.T) {
	for _, cell := range []string{"min 1,250? V (unsettled)", "min 1.250? V (unsettled)"} {
		for _, cited := range []string{"1.25 V", "1250 V", "250 V"} {
			t.Run(cell+" as "+cited, func(t *testing.T) {
				r := citeHeld(t, "2000 V", cited, [3]string{"Item", cell, ""})
				s := stepOfID(t, r, "e2")
				assert.Equal(t, NotChecked, s.Status)
				problems := strings.Join(problemTexts(s.Problems), "|")
				assert.Contains(t, problems, "`"+cell+"` has a number that isn't read: ")
				assert.Contains(t, problems, "is unsettled")
				assert.Contains(t, problems, "in the part record (with `mason revise` if it is sealed)")
				assert.NotContains(t, problems, "gives no value in")
				assert.NotContains(t, problems, "could be")
				wantNoPass(t, r)
			})
		}
	}
}

func TestASettledNumberCanBeCited(t *testing.T) {
	r := citeHeld(t, "5 V", "1.25 V", [3]string{"Item", "min 1.25 V (read as 1.25 V: the user settled it)", ""})
	s := stepOfID(t, r, "e2")
	assert.Equal(t, Pass, s.Status)
	assert.Empty(t, s.Warnings)
	assert.Equal(t, Pass, r.Result)
}

func TestOtherNumbersPassBesideAnUnsettledOne(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows [][3]string
	}{
		{"another row", [][3]string{{"Other", "min 1,250? V (unsettled)", ""}, {"Item", "min 4.5 V", ""}}},
		{"one cell", [][3]string{{"Item", "min 4.5 V, max 5,500? V (unsettled)", ""}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := citeHeld(t, "5 V", "4.5 V", tc.rows...)
			s := stepOfID(t, r, "e2")
			assert.Equal(t, Pass, s.Status)
			assert.Empty(t, s.Problems)
			assert.Empty(t, s.Warnings)
			assert.Equal(t, Pass, r.Result)
		})
	}
}

func TestANumberNotInTheOneFormInARowNeverMatches(t *testing.T) {
	for _, tc := range []struct{ cell, cited, number string }{
		{"max 1,5 V", "5 V", "1,5"},
		{"max 1,5 V", "1.5 V", "1,5"},
		{"max 0,125 A", "125 A", "0,125"},
		{"max 1,000 ohm", "1000 ohm", "1,000"},
		{"max 1 250 ohm", "250 ohm", "1 250"},
		{"max 1 250 ohm", "1250 ohm", "1 250"},
		{"max 1e3 ohm", "3 ohm", "1e3"},
		{"max 10^3 ohm", "3 ohm", "10^3"},
		{"max 1.5×10^-3 ohm", "3 ohm", "1.5×10^-3"},
		{"max 1\u00a0250 ohm", "250 ohm", "1\u00a0250"},
		{"max 1\u2009250 ohm", "250 ohm", "1\u2009250"},
		{"max 1'250 ohm", "250 ohm", "1'250"},
		{"max .5 V", "5 V", ".5"},
		{"max .5 V", "0.5 V", ".5"},
		{"max 1.5 e3 ohm", "3 ohm", "1.5 e3"},
		{"max 10 ^3 ohm", "3 ohm", "10 ^3"},
		{"max 1.5 × 10 ^3 ohm", "3 ohm", "1.5 × 10 ^3"},
		{"max 1.5×10**3 ohm", "3 ohm", "1.5×10**3"},
		{"max 1.5×10e-3 ohm", "3 ohm", "1.5×10e-3"},
		{"max 1´250 ohm", "250 ohm", "1´250"},
		{"max 1′250 ohm", "250 ohm", "1′250"},
	} {
		t.Run(tc.cell+" as "+tc.cited, func(t *testing.T) {
			r := citeRow(t, tc.cell, tc.cited)
			s := stepOfID(t, r, "e2")
			assert.Equal(t, NotChecked, s.Status)
			problems := strings.Join(problemTexts(s.Problems), "|")
			assert.Contains(t, problems, "`"+tc.cell+"` has a number that isn't read: "+howToRewrite(tc.number)+", in the part record (with `mason revise` if it is sealed)")
			assert.NotContains(t, problems, "gives no value in")
			wantNoPass(t, r)
		})
	}
}

func TestANameFollowedByThreeDigitsGetsBothReadings(t *testing.T) {
	const either = "\" is either one number, to be "
	for _, tc := range []struct{ cell, cited, advice string }{
		{"VDD1 250 V", "250 V", "\"1 250" + either + "written as 1250 with a space between it and the name, or a name ending in 1 followed by 250, to be parted with a colon, as in \"1: 250\""},
		{"OUT1 500 mA max", "500 mA", "\"1 500" + either + "written as 1500 with a space between it and the name, or a name ending in 1 followed by 500, to be parted with a colon, as in \"1: 500\""},
		{"VDD0 250 V", "250 V", "\"0 250" + either + "written in digits, with a point for decimals, nothing between groups of digits and no exponent, with a space"},
		{"VDD1 250 000 V", "250 V", "as in \"1: 250 000\", and then " + howToRewrite("250 000")},
	} {
		t.Run(tc.cell, func(t *testing.T) {
			r := citeRow(t, tc.cell, tc.cited)
			s := stepOfID(t, r, "e2")
			assert.Equal(t, NotChecked, s.Status)
			problems := strings.Join(problemTexts(s.Problems), "|")
			assert.Contains(t, problems, tc.advice)
			assert.NotContains(t, problems, "write \"1 250\" as 1250")
			assert.NotContains(t, problems, "write \"1 500\" as 1500")
			wantNoPass(t, r)
		})
	}
	// The cells the advice leads to.
	for cell, want := range map[string]float64{"VDD1: 250 V": 250, "VDD 1250 V": 1250} {
		read := readValues(cell)
		if assert.Len(t, read, 1, cell) {
			assert.Equal(t, want, read[0].Number, cell)
		}
	}
}

func TestANumberInTheOneFormMatchesBesideOneThatIsNot(t *testing.T) {
	for _, tc := range []struct{ name, cell, field string }{
		{"one cell", "min 4.5 V, max 5,5 V", "voltage: {value: 4.5 V, rating: Item}"},
		{"another row", "max 22,5 V", "voltage: {value: 4.5 V, rating: Other}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checkRecords(t, map[string]string{
				"part/" + testBufID + ".md": partRecord(testBufID, "Buffer",
					[3]string{"Item", tc.cell, ""}, [3]string{"Other", "min 4.5 V", ""}),
				"chain/" + testChainID + ".md": chainRecord(testChainID, "1 A", nil, testSupply,
					"{id: e2, title: Jack, role: load, part: "+testBufID+", "+tc.field+"}"),
			})
			s := stepOfID(t, r, "e2")
			assert.Equal(t, Pass, s.Status)
			assert.Empty(t, s.Problems)
			assert.Empty(t, s.Warnings)
			assert.Equal(t, Pass, r.Result)
		})
	}
}

func TestANumberThatNoChainCitesStopsNothing(t *testing.T) {
	r := citedChain(t, "1 A", nil, [][3]string{{"Item", "max 5 A", ""}, {"Other", "max 1,5 V", ""}},
		"current_rating: {value: 5 A, rating: Item}")
	assert.Equal(t, Pass, r.Result)
	assert.Empty(t, r.Problems)
	for _, s := range r.Steps {
		assert.Empty(t, s.Problems)
		assert.Empty(t, s.Warnings)
	}
}

func TestTheRestOfTheCheckRunsWhenACitedNumberCannotBeUsed(t *testing.T) {
	for _, tc := range []struct{ cell, cited string }{
		{"max 5,0 A", "5 A"},
		{"max 5 A", "3 A"},
		{"typ 5 A", "5 A"},
	} {
		t.Run(tc.cell+" as "+tc.cited, func(t *testing.T) {
			r := checkRecords(t, map[string]string{
				"part/" + testJackID + ".md": partRecord(testJackID, "DC jack", [3]string{"Item", tc.cell, ""}),
				"chain/" + testChainID + ".md": chainRecord(testChainID, "1 A", nil, testSupply,
					"{id: e2, title: Jack, role: series, part: "+testJackID+", drop: {value: 1 V, source: x}, current_rating: {value: "+tc.cited+", rating: Item}}",
					testLoad),
			})
			assert.Equal(t, NotChecked, stepOfID(t, r, "e2").Status)
			load := stepOfID(t, r, "e3")
			assert.NotNil(t, load.In)
			assert.Equal(t, Short, load.Status)
		})
	}
}

// voltageCell and currentCell check a load's voltage, or a series element's
// current rating, cited from a part whose one row has the cell.
func voltageCell(t *testing.T, cell, cited string) (Report, Step) {
	t.Helper()
	r := citeHeld(t, "-6 V", cited, [3]string{"Item", cell, ""})
	return r, stepOfID(t, r, "e2")
}

func currentCell(t *testing.T, cell, cited string) (Report, Step) {
	t.Helper()
	r := citeRating(t, "2 A", cell, cited)
	return r, stepOfID(t, r, "e2")
}

func TestTheEndOfANegativeRatingNearestZeroIsItsMinimum(t *testing.T) {
	cells := []string{
		"min -5.5 V, max -4.5 V",
		"min -4.5 V, max -5.5 V",
		"min -5.5 V, -5 V (typ), max -4.5 V",
		"max -4.5 V to -5.5 V",
		"min -5.5 V, max -4.5 V (at 25 °C)",
		"-4.5 V to -5.5 V at 25 °C",
		"VEE -4.5 V to -5.5 V",
	}
	for _, cell := range cells {
		t.Run(cell, func(t *testing.T) {
			r, s := voltageCell(t, cell, "-4.5 V")
			assert.Equal(t, Pass, r.Result, problemTexts(s.Problems))
			assert.Empty(t, s.Warnings)

			r, s = voltageCell(t, cell, "-5.5 V")
			assert.Equal(t, NotChecked, s.Status)
			wantNoPass(t, r)
			assert.Contains(t, problemTexts(s.Problems), "`voltage` of e2 (Jack) is -5.5 V, which is the maximum by size of the negative rating part_b1b1b1 gives in `Item`; the chain needs its minimum: cite the end nearest zero, or state the value with `source:` saying why")
		})
	}
}

func TestTheOtherEndOfANegativeRatingIsItsMaximum(t *testing.T) {
	cells := []string{"min -5 A, max -3 A", "min -3 A, max -5 A", "max -3 A to -5 A", "-3 A to -5 A", "-3 A to -5 A at 25 °C"}
	for _, cell := range cells {
		t.Run(cell, func(t *testing.T) {
			_, s := currentCell(t, cell, "-5 A")
			assert.Empty(t, s.Problems)
			assert.Empty(t, s.Warnings)

			_, s = currentCell(t, cell, "-3 A")
			assert.Equal(t, NotChecked, s.Status)
			assert.Contains(t, strings.Join(problemTexts(s.Problems), "\n"), "which is the minimum by size of the negative rating")
			assert.Contains(t, strings.Join(problemTexts(s.Problems), "\n"), "cite the end farthest from zero")
		})
	}
}

func TestANegativeVoltageWithNoSecondNegativeEndGetsAWarning(t *testing.T) {
	tests := []struct{ cell, cited string }{
		{"max -4.5 V", "-4.5 V"},
		{"min -4.5 V", "-4.5 V"},
		{"min -0.3 V, max 6 V", "-0.3 V"},
		{"-4.5 V", "-4.5 V"},
	}
	for _, tc := range tests {
		t.Run(tc.cell, func(t *testing.T) {
			r, s := voltageCell(t, tc.cell, tc.cited)
			assert.Equal(t, Pass, r.Result, problemTexts(s.Problems))
			if assert.Len(t, s.Warnings, 1) {
				assert.Contains(t, s.Warnings[0], "`voltage` of e2 (Jack) is "+tc.cited)
				assert.Contains(t, s.Warnings[0], "write both in the cell, as min and max")
				assert.Contains(t, s.Warnings[0], "`source:`")
			}
		})
	}
}

func TestWhatCountsAsASecondNegativeEnd(t *testing.T) {
	tests := []struct {
		cell string
		two  bool
	}{
		{"min -1 V, -1.9 V (typ), max -3 V", true},
		{"min -1 V to -3 V", true},
		{"min -1 V, max -3 V (at 25 °C)", true},
		{"max -4.5 V (-7 V for 1 ms)", false},
		{"max -4.5 V (min -7 V for 1 ms)", false},
		{"max -4.5 V, min -7 V for 1 ms", false},
		{"max -4.5 V, at min -7 V", false},
		{"min -5.5 V at 25 °C, max -4.5 V at 25 °C", false},
		{"max -4.5 V, max -5.5 V", false},
		{"max -4.5 V, min -5,5 V", false},
		{"max -4.5 V, min 0 V", false},
		{"-4.5 V to -5.5 V at 25 °C", true},
		{"min -4.5 V, max -5.5 V at 25 °C", false},
		{"-5.5 V, max -4.5 V", false},
		{"max -4.5 V [min -7 V for 1 ms]", false},
	}
	for _, tc := range tests {
		t.Run(tc.cell, func(t *testing.T) {
			read, _, _ := cellValues(tc.cell)
			two := false
			for _, v := range read {
				two = two || v.ends&(atNearest|atFarthest) != 0
			}
			assert.Equal(t, tc.two, two)
		})
	}

	t.Run("a drop with a min that is left out", func(t *testing.T) {
		for cell, warnings := range map[string]int{"max -3 V (min -5 V for 1 ms)": 1, "max -3 V, min -5,5 V": 1, "max -3 V": 0} {
			r := citedChain(t, "1 A", nil, [][3]string{{"Item", cell, ""}}, "drop: {value: -3 V, rating: Item}")
			s := stepOfID(t, r, "e2")
			assert.Empty(t, s.Problems, cell)
			assert.Len(t, s.Warnings, warnings, cell)
		}
	})
}

func TestWordsAfterTheSecondEndDoNotHideTheWrongEnd(t *testing.T) {
	refused := []struct {
		check       func(*testing.T, string, string) (Report, Step)
		cell, cited string
		says        string
	}{
		{voltageCell, "min -4.5 V, max -5.5 V at 25 °C", "-5.5 V", "which is the maximum by size of the negative rating"},
		{currentCell, "min -5 A, max -3 A at 25 °C", "-3 A", "which is the minimum by size of the negative rating"},
		{currentCell, "max -3 A, min -5 A for 1 ms", "-5 A", "labels minimum in"},
	}
	for _, tc := range refused {
		t.Run(tc.cell+" as "+tc.cited, func(t *testing.T) {
			r, s := tc.check(t, tc.cell, tc.cited)
			assert.Equal(t, NotChecked, s.Status)
			wantNoPass(t, r)
			assert.Contains(t, strings.Join(problemTexts(s.Problems), "\n"), tc.says)
		})
	}

	t.Run("the second end that may be the worst case keeps its warning", func(t *testing.T) {
		_, s := currentCell(t, "min -3 A, max -5 A for 1 ms", "-5 A")
		assert.Empty(t, s.Problems)
		assert.Len(t, s.Warnings, 1)
	})

	t.Run("the first end stays in doubt", func(t *testing.T) {
		r, s := voltageCell(t, "min -4.5 V, max -5.5 V at 25 °C", "-4.5 V")
		assert.Equal(t, Pass, r.Result, problemTexts(s.Problems))
		assert.Len(t, s.Warnings, 1)
	})
}

func TestTheCellThatIsSureOfANegativeNumberDecides(t *testing.T) {
	const bothEnds, loneMax, wrongEnd = "min -5.5 V, max -4.5 V", "max -4.5 V", "min -3 V, max -4.5 V"
	tests := []struct {
		name     string
		cells    []string
		warnings int
		status   Status
	}{
		{"the worst case in one cell, in doubt in another", []string{loneMax, bothEnds}, 0, Pass},
		{"the worst case in one cell, the wrong end in another", []string{wrongEnd, bothEnds}, 0, Pass},
		{"in doubt in one cell, the wrong end in another", []string{wrongEnd, loneMax}, 1, Pass},
		{"the wrong end in the only cell", []string{wrongEnd}, 0, NotChecked},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var rows [][3]string
			for _, cell := range tc.cells {
				rows = append(rows, [3]string{"Item", cell, ""})
			}
			s := stepOfID(t, citeHeld(t, "-6 V", "-4.5 V", rows...), "e2")
			assert.Equal(t, tc.status, s.Status, problemTexts(s.Problems))
			assert.Len(t, s.Warnings, tc.warnings)
		})
	}
}

func TestANegativeVoltageFromALabelledPlusOrMinusNumberGetsNoWarning(t *testing.T) {
	r, s := voltageCell(t, "min ±5 V, max ±18 V", "-5 V")
	assert.Equal(t, Pass, r.Result, problemTexts(s.Problems))
	assert.Empty(t, s.Warnings)
}

// mixedCell checks a chain at 10 mA whose series part has a rating row Item
// with the given cell, cited as a drop when the value is in volts and as a
// current rating otherwise.
func mixedCell(t *testing.T, cell, cited string) (Report, Step) {
	t.Helper()
	field := "current_rating"
	if strings.HasSuffix(cited, "V") {
		field = "drop"
	}
	r := citedChain(t, "10 mA", nil, [][3]string{{"Item", cell, ""}}, field+": {value: "+cited+", rating: Item}")
	return r, stepOfID(t, r, "e2")
}

// wantMixedWarning fails unless the chain passes with one warning, that the
// cited number from cell may not be the worst case.
func wantMixedWarning(t *testing.T, cell, cited string) {
	t.Helper()
	r, s := mixedCell(t, cell, cited)
	assert.Equal(t, Pass, r.Result, problemTexts(s.Problems))
	assert.Equal(t, 1, r.Warnings())
	if assert.Len(t, s.Warnings, 1) {
		assert.Contains(t, s.Warnings[0], "of e2 (Jack) is "+cited+",")
		assert.Contains(t, s.Warnings[0], "as `"+cell+"`")
		assert.Contains(t, s.Warnings[0], "may be the worst case")
		assert.Contains(t, s.Warnings[0], "`source:`")
		assert.Contains(t, s.Warnings[0], "a row of its own")
	}
}

func TestANumberThatMayNotBeTheWorstCaseGetsAWarning(t *testing.T) {
	tests := []struct{ cell, cited string }{
		{"unlabelled 50 mA", "50 mA"},
		{"min -20 mA, max 50 mA", "50 mA"},
		{"min -20 mV, max 50 mV", "50 mV"},
	}
	for _, tc := range tests {
		t.Run(tc.cell, func(t *testing.T) {
			r, s := mixedCell(t, tc.cell, tc.cited)
			assert.Equal(t, Pass, r.Result, problemTexts(s.Problems))
			assert.Equal(t, 1, r.Warnings())
			if assert.Len(t, s.Warnings, 1) {
				assert.Contains(t, s.Warnings[0], "of e2 (Jack) is "+tc.cited+",")
			}
		})
	}
}

func TestEitherEndOfACellWithMixedSignsGetsAWarning(t *testing.T) {
	warned := []struct{ cell, cited string }{
		{"min -20 mA, max 50 mA", "-20 mA"},
		{"min -20 mA, max 50 mA", "50 mA"},
		{"min -20 mV, max 50 mV", "-20 mV"},
		{"-20 mA to 50 mA", "-20 mA"},
		{"-20 mA to 50 mA", "50 mA"},
		{"max 50 mA, max -20 mA", "50 mA"},
		{"max 50 mA, max -20 mA", "-20 mA"},
		{"min -1,5 mA, max 50 mA", "50 mA"},
		{"min -20 mV, max 0 V", "0 V"},
		{"max 50 mA, sink -20 mA", "50 mA"},
	}
	for _, tc := range warned {
		t.Run(tc.cell+" as "+tc.cited, func(t *testing.T) {
			wantMixedWarning(t, tc.cell, tc.cited)
		})
	}

	quiet := []struct{ cell, cited string }{
		{"max 50 mA (measured at -20 mA)", "50 mA"},
		{"max ±25 mA", "25 mA"},
		{"max -13 A", "-13 A"},
		{"max 0.3 V at VGS -10 V", "0.3 V"},
		{"max 300 mV at VGS = -4.5 V", "300 mV"},
		{"max 50 mA, typ -20 mA", "50 mA"},
	}
	for _, tc := range quiet {
		t.Run(tc.cell, func(t *testing.T) {
			r, s := mixedCell(t, tc.cell, tc.cited)
			assert.Equal(t, Pass, r.Result, problemTexts(s.Problems))
			assert.Empty(t, s.Warnings)
		})
	}

	t.Run("a current above the end cited is short", func(t *testing.T) {
		_, s := mixedCell(t, "min -5 mA, max 50 mA", "-5 mA")
		assert.Equal(t, Short, s.Status)
	})

	t.Run("a typ stays refused", func(t *testing.T) {
		_, s := mixedCell(t, "min -20 mA, typ 30 mA, max 50 mA", "30 mA")
		assert.Equal(t, NotChecked, s.Status)
	})
}

func TestAWarningOfAnotherNegativeNumberSaysSo(t *testing.T) {
	tests := []struct {
		check       func(*testing.T, string, string) (Report, Step)
		cell, cited string
		rewrite     string
	}{
		{voltageCell, "input min -5.5 V, max -4.5 V", "-4.5 V", ""},
		{voltageCell, "max -4.5 V (-7 V for 1 ms)", "-4.5 V", ""},
		{voltageCell, "-4.5 V (-7 V for 1 ms)", "-4.5 V", ""},
		{voltageCell, "max -4.5 V, min -5,5 V", "-4.5 V", howToRewrite("5,5")},
		{voltageCell, "min -5.5 V at 25 \u00b0C, max -4.5 V at 25 \u00b0C", "-5.5 V", ""},
		{mixedCell, "min -3 V at 1 A, max -1 V at 1 A", "-1 V", ""},
		{mixedCell, "-3 V (min -5 V for 1 ms)", "-3 V", ""},
	}
	for _, tc := range tests {
		t.Run(tc.cell, func(t *testing.T) {
			_, s := tc.check(t, tc.cell, tc.cited)
			assert.Equal(t, Pass, s.Status, problemTexts(s.Problems))
			if assert.Len(t, s.Warnings, 1) {
				assert.Contains(t, s.Warnings[0], "of e2 (Jack) is "+tc.cited+",")
				assert.Contains(t, s.Warnings[0], "as `"+tc.cell+"`")
				assert.Contains(t, s.Warnings[0], "another negative number that isn't read as the rating's other end")
				assert.Contains(t, s.Warnings[0], "in the form `min -5.5 V, max -4.5 V`")
				assert.Contains(t, s.Warnings[0], "`source:`")
				assert.Contains(t, s.Warnings[0], tc.rewrite)
				assert.NotContains(t, s.Warnings[0], "no second negative end")
			}
		})
	}

	for _, cell := range []string{"max -4.5 V", "max -4.5 V, typ -5 V"} {
		t.Run(cell, func(t *testing.T) {
			_, s := voltageCell(t, cell, "-4.5 V")
			assert.Equal(t, []string{"`voltage` of e2 (Jack) is -4.5 V, which part_b1b1b1 gives in `Item` with no second negative end, so it may not be the rating's minimum by size, the end nearest zero: check the datasheet, and if it gives both ends, write both in the cell, as min and max (with `mason revise` if the part is sealed); otherwise state the value with `source:`"}, s.Warnings)
		})
	}
}

func TestTheAdviceOfAWarningClearsIt(t *testing.T) {
	tests := []struct {
		check       func(*testing.T, string, string) (Report, Step)
		cell, cited string
	}{
		{voltageCell, "min -5.5 V, max -4.5 V", "-4.5 V"},
		{voltageCell, "min -5.5 V, max -4.5 V (at 25 \u00b0C)", "-4.5 V"},
		{mixedCell, "min -3 V, max -1 V", "-3 V"},
		{mixedCell, "min -3 V, max -1 V (at 1 A)", "-3 V"},
	}
	for _, tc := range tests {
		t.Run(tc.cell, func(t *testing.T) {
			_, s := tc.check(t, tc.cell, tc.cited)
			assert.Equal(t, Pass, s.Status, problemTexts(s.Problems))
			assert.Empty(t, s.Warnings)
		})
	}
}

// citeInSeries checks a chain of a 12 V supply, 1 mA, a series part whose row
// Item reads cell and is cited by values, and a stated 4.5 V load.
func citeInSeries(t *testing.T, cell, values string) Report {
	t.Helper()
	return checkRecords(t, map[string]string{
		"part/" + testJackID + ".md": partRecord(testJackID, "Cable", [3]string{"Item", cell, ""}),
		"chain/" + testChainID + ".md": chainRecord(testChainID, "1 mA", nil, supplyOf("12 V"),
			"{id: e2, title: Cable, role: series, part: "+testJackID+", "+values+"}", loadOf("4.5 V")),
	})
}

func wantARate(t *testing.T, cell, values, per string) {
	t.Helper()
	r := citeInSeries(t, cell, values)
	s := stepOfID(t, r, "e2")
	assert.Equal(t, NotChecked, s.Status)
	wantNoPass(t, r)
	problems := strings.Join(problemTexts(s.Problems), "|")
	assert.Contains(t, problems, "`"+cell+"`, where ")
	assert.Contains(t, problems, "is a rate, per "+per+": work out the value")
	assert.NotContains(t, problems, "gives no value in")
}

func wantPlain(t *testing.T, cell, values string) {
	t.Helper()
	r := citeInSeries(t, cell, values)
	s := stepOfID(t, r, "e2")
	assert.Equal(t, Pass, r.Result)
	assert.Empty(t, s.Problems)
	assert.Empty(t, s.Warnings)
}

func TestARateDoesNotMatchThePlainValue(t *testing.T) {
	for _, tc := range []struct{ cell, values, per string }{
		{"max 13 mΩ/m", "resistance: {value: 13 mohm, rating: Item}", "m"},
		{"max 13 mΩ per metre", "resistance: {value: 13 mohm, rating: Item}", "metre"},
		{"max 20 mV/°C", "drop: {value: 20 mV, rating: Item}", "°C"},
		{"max 5 V/µs", "drop: {value: 5 V, rating: Item}", "µs"},
		{"max 13 mΩ/core/m", "resistance: {value: 13 mohm, rating: Item}", "m"},
		{"max 13 mΩ at 20 °C per metre", "resistance: {value: 13 mohm, rating: Item}", "metre"},
	} {
		t.Run(tc.cell, func(t *testing.T) { wantARate(t, tc.cell, tc.values, tc.per) })
	}
}

func TestThePlainValueStillMatches(t *testing.T) {
	wantPlain(t, "max 13 mΩ", "resistance: {value: 13 mohm, rating: Item}")
}

func TestAValuePerAmpVoltOrAreaDoesNotMatch(t *testing.T) {
	for _, tc := range []struct{ cell, values, per string }{
		{"max 10 mV/A", "drop: {value: 10 mV, rating: Item}", "A"},
		{"max 10 mA/V", "resistance: {value: 13 mohm, source: x}, current_rating: {value: 10 mA, rating: Item}", "V"},
		{"max 5 A/mm²", "resistance: {value: 13 mohm, source: x}, current_rating: {value: 5 A, rating: Item}", "mm²"},
		{"max 50 mV per 10 A", "drop: {value: 50 mV, rating: Item}", "10 A"},
	} {
		t.Run(tc.cell, func(t *testing.T) { wantARate(t, tc.cell, tc.values, tc.per) })
	}
}

func TestASlashOrPerThatMakesNoRateStillMatches(t *testing.T) {
	for _, tc := range []struct{ cell, values string }{
		{"max 25 mA/pin", "drop: {value: 0.1 V, source: x}, current_rating: {value: 25 mA, rating: Item}"},
		{"max 5 VAC/DC", "drop: {value: 5 V, rating: Item}"},
		{"max 5 VAC/VDC", "drop: {value: 5 V, rating: Item}"},
		{"max 5 A per UL 248", "drop: {value: 0.1 V, source: x}, current_rating: {value: 5 A, rating: Item}"},
		{"max 5 A/250 VAC", "drop: {value: 0.1 V, source: x}, current_rating: {value: 5 A, rating: Item}"},
		{"max 4.5 V/5.5 V", "drop: {value: 5.5 V, rating: Item}"},
	} {
		t.Run(tc.cell, func(t *testing.T) {
			r := citeInSeries(t, tc.cell, tc.values)
			assert.Empty(t, stepOfID(t, r, "e2").Problems)
			_, _, rates := cellValues(tc.cell)
			assert.Empty(t, rates)
		})
	}
}
