package margin

import (
	"slices"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/packs/sparky/sparkytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testPosID    = "chain_p1p1p1"
	testNegID    = "chain_n1n1n1"
	testOtherBuf = "part_b2b2b2"

	// testTotal is the amplifier's total as its row gives it.
	testTotal = "total: {value: 10 V, rating: Supply voltage, condition: variant A}"
)

// ---- Records ----

func railSupply(v string) string {
	return "{id: e1, title: Rail, role: supply, voltage: {value: " + v + ", source: bench}}"
}

func railDrop(id, v string) string {
	return "{id: " + id + ", title: Cable, role: series, drop: {value: " + v + ", source: bench}}"
}

// amp is a load of the amplifier with the fields given.
func amp(id string, fields ...string) string {
	return "{id: " + id + ", title: Amplifier, role: load, part: " + testBufID + ", " + strings.Join(fields, ", ") + "}"
}

func linkTo(id string) string { return "other_rail: " + id }

func volt(v string) string { return "voltage: {value: " + v + ", source: bench}" }

func totalOf(v string) string { return "total: {value: " + v + ", source: bench}" }

// rail is the elements of a chain with a supply, a 0.5 V drop and e3, the
// amplifier, with the fields given.
func rail(supply string, fields ...string) []string {
	return []string{railSupply(supply), railDrop("e2", "0.5 V"), amp("e3", fields...)}
}

// rails is the positive and negative chains on one amplifier.
func rails(positive, negative []string) map[string]string {
	return map[string]string{
		"part/" + testBufID + ".md": partRecord(testBufID, "Amplifier", [3]string{"Supply voltage", "10 to 36 V", "variant A"}),
		"part/" + testOtherBuf + ".md": partRecord(testOtherBuf, "Other amplifier",
			[3]string{"Supply voltage", "10 to 36 V", "variant A"}),
		"chain/" + testPosID + ".md": chainRecord(testPosID, "20 mA", []string{"variant A"}, positive...),
		"chain/" + testNegID + ".md": chainRecord(testNegID, "20 mA", []string{"variant A"}, negative...),
	}
}

// goodPositive and goodNegative are the elements of two chains that pass
// together.
func goodPositive() []string { return rail("12 V", testTotal, linkTo(testNegID)) }
func goodNegative() []string { return rail("-12 V", testTotal, linkTo(testPosID)) }

// checkRail checks the chain id among records.
func checkRail(t *testing.T, records map[string]string, id string) Report {
	t.Helper()
	_, g := loadChain(t, records)
	c, err := Find(g, id, nil)
	require.NoError(t, err)
	return Check(c)
}

// wantReasons asserts that the step id is not checked and that one of its
// problems holds all of each set of wants.
func wantReasons(t *testing.T, r Report, id string, wants ...[]string) {
	t.Helper()
	s := stepOfID(t, r, id)
	assert.Equal(t, NotChecked, s.Status)
	assert.Nil(t, s.Total)
	assert.Nil(t, s.TotalMargin)
	wantNoPass(t, r)
	for _, want := range wants {
		found := false
		for _, text := range problemTexts(s.Problems) {
			all := true
			for _, w := range want {
				all = all && strings.Contains(text, w)
			}
			found = found || all
		}
		assert.True(t, found, "no problem holds %q; problems are %q", want, problemTexts(s.Problems))
	}
}

// ---- The total ----

func TestATotalIsWhatReachesThePartOnBothRails(t *testing.T) {
	for _, tc := range []struct {
		name, positive, negative, drop, total, margin string
		status                                        Status
	}{
		{"spare", "12 V", "-12 V", "0.5 V", "23 V", "13 V", Pass},
		{"equal", "5.5 V", "-5.5 V", "0.5 V", "10 V", "0 V", Pass},
		{"short", "5 V", "-5 V", "0.3 V", "9.4 V", "-600 mV", Short},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chain := func(supply, other string) []string {
				return []string{railSupply(supply), railDrop("e2", tc.drop), amp("e3", testTotal, linkTo(other))}
			}
			records := rails(chain(tc.positive, testNegID), chain(tc.negative, testPosID))
			for _, id := range []string{testPosID, testNegID} {
				r := checkRail(t, records, id)
				s := stepOfID(t, r, "e3")
				assert.Equal(t, tc.status, s.Status, id)
				assert.Equal(t, tc.status, r.Result, id)
				assert.Equal(t, tc.total, str(s.Total), id)
				assert.Equal(t, tc.margin, str(s.TotalMargin), id)
				assert.Equal(t, "Supply voltage, "+testBufID, s.TotalHow, id)
				assert.Nil(t, s.Margin, id)
				if tc.status == Short {
					wantProblem(t, s.Problems, "e3 (Amplifier): 9.4 V in total reaches it, below the 10 V it needs in total, short by 600 mV")
				}
			}
		})
	}
}

func TestALoadGivesItsVoltageTheTotalOrBoth(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fields []string
		status Status
	}{
		{"voltage only", []string{volt("4 V"), linkTo(testNegID)}, Pass},
		{"voltage only, no link", []string{volt("4 V")}, Pass},
		{"total only", []string{testTotal, linkTo(testNegID)}, Pass},
		{"both", []string{volt("4 V"), testTotal, linkTo(testNegID)}, Pass},
		{"both, short on its own rail", []string{volt("11.8 V"), testTotal, linkTo(testNegID)}, Short},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checkRail(t, rails(rail("12 V", tc.fields...), goodNegative()), testPosID)
			assert.Equal(t, tc.status, stepOfID(t, r, "e3").Status)
			assert.Equal(t, tc.status, r.Result)
		})
	}
	t.Run("neither", func(t *testing.T) {
		r := checkRail(t, rails(rail("12 V", linkTo(testNegID)), goodNegative()), testPosID)
		s := stepOfID(t, r, "e3")
		assert.Equal(t, NotChecked, s.Status)
		wantProblem(t, s.Problems, "e3 (Amplifier) needs `voltage` or `total`")
		wantNoPass(t, r)
	})
}

func TestATotalIsCitedLikeAnyOtherValue(t *testing.T) {
	for _, tc := range []struct{ name, total, want string }{
		{"the row's maximum", "total: {value: 36 V, rating: Supply voltage, condition: variant A}", "36 V"},
		{"zero", totalOf("0 V"), "it must be above zero"},
		{"below zero", totalOf("-10 V"), "it must be above zero"},
		{"wrong unit", totalOf("10 A"), "not in V"},
		{"no rating or source", "total: {value: 10 V}", "needs exactly one of `rating` or `source`"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checkRail(t, rails(rail("12 V", tc.total, linkTo(testNegID)), goodNegative()), testPosID)
			s := stepOfID(t, r, "e3")
			assert.Equal(t, NotChecked, s.Status)
			assert.Contains(t, strings.Join(problemTexts(s.Problems), "; "), tc.want)
			wantNoPass(t, r)
		})
	}
}

func TestATotalNeedsALinkToTheOtherRail(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fields []string
	}{
		{"total only", []string{testTotal}},
		{"with a voltage", []string{volt("4 V"), testTotal}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checkRail(t, rails(rail("12 V", tc.fields...), goodNegative()), testPosID)
			wantReasons(t, r, "e3", []string{"the total needs a link to the other rail's chain"})
		})
	}
}

func TestTheOtherRailKeepsATotalFromBeingChecked(t *testing.T) {
	back := linkTo(testPosID)
	for _, tc := range []struct {
		name     string
		negative []string
		wants    []string
	}{
		{"no link back", rail("-12 V", testTotal), []string{"its load doesn't link back"}},
		{"another part",
			[]string{railSupply("-12 V"), "{id: e2, title: Amplifier, role: load, part: " + testOtherBuf + ", " + testTotal + ", " + back + "}"},
			[]string{"has no load of the same part"}},
		{"same sign", rail("12 V", testTotal, back), []string{"the same sign"}},
		{"short on its own rail", rail("-12 V", volt("-11.8 V"), testTotal, back), []string{"doesn't pass", "it is short"}},
		{"a series element with no drop",
			[]string{railSupply("-12 V"), "{id: e2, title: Cable, role: series}", amp("e3", testTotal, back)},
			[]string{"doesn't pass", "it is not checked"}},
		{"no total", rail("-12 V", volt("-4 V"), back), []string{"gives no total that can be used"}},
		{"a total that can't be used", rail("-12 V", totalOf("0 V"), back), []string{"gives no total that can be used"}},
		{"a total on a series element",
			[]string{railSupply("-12 V"), "{id: e2, title: Cable, role: series, drop: {value: 0.5 V, source: bench}, " + testTotal + "}", amp("e3", testTotal, back)},
			[]string{"doesn't pass"}},
		{"a link on a supply",
			[]string{"{id: e1, title: Rail, role: supply, voltage: {value: -12 V, source: bench}, " + back + "}", amp("e3", testTotal, back)},
			[]string{"doesn't pass"}},
		{"a load with neither value",
			[]string{railSupply("-12 V"), amp("e3", testTotal, back), amp("e4")},
			[]string{"doesn't pass"}},
		{"a supply with no voltage",
			[]string{"{id: e1, title: Rail, role: supply}", amp("e3", testTotal, back)},
			[]string{"doesn't pass", "it is not checked"}},
		{"it can't be read", []string{"{id: e1, title: Rail, role: regulator}"}, []string{"can't be read"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			records := rails(goodPositive(), tc.negative)
			w, g := loadChain(t, records)
			res, err := check.Run(w.Root, sparkytest.Registry(t), nil)
			require.NoError(t, err)
			c, err := Find(g, testPosID, res.Broken())
			require.NoError(t, err)
			wantReasons(t, Check(c), "e3", append([]string{testNegID}, tc.wants...))
		})
	}
}

func TestTwoDifferentTotalsLeaveBothChainsNotChecked(t *testing.T) {
	records := rails(goodPositive(), rail("-12 V", totalOf("8 V"), linkTo(testPosID)))
	for _, side := range [][2]string{{testPosID, testNegID}, {testNegID, testPosID}} {
		asked, other := side[0], side[1]
		t.Run(asked, func(t *testing.T) {
			wantReasons(t, checkRail(t, records, asked), "e3", []string{other, "the two loads give different totals"})
		})
	}
	t.Run("the same total in another prefix", func(t *testing.T) {
		r := checkRail(t, rails(goodPositive(), rail("-12 V", totalOf("10000 mV"), linkTo(testPosID))), testPosID)
		assert.Equal(t, Pass, r.Result)
	})
}

// ---- Two loads that link back ----

func TestTheSmallestOfTwoLoadsThatLinkBackCounts(t *testing.T) {
	// The negative rail reaches 5.5 V at e3 and 4.5 V at e5, past a second drop.
	negative := []string{railSupply("-6 V"), railDrop("e2", "0.5 V"), amp("e3", testTotal, linkTo(testPosID)),
		railDrop("e4", "1 V"), amp("e5", testTotal, linkTo(testPosID))}
	r := checkRail(t, rails(rail("5.5 V", testTotal, linkTo(testNegID)), negative), testPosID)
	s := stepOfID(t, r, "e3")
	assert.Equal(t, "9.5 V", str(s.Total))
	assert.Equal(t, Short, s.Status)
}

func TestTwoLoadsThatLinkBackMustGiveTheSameTotal(t *testing.T) {
	for _, tc := range []struct{ name, first, second string }{
		{"the different one second", "10 V", "8 V"},
		{"the different one first", "8 V", "10 V"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			negative := []string{railSupply("-12 V"), amp("e2", totalOf(tc.first), linkTo(testPosID)),
				amp("e3", totalOf(tc.second), linkTo(testPosID))}
			r := checkRail(t, rails(goodPositive(), negative), testPosID)
			wantReasons(t, r, "e3", []string{testNegID, "different totals"})
		})
	}
}

func TestASamePartLoadWithNoLinkKeepsATotalFromBeingChecked(t *testing.T) {
	positive := func() []string {
		return []string{railSupply("6 V"), amp("e2", testTotal, linkTo(testNegID)), railDrop("e3", "1 V"),
			amp("e4", testTotal, linkTo(testNegID))}
	}
	// The negative rail reaches 12 V at e2 and 3 V at e4.
	negative := func(last ...string) []string {
		return []string{railSupply("-12 V"), amp("e2", testTotal, linkTo(testPosID)), railDrop("e3", "9 V"),
			amp("e4", append([]string{testTotal}, last...)...)}
	}
	t.Run("no link", func(t *testing.T) {
		r := checkRail(t, rails(positive(), negative()), testPosID)
		for _, id := range []string{"e2", "e4"} {
			wantReasons(t, r, id, []string{testNegID, "with no `other_rail`", "e4 (Amplifier)"})
		}
	})
	t.Run("with the link", func(t *testing.T) {
		r := checkRail(t, rails(positive(), negative(linkTo(testPosID))), testPosID)
		s := stepOfID(t, r, "e4")
		assert.Equal(t, "8 V", str(s.Total))
		assert.Equal(t, Short, s.Status)
	})
}

func TestASamePartLoadThatLinksToAThirdChainIsLeftOut(t *testing.T) {
	const third = "chain_t1t1t1"
	negative := []string{railSupply("-12 V"), amp("e2", testTotal, linkTo(testPosID)), amp("e3", testTotal, linkTo(third))}
	records := rails(goodPositive(), negative)
	records["chain/"+third+".md"] = chainRecord(third, "20 mA", []string{"variant A"}, goodPositive()...)
	r := checkRail(t, records, testPosID)
	assert.Equal(t, Pass, r.Result)
	assert.Equal(t, "23.5 V", str(stepOfID(t, r, "e3").Total))
}

// ---- A missing value ----

func TestATotalNeedsAPart(t *testing.T) {
	noPart := "{id: e3, title: Amplifier, role: load, " + totalOf("10 V") + ", " + linkTo(testNegID) + "}"
	positive := []string{railSupply("12 V"), railDrop("e2", "0.5 V"), noPart}
	r := checkRail(t, rails(positive, goodNegative()), testPosID)
	wantReasons(t, r, "e3", []string{"the total needs a `part`"})
}

func TestALoadWithNoPartOnTheOtherRailIsLeftOut(t *testing.T) {
	negative := append(goodNegative(), "{id: e4, title: Lamp, role: load, "+volt("-4 V")+"}")
	r := checkRail(t, rails(goodPositive(), negative), testPosID)
	assert.Equal(t, Pass, r.Result)
	assert.Equal(t, "23 V", str(stepOfID(t, r, "e3").Total))
}

// ---- The wrong role ----

func TestATotalOrALinkOnTheWrongRoleIsAProblem(t *testing.T) {
	for _, tc := range []struct{ name, element, want string }{
		{"total on a series element", "{id: e2, title: Cable, role: series, drop: {value: 0.5 V, source: bench}, " + testTotal + "}",
			"e2 (Cable) is a series, which takes no `total`"},
		{"link on a series element", "{id: e2, title: Cable, role: series, drop: {value: 0.5 V, source: bench}, " + linkTo(testNegID) + "}",
			"e2 (Cable) is a series, which takes no `other_rail`"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			positive := []string{railSupply("12 V"), tc.element, amp("e3", testTotal, linkTo(testNegID))}
			r := checkRail(t, rails(positive, goodNegative()), testPosID)
			wantProblem(t, stepOfID(t, r, "e2").Problems, tc.want)
			wantNoPass(t, r)
		})
	}
}

// ---- A cell that also gives limits for each rail ----

// The reasons a total is refused for, and what a report says to do about it.
const (
	whyPlusMinus   = "a `±` number is a limit for each rail"
	whyTwoMinimums = "the cell gives more than one minimum"
	whatToDo       = "give the total and each rail's limits rows of their own in the part record"
)

// citedFrom is rails on two good chains whose loads give the fields, with the
// amplifier's part holding the Item Supply voltage as cell at variant A, and
// the other rows.
func citedFrom(cell string, rows [][3]string, fields ...string) map[string]string {
	records := rails(
		rail("12 V", append(slices.Clone(fields), linkTo(testNegID))...),
		rail("-12 V", append(slices.Clone(fields), linkTo(testPosID))...))
	all := append([][3]string{{"Supply voltage", cell, "variant A"}}, rows...)
	records["part/"+testBufID+".md"] = partRecord(testBufID, "Amplifier", all...)
	return records
}

// citedTotal is the field that cites v from the Item Supply voltage.
func citedTotal(v string) string {
	return "total: {value: " + v + ", rating: Supply voltage, condition: variant A}"
}

// wantTotalRefused asserts that on both chains the total cited as v from cell
// is refused for why.
func wantTotalRefused(t *testing.T, cell, v, why string) {
	t.Helper()
	records := citedFrom(cell, nil, citedTotal(v))
	for _, id := range []string{testPosID, testNegID} {
		wantReasons(t, checkRail(t, records, id), "e3", []string{"`total` of e3 (Amplifier) is " + v, testBufID, "`Supply voltage`", "`" + cell + "`", why, whatToDo})
	}
}

// wantTotalAccepted asserts that both chains pass, with no problem, when the
// total is cited as v from cell.
func wantTotalAccepted(t *testing.T, cell, v string) {
	t.Helper()
	records := citedFrom(cell, nil, citedTotal(v))
	for _, id := range []string{testPosID, testNegID} {
		r := checkRail(t, records, id)
		assert.Equal(t, Pass, r.Result, id)
		assert.Empty(t, stepOfID(t, r, "e3").Problems, id)
	}
}

func TestATotalFromACellWithLimitsForEachRailIsRefused(t *testing.T) {
	for _, tc := range []struct{ cell, cited, why string }{
		{"±5 V to ±18 V", "5 V", whyPlusMinus},
		{"min ±5 V, max ±18 V", "5 V", whyPlusMinus},
		{"10 V to 36 V, or ±5 V to ±18 V", "5 V", whyPlusMinus},
		{"10 V to 36 V, or ±5 V to ±18 V", "10 V", whyTwoMinimums},
		{"min 10 V, max 36 V, min 5 V", "10 V", whyTwoMinimums},
		{"±(5 V to 18 V)", "5 V", whyPlusMinus},
		{"± (5 V to 18 V)", "5 V", whyPlusMinus},
		{"±[5 V to 18 V]", "5 V", whyPlusMinus},
		{"±min 5 V, max 18 V", "5 V", whyPlusMinus},
		{"5 V to 18 V (±)", "5 V", whyPlusMinus},
	} {
		t.Run(tc.cell+" cited "+tc.cited, func(t *testing.T) {
			wantTotalRefused(t, tc.cell, tc.cited, tc.why)
		})
	}
}

func TestARangeThatIsOnePlainTotalIsAccepted(t *testing.T) {
	wantTotalAccepted(t, "10 V to 36 V", "10 V")
}

func TestEveryWayOfWritingPlusOrMinusRefusesATotal(t *testing.T) {
	for _, sign := range []string{"±", "∓", "+-", "+/-", "-/+"} {
		t.Run(sign, func(t *testing.T) {
			wantTotalRefused(t, "min "+sign+"5 V, max "+sign+"18 V", "5 V", whyPlusMinus)
			wantTotalRefused(t, "min 10 V, max 36 V, min "+sign+"5 V", "10 V", whyTwoMinimums)
			wantTotalRefused(t, sign+"(5 V to 18 V)", "5 V", whyPlusMinus)
		})
	}
}

func TestWhatCountsAsASecondMinimumForATotal(t *testing.T) {
	t.Run("an unlabelled ± number", func(t *testing.T) {
		wantTotalRefused(t, "10 V to 36 V, or ±5 to ±18 V", "10 V", whyTwoMinimums)
	})
	t.Run("the other end of a ± range", func(t *testing.T) {
		wantTotalRefused(t, "±5 V to ±18 V", "18 V", whyPlusMinus)
	})
	for name, cell := range map[string]string{
		"a ± maximum":               "min 10 V, max 36 V, max ±18 V",
		"a minimum in another unit": "min 10 V, max 36 V at min 2 mA",
		"the same minimum twice":    "min 10 V, max 36 V, min 10 V",
		"a ± number with no unit":   "min 10 V, max 36 V, ±5 %",
	} {
		t.Run(name, func(t *testing.T) {
			wantTotalAccepted(t, cell, "10 V")
		})
	}
}

func TestAVoltageFromACellWithLimitsForEachRailIsNotRefused(t *testing.T) {
	voltage := func(v string) string {
		return "voltage: {value: " + v + ", rating: Rail voltage, condition: variant A}"
	}
	rows := [][3]string{{"Rail voltage", "min ±5 V, max ±18 V", "variant A"}}
	records := citedFrom("min 10 V, max 36 V", rows, citedTotal("10 V"), voltage("5 V"))
	records["chain/"+testNegID+".md"] = chainRecord(testNegID, "20 mA", []string{"variant A"},
		rail("-12 V", citedTotal("10 V"), voltage("-5 V"), linkTo(testPosID))...)
	for _, id := range []string{testPosID, testNegID} {
		r := checkRail(t, records, id)
		assert.Equal(t, Pass, r.Result, id)
		assert.Empty(t, stepOfID(t, r, "e3").Problems, id)
	}
}

func TestATotalFromACellWithAnUnreadVoltageIsRefused(t *testing.T) {
	for _, tc := range []struct{ cell, v, number string }{
		{"min 10 V, max 36 V, min 5,5 V", "10 V", "5,5"},
		{"10 V to 36 V, or ±5,5 V", "10 V", "5,5"},
		{"min 10 V, 5,5 V", "10 V", "5,5"},
	} {
		t.Run(tc.cell, func(t *testing.T) {
			records := citedFrom(tc.cell, nil, citedTotal(tc.v))
			for _, id := range []string{testPosID, testNegID} {
				wantReasons(t, checkRail(t, records, id), "e3", []string{"`total` of e3 (Amplifier) is " + tc.v, testBufID, "`Supply voltage`", "`" + tc.cell + "`",
					"may be a second minimum or a rail's limit", howToRewrite(tc.number), "in the part record"})
			}
		})
	}
	t.Run("a name and three digits", func(t *testing.T) {
		records := citedFrom("min 10 V, VDD1 250 V", nil, citedTotal("10 V"))
		for _, id := range []string{testPosID, testNegID} {
			wantReasons(t, checkRail(t, records, id), "e3", []string{"may be a second minimum or a rail's limit",
				"\"1 250\" is either one number, to be written as 1250", "or a name ending in 1 followed by 250"})
		}
	})
	t.Run("an unsettled minimum", func(t *testing.T) {
		records := citedFrom("min 10 V, min 1.250? V (unsettled)", nil, citedTotal("10 V"))
		for _, id := range []string{testPosID, testNegID} {
			wantReasons(t, checkRail(t, records, id), "e3", []string{"may be a second minimum or a rail's limit",
				"\"1.250?\" is unsettled", "in the part record"})
			for _, text := range problemTexts(stepOfID(t, checkRail(t, records, id), "e3").Problems) {
				assert.NotContains(t, text, "1250")
			}
		}
	})
	// An unread voltage labelled a maximum hides no limit.
	wantTotalAccepted(t, "min 10 V, max 36,0 V", "10 V")
}

// ---- Warnings ----

// eachRail is the positive and negative chains of goodPositive and goodNegative
// with each load's own rail voltage too, so that neither has a warning.
func eachRail() (positive, negative []string) {
	return rail("12 V", volt("4 V"), testTotal, linkTo(testNegID)),
		rail("-12 V", volt("-4 V"), testTotal, linkTo(testPosID))
}

// The warnings a total adds to e3.
const (
	warnOnlyTotal = "e3 (Amplifier) gives only `total`, so nothing checked each rail's own limit: if the part has one, give it as the load's `voltage`"
	warnNegative  = "e3 (Amplifier): the other rail's chain, " + testNegID + ", has warnings, and this total rests on its numbers: look at them with `sparky margin " + testNegID + "`"
	warnPositive  = "e3 (Amplifier): the other rail's chain, " + testPosID + ", has warnings, and this total rests on its numbers: look at them with `sparky margin " + testPosID + "`"
)

// wantWarnings asserts the result and that the warnings, all on e3, are want.
func wantWarnings(t *testing.T, r Report, result Status, want ...string) {
	t.Helper()
	assert.Equal(t, result, r.Result)
	assert.Equal(t, len(want), r.Warnings())
	assert.Equal(t, want, stepOfID(t, r, "e3").Warnings)
}

func TestATotalWarnsOfNothingWhenEachRailIsCheckedToo(t *testing.T) {
	r := checkRail(t, rails(eachRail()), testPosID)
	assert.Equal(t, Pass, r.Result)
	assert.Zero(t, r.Warnings())
}

func TestALoadThatGivesOnlyATotalCarriesAWarning(t *testing.T) {
	_, negative := eachRail()
	records := rails(goodPositive(), negative)
	wantWarnings(t, checkRail(t, records, testPosID), Pass, warnOnlyTotal)
	wantWarnings(t, checkRail(t, records, testNegID), Pass, warnPositive)
}

func TestTheOtherChainsWarningsShowAsOne(t *testing.T) {
	// The other amplifier's part holds the rail's numbers in rows with no label.
	const (
		supply = "{id: e1, title: Rail, role: supply, part: " + testOtherBuf + ", voltage: {value: -12 V, rating: Rail voltage}}"
		drop   = "{id: e2, title: Cable, role: series, part: " + testOtherBuf + ", drop: {value: 0.5 V, rating: Cable drop}}"
	)
	unlabelledRecords := func(positive, negative []string) map[string]string {
		records := rails(positive, negative)
		records["part/"+testBufID+".md"] = partRecord(testBufID, "Amplifier",
			[3]string{"Supply voltage", "10 to 36 V", "variant A"}, [3]string{"Total", "10 V", ""})
		records["part/"+testOtherBuf+".md"] = partRecord(testOtherBuf, "Other amplifier",
			[3]string{"Rail voltage", "-12 V", ""}, [3]string{"Cable drop", "0.5 V", ""})
		return records
	}
	positive, negative := eachRail()
	load := negative[2]
	for _, tc := range []struct {
		name     string
		negative []string
		warnings int // on the negative chain's numbers
	}{
		{"one", []string{supply, negative[1], load}, 1},
		{"two", []string{supply, drop, load}, 2},
		{"its total", rail("-12 V", volt("-4 V"), "total: {value: 10 V, rating: Total}", linkTo(testPosID)), 1},
		{"its load gives only the total", goodNegative(), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			records := unlabelledRecords(positive, tc.negative)
			assert.Equal(t, tc.warnings, checkRail(t, records, testNegID).Warnings())
			wantWarnings(t, checkRail(t, records, testPosID), Pass, warnNegative)
		})
	}
	t.Run("two loads that link there", func(t *testing.T) {
		two := append(slices.Clone(positive), amp("e4", volt("4 V"), testTotal, linkTo(testNegID)))
		r := checkRail(t, unlabelledRecords(two, []string{supply, drop, load}), testPosID)
		wantWarnings(t, r, Pass, warnNegative)
	})
	t.Run("a load with a link and no total", func(t *testing.T) {
		noTotal := rail("12 V", volt("4 V"), linkTo(testNegID))
		r := checkRail(t, unlabelledRecords(noTotal, []string{supply, drop, load}), testPosID)
		assert.Equal(t, Pass, r.Result)
		assert.Zero(t, r.Warnings())
	})
	t.Run("a total that isn't checked", func(t *testing.T) {
		other := []string{supply, negative[1], amp("e3", volt("-4 V"), totalOf("8 V"), linkTo(testPosID))}
		wantWarnings(t, checkRail(t, unlabelledRecords(positive, other), testPosID), NotChecked, warnNegative)
	})
}

func TestARateIsNoSecondMinimumForATotal(t *testing.T) {
	for _, cell := range []string{"min 10 V, max 5 V/µs", "min 10 V, min 5 V/µs"} {
		t.Run(cell, func(t *testing.T) { wantTotalAccepted(t, cell, "10 V") })
	}
}
