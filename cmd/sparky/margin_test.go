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
