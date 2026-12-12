package index

import (
	"testing"
)

// heldRecords is an initiative with an accepted PRD and a proposed one, a
// requirement under each, and one filed on the initiative that stores
// accepted.
func heldRecords(acceptedPRD string) map[string]string {
	return map[string]string{
		"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
		"prd/prd_a1a1a1.md":          record("prd_a1a1a1", "Search", "status: "+acceptedPRD, "part_of: "+iniA),
		"requirement/req_a1a1a1.md":  record("req_a1a1a1", "Results in a second", "statement: Results in a second", "part_of: [prd_a1a1a1]"),
		"requirement/req_b2b2b2.md":  record("req_b2b2b2", "Ranks by date", "statement: Ranks by date", "status: accepted", "part_of: ["+iniA+"]"),
	}
}

// The status column is the status a record holds: a requirement's PRD's, or
// proposed with no PRD; show names where it comes from.
func TestStatusColumnIsTheHeldStatus(t *testing.T) {
	for _, prd := range []string{"accepted", "proposed"} {
		w := newWS(t, heldRecords(prd))
		x := open(t, w)
		d, err := x.Show("req_a1a1a1")
		if err != nil {
			t.Fatal(err)
		}
		if d.Status != prd || d.StatusFrom != "prd_a1a1a1" {
			t.Errorf("prd %s: status %q from %q", prd, d.Status, d.StatusFrom)
		}
		d, err = x.Show("req_b2b2b2")
		if err != nil {
			t.Fatal(err)
		}
		if d.Status != "proposed" || d.StatusFrom != "" {
			t.Errorf("no prd: status %q from %q", d.Status, d.StatusFrom)
		}
		if d, err := x.Show("prd_a1a1a1"); err != nil || d.StatusFrom != "" {
			t.Errorf("a prd holds its own status: %+v, %v", d, err)
		}
	}
}

// mason find lists a requirement with the status it holds.
func TestFindListsTheHeldStatus(t *testing.T) {
	w := newWS(t, heldRecords("proposed"))
	got, err := open(t, w).Find("second")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "req_a1a1a1" || got[0].Status != "proposed" {
		t.Errorf("Find = %+v", got)
	}
}

// The drafting warning's AnyAccepted counts a requirement as accepted only
// when its PRD is, whatever the requirement stores.
func TestSpecAnyAcceptedFollowsThePRD(t *testing.T) {
	for _, c := range []struct {
		prd  string
		want bool
	}{{"accepted", true}, {"proposed", false}} {
		files := heldRecords(c.prd)
		files["requirement/req_a1a1a1.md"] = record("req_a1a1a1", "Results in a second", "statement: Results in a second", "status: accepted", "part_of: [prd_a1a1a1]")
		w := newWS(t, files)
		sp, err := open(t, w).Spec(iniA)
		if err != nil {
			t.Fatal(err)
		}
		if got := sp.AnyAccepted(); got != c.want {
			t.Errorf("prd %s: AnyAccepted = %v, want %v", c.prd, got, c.want)
		}
	}
}
