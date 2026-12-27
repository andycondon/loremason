package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMarginGolden holds what sparky margin prints, case by case.
func TestMarginGolden(t *testing.T) {
	chainFile := "chain/" + chainID + ".md"
	change := func(old, new string) func(t *testing.T) map[string]string {
		return func(t *testing.T) map[string]string {
			recs := marginRecords("5.5 V")
			if !strings.Contains(recs[chainFile], old) {
				t.Fatalf("chain lacks %q", old)
			}
			recs[chainFile] = strings.Replace(recs[chainFile], old, new, 1)
			return recs
		}
	}
	cases := []struct {
		name  string
		files func(t *testing.T) map[string]string
		args  []string
	}{
		{name: "not-checked", files: change("current: 4 A", "current: ''"), args: []string{"margin", chainID}},
		{name: "total", files: opAmpRails("12 V", "-12 V", "0.5 V", "4 V", "-4 V", true), args: []string{"margin", chainID}},
		{name: "total-only", files: opAmpRails("5 V", "-5 V", "0.3 V", "", "", true), args: []string{"margin", chainID}},
		{name: "total-not-checked", files: opAmpRails("12 V", "-12 V", "0.5 V", "4 V", "-4 V", false), args: []string{"margin", chainID}},
	}
	pkgDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t, c.files(t))
			var sb strings.Builder
			goldenRun(t, &sb, c.args...)
			got := normalise(w, sb.String())
			path := filepath.Join(pkgDir, "testdata", "margin", c.name+".txt")
			if *update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("%s differs from %s; run with -update to rewrite it\n--- got\n%s\n--- want\n%s", c.name, path, got, want)
			}
		})
	}
}

// opAmpRails has a positive chain, chainID, and a negative one, each from a
// supply through a cable to the same op-amp, whose load gives the total and
// links to the other chain. A load voltage of "" leaves its own voltage out;
// linkBack false leaves the negative chain's load without its link.
func opAmpRails(positive, negative, drop, positiveLoad, negativeLoad string, linkBack bool) func(t *testing.T) map[string]string {
	const otherID = "chain_n1n1n1"
	chain := func(id, title, supply, load, other string) string {
		fields := "part: " + jackID + ", total: {value: 10 V, rating: Supply voltage}"
		if load != "" {
			fields += ", voltage: {value: " + load + ", source: datasheet}"
		}
		if other != "" {
			fields += ", other_rail: " + other
		}
		return "---\nid: " + id + "\ntitle: " + title + "\ncurrent: 20 mA\naccepts: []\npart_of: []\nelements:\n" +
			"  - {id: e1, title: Rail, role: supply, voltage: {value: " + supply + ", source: bench measurement}}\n" +
			"  - {id: e2, title: Cable, role: series, drop: {value: " + drop + ", source: bench measurement}}\n" +
			"  - {id: e3, title: Op-amp, role: load, " + fields + "}\n" +
			"created: 2026-11-22\n---\n\nA chain.\n"
	}
	return func(*testing.T) map[string]string {
		back := ""
		if linkBack {
			back = chainID
		}
		return map[string]string{
			"part/" + jackID + ".md": strings.Replace(heldPart, "%s", "art_aaaaaa", 1) +
				"\n## Ratings\n\n| Item | Value | Condition | Page | Read from |\n| --- | --- | --- | --- | --- |\n" +
				"| Supply voltage | min 10 V, max 36 V |  | 1 | text |\n",
			"artifact/art_aaaaaa.md":   fileArtifact("art_aaaaaa", "datasheets/a.pdf", strings.Repeat("0", 64)),
			"chain/" + chainID + ".md": chain(chainID, "Positive rail", positive, positiveLoad, otherID),
			"chain/" + otherID + ".md": chain(otherID, "Negative rail", negative, negativeLoad, back),
		}
	}
}
