package registry

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// Decisions, questions and steps are sealed as types.yaml says.
func TestSealedKeysOfTheShippedTypes(t *testing.T) {
	if s := typ(t, "decision").Sealed; !slices.Contains(s.Status, "accepted") || typ(t, "decision").StatusFrom != nil {
		t.Errorf("decision: %+v", s)
	}
	if !typ(t, "question").Sealed.Settled {
		t.Error("a question is sealed once settled")
	}
	if st := typ(t, "step"); st.StatusFrom == nil || st.StatusFrom.Edge != "part_of" || !slices.Contains(st.Sealed.Status, "accepted") {
		t.Errorf("step: %+v", st.Sealed)
	}
}

// A sealed key with an unknown status or via edge is refused.
func TestCheckSealedRefusesABadKey(t *testing.T) {
	r := coreTypes(t)
	for _, c := range []struct {
		name string
		typ  string
		seal Sealed
		from string
		want string
	}{
		{"an unknown status", "decision", Sealed{Status: []string{"accepted", "done"}}, "", "sealed at `done`"},
		{"an unknown status through status_from", "step", Sealed{Status: []string{"held"}}, "part_of", "sealed at `held`"},
		{"an unknown status_from edge", "step", Sealed{Status: []string{"accepted"}}, "belongs_to", "status from `belongs_to`"},
		{"a status_from edge that holds a list", "step", Sealed{Status: []string{"accepted"}}, "follows", "is a list"},
	} {
		d := *typ(t, c.typ)
		d.Sealed, d.StatusFrom = c.seal, nil
		if c.from != "" {
			d.StatusFrom = &StatusFrom{Edge: c.from}
		}
		err := r.checkSealed(&d)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), c.typ) {
			t.Errorf("%s: got %v, want one naming %s and %q", c.name, err, c.typ, c.want)
		}
	}
	for _, name := range r.Names() {
		if err := r.checkSealed(r.Types[name]); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestEvidenceIsFixed(t *testing.T) {
	if !typ(t, "evidence").Fixed {
		t.Error("evidence never changes, so it is fixed")
	}
}

func TestCheckFixedRefusesWhatCannotKeepAFingerprint(t *testing.T) {
	d := *typ(t, "finding")
	if !d.Revisable {
		t.Fatal("the test needs a revisable type")
	}
	d.Fixed = true
	if err := d.checkFixed(); err == nil || !strings.Contains(err.Error(), "finding") || !strings.Contains(err.Error(), "revisable") {
		t.Errorf("fixed on a revisable type: %v", err)
	}

	d = *typ(t, "initiative")
	if d.Revisable || d.Schema.Properties["fp"] != nil {
		t.Fatal("the test needs a plain type without fp")
	}
	d.Fixed = true
	if err := d.checkFixed(); err == nil || !strings.Contains(err.Error(), "initiative") || !strings.Contains(err.Error(), "fp") {
		t.Errorf("fixed on a schema without fp: %v", err)
	}

	e := *typ(t, "evidence")
	if err := e.checkFixed(); err != nil {
		t.Errorf("evidence: %v", err)
	}
}

// Only a committing record can rest on another, so a propagating edge on any
// other layer is refused.
func TestCheckPropagationRefusesANonCommittingSource(t *testing.T) {
	r := coreTypes(t)
	for _, name := range r.Names() {
		if err := r.Types[name].checkPropagation(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	d := *typ(t, "belief")
	d.Layer = Knowing
	d.Edges = map[string]Edge{"relies_on": {To: []string{"belief"}, Propagates: true}}
	d.Subrecords = nil
	if err := d.checkPropagation(); err == nil || !strings.Contains(err.Error(), "relies_on edge of") {
		t.Errorf("got %v", err)
	}
	sub := *typ(t, "belief")
	sub.Edges = nil
	sub.Subrecords = map[string]*SubKind{"support": {Kind: Kind{Name: "support_link", Edges: map[string]Edge{"evidence": {Propagates: true}}}}}
	if err := sub.checkPropagation(); err == nil || !strings.Contains(err.Error(), "support_link") {
		t.Errorf("sub-record: got %v", err)
	}
}

// A requirement takes its status from a PRD, reads proposed with none, and
// reopens an accepted PRD; each part of status_from is checked.
func TestStatusFromChecks(t *testing.T) {
	r := coreTypes(t)
	req := typ(t, "requirement")
	if f := req.StatusFrom; f == nil || f.Edge != "part_of" || !slices.Equal(f.To, []string{"prd"}) || f.Otherwise != "proposed" ||
		f.Reopens == nil || !slices.Equal(f.Reopens.At, []string{"accepted"}) || f.Reopens.To != "proposed" {
		t.Errorf("requirement: %+v", f)
	}
	for _, c := range []struct {
		name string
		from StatusFrom
		want string
	}{
		{"an edge the type lacks", StatusFrom{Edge: "belongs_to", To: []string{"prd"}}, "no such edge"},
		{"a list with no to", StatusFrom{Edge: "part_of"}, "is a list"},
		{"a to the edge doesn't lead to", StatusFrom{Edge: "part_of", To: []string{"plan"}}, "doesn't lead to plan"},
		{"an otherwise the type lacks", StatusFrom{Edge: "part_of", To: []string{"prd"}, Otherwise: "done"}, "reads `done` otherwise"},
		{"a reopen status the holder lacks", StatusFrom{Edge: "part_of", To: []string{"prd"}, Reopens: &Reopen{At: []string{"done"}, To: "proposed"}}, "`done`"},
		{"a reopen with no to", StatusFrom{Edge: "part_of", To: []string{"prd"}, Reopens: &Reopen{At: []string{"accepted"}}}, "no `at` or no `to`"},
	} {
		d := *req
		f := c.from
		d.StatusFrom = &f
		err := r.checkSealed(&d)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "requirement") {
			t.Errorf("%s: got %v, want one naming requirement and %q", c.name, err, c.want)
		}
	}

	// A holder type with no status_set_field has nowhere for the trail.
	rr := &Registry{Types: maps.Clone(r.Types)} // the parsed core is shared
	prd := *rr.Types["prd"]
	prd.StatusSetField = ""
	rr.Types["prd"] = &prd
	if err := rr.checkSealed(rr.Types["requirement"]); err == nil || !strings.Contains(err.Error(), "no status_set_field") {
		t.Errorf("holder with no status_set_field: %v", err)
	}
}

// A type takes its lock from the type that reopens it, and a second type that
// reopens it differently is an error.
func TestSetLocked(t *testing.T) {
	r := &Registry{Types: maps.Clone(coreTypes(t).Types)} // the parsed core is shared
	prd := *r.Types["prd"]
	prd.Locked = nil
	r.Types["prd"] = &prd
	if err := r.setLocked(r.Types["requirement"]); err != nil || prd.Locked == nil || prd.Locked.To != "proposed" {
		t.Fatalf("locked %+v, %v", prd.Locked, err)
	}
	other := *r.Types["requirement"]
	from := *other.StatusFrom
	from.Reopens = &Reopen{At: []string{"accepted"}, To: "leaning"}
	other.StatusFrom = &from
	if err := r.setLocked(&other); err == nil || !strings.Contains(err.Error(), "reopens it differently") {
		t.Errorf("got %v", err)
	}
}
