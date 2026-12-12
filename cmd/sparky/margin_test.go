package main

import (
	"strings"
	"testing"
)

// These tests only prove the command is wired to the check and its printing.
// The numbers are proved in package margin.

const (
	chainID = "chain_c1c1c1"
	jackID  = "part_a1b2c3"
)

// marginRecords has a chain from a supply of the given voltage through a jack
// contact and a cable to a load. The jack's datasheet is a file artifact whose
// file is never written: the check reads records only.
func marginRecords(supply string) map[string]string {
	jack := strings.Replace(heldPart, "%s", "art_aaaaaa", 1) +
		"\n## Ratings\n\n| Item | Value | Condition | Page | Read from |\n| --- | --- | --- | --- | --- |\n" +
		"| Contact resistance | 30 milliohm max |  | 1 | text |\n"
	chain := "---\nid: " + chainID + "\ntitle: 5 V rail\ncurrent: 4 A\naccepts: []\npart_of: []\nelements:\n" +
		"  - {id: e1, title: Wall adapter, role: supply, voltage: {value: " + supply + ", source: bench measurement}, current_rating: {value: 5 A, source: label}}\n" +
		"  - {id: e2, title: Jack, role: series, part: " + jackID + ", resistance: {value: 30 mohm, rating: Contact resistance}}\n" +
		"  - {id: e3, title: Cable, role: series, drop: {value: 0.11 V, source: 16 AWG}}\n" +
		"  - {id: e4, title: Buffer, role: load, voltage: {value: 4.5 V, source: datasheet}}\n" +
		"created: 2026-11-22\n---\n\nA chain.\n"
	return map[string]string{
		"part/" + jackID + ".md":   jack,
		"artifact/art_aaaaaa.md":   fileArtifact("art_aaaaaa", "datasheets/a.pdf", strings.Repeat("0", 64)),
		"chain/" + chainID + ".md": chain,
	}
}

func TestMarginPasses(t *testing.T) {
	newWorkspace(t, marginRecords("5.5 V"))
	code, out, errOut := sparky("margin", chainID)
	want := "chain_c1c1c1  chain  -  5 V rail\n" +
		"current  4 A\n\n" +
		"  e1  supply  Wall adapter  5.5 V  stated: bench measurement  current 4 A of 5 A\n" +
		"  e2  series  Jack          drop 120 mV (30 mohm × 4 A; Contact resistance, part_a1b2c3)  leaves 5.38 V  current 4 A\n" +
		"  e3  series  Cable         drop 110 mV (stated: 16 AWG)  leaves 5.27 V  current 4 A\n" +
		"  e4  load    Buffer        5.27 V reaches it  needs 4.5 V (stated: datasheet)  margin 770 mV  current 4 A\n" +
		"\nresult: pass\n"
	if code != 0 || out != want || errOut != "" {
		t.Errorf("exit %d, stdout:\n%s\nwant:\n%s\nstderr %q", code, out, want, errOut)
	}
}

func TestMarginShort(t *testing.T) {
	newWorkspace(t, marginRecords("4.7 V"))
	code, out, _ := sparky("margin", chainID)
	for _, want := range []string{
		"  e4  load    Buffer        4.47 V reaches it  needs 4.5 V (stated: datasheet)  margin -30 mV  current 4 A\n",
		"      SHORT: 4.47 V reaches it, below its 4.5 V minimum, short by 30 mV\n",
		"\nresult: short at e4 (Buffer)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if code != 1 {
		t.Errorf("exit %d", code)
	}
}

func TestMarginUnknownName(t *testing.T) {
	newWorkspace(t, marginRecords("5.5 V"))
	code, out, errOut := sparky("margin", "chain_zzzzzz")
	if code != 1 || out != "" || !strings.Contains(errOut, "chain_zzzzzz") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestMarginNotChecked(t *testing.T) {
	recs := marginRecords("5.5 V")
	recs["chain/"+chainID+".md"] = strings.Replace(recs["chain/"+chainID+".md"], "current: 4 A", "current: ''", 1)
	newWorkspace(t, recs)
	code, out, _ := sparky("margin", chainID)
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	for _, want := range []string{"\ncurrent  ?\n", "\nNOT CHECKED: ", "\n      NOT CHECKED: ", "\nresult: not checked: "} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
}

func TestMarginShortAndNotChecked(t *testing.T) {
	recs := marginRecords("5.5 V")
	// e1's voltage cites a row but e1 has no part, and its rating is under the chain's current.
	c := strings.Replace(recs["chain/"+chainID+".md"], "voltage: {value: 5.5 V, source: bench measurement}, current_rating: {value: 5 A,", "voltage: {value: 5.5 V, rating: Output}, current_rating: {value: 3 A,", 1)
	recs["chain/"+chainID+".md"] = c
	newWorkspace(t, recs)
	code, out, _ := sparky("margin", chainID)
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	for _, want := range []string{"      SHORT: ", "      NOT CHECKED: ", "\nresult: not checked: e1 (Wall adapter)\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
}

func TestMarginWarnsOfAnUnlabelledNumber(t *testing.T) {
	recs := marginRecords("5.5 V")
	recs["part/"+jackID+".md"] = strings.Replace(recs["part/"+jackID+".md"], "30 milliohm max", "30 milliohm", 1)
	newWorkspace(t, recs)
	code, out, _ := sparky("margin", chainID)
	for _, want := range []string{
		"  e2  series  Jack          drop 120 mV (30 mohm × 4 A; Contact resistance, part_a1b2c3)  leaves 5.38 V  current 4 A\n" +
			"      WARNING: `resistance` of e2 (Jack) is 30 mohm, which part_a1b2c3 gives in `Contact resistance` with no min, typ or max; the chain needs its maximum: if the datasheet labels it max, add `max` to the cell (with `mason revise` if the part is sealed); otherwise state the value with `source:`\n",
		"\nresult: pass, with 1 warning\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if code != 0 {
		t.Errorf("exit %d", code)
	}
}

func TestMarginRefusesATypicalNumber(t *testing.T) {
	recs := marginRecords("5.5 V")
	recs["part/"+jackID+".md"] = strings.Replace(recs["part/"+jackID+".md"], "30 milliohm max", "30 milliohm typ", 1)
	newWorkspace(t, recs)
	code, out, _ := sparky("margin", chainID)
	for _, want := range []string{
		"      NOT CHECKED: `resistance` of e2 (Jack) is 30 mohm, which part_a1b2c3 labels typical in `Contact resistance`; the chain needs its maximum: cite the cell's maximum, or state the value with `source:` saying why\n",
		"\nresult: not checked: e2 (Jack), e4 (Buffer)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if code != 1 {
		t.Errorf("exit %d", code)
	}
}
