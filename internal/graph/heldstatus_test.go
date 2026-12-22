package graph

import (
	"testing"

	"github.com/andycondon/loremason/internal/registry"
)

// ---- HeldStatus ----

// A requirement in force reads as its PRD's status, and a step as its plan's.
func TestHeldStatusFollowsTheSource(t *testing.T) {
	g := load(t,
		file("prd_a1a1a1", "status: accepted"),
		file("prd_b2b2b2", "status: proposed"),
		file("req_a1a1a1", "statement: A", "part_of: [prd_a1a1a1]"),
		file("req_b2b2b2", "statement: B", "part_of: [prd_b2b2b2]"),
		file("plan_k2x8wd", "status: accepted"),
		file("step_2c7rq1", "part_of: plan_k2x8wd"),
	)
	for _, c := range []struct{ id, status, holder string }{
		{"req_a1a1a1", "accepted", "prd_a1a1a1"},
		{"req_b2b2b2", "proposed", "prd_b2b2b2"},
		{"step_2c7rq1", "accepted", "plan_k2x8wd"},
	} {
		h := g.Node(c.id).HeldStatus()
		if h.Status != c.status || h.Holder == nil || h.Holder.ID != c.holder || !h.Inherited() || h.Own != "" {
			t.Errorf("%s: %+v, want %s from %s", c.id, h, c.status, c.holder)
		}
	}
	if !g.Node("req_a1a1a1").SealedByStatus() || g.Node("req_b2b2b2").SealedByStatus() {
		t.Error("a requirement is sealed by its PRD's status")
	}
	if got := g.Node("req_a1a1a1").stateSeals(); len(got) != 1 || got[0].String() != "its prd prd_a1a1a1 is accepted" {
		t.Errorf("seals = %v", sealStrings(got))
	}
}

// A requirement under a PRD out of force reads as that PRD's status, and is
// out of force with it.
func TestHeldStatusOfASourceOutOfForce(t *testing.T) {
	for _, status := range []string{"rejected", "superseded"} {
		t.Run(status, func(t *testing.T) {
			g := load(t,
				file("prd_a1a1a1", "status: "+status),
				file("req_a1a1a1", "statement: A", "part_of: [prd_a1a1a1]"),
			)
			n := g.Node("req_a1a1a1")
			if h := n.HeldStatus(); h.Status != status || n.InForce() {
				t.Errorf("held %+v, in force %v", h, n.InForce())
			}
		})
	}
}

// A stored status in force is overridden by the source's; a closed one
// stands.
func TestHeldStatusOverridesAStoredInForceStatus(t *testing.T) {
	g := load(t,
		file("prd_a1a1a1", "status: proposed"),
		file("req_a1a1a1", "statement: A", "status: accepted", "part_of: [prd_a1a1a1]"),
		file("req_b2b2b2", "statement: B", "status: rejected", "part_of: [prd_a1a1a1]"),
	)
	if h := g.Node("req_a1a1a1").HeldStatus(); h.Status != "proposed" || h.Own != "accepted" || !h.Inherited() || !h.StoredInForce() {
		t.Errorf("stored accepted: %+v", h)
	}
	n := g.Node("req_b2b2b2")
	if h := n.HeldStatus(); h.Status != "rejected" || h.Inherited() || h.StoredInForce() || n.InForce() {
		t.Errorf("stored rejected: %+v, in force %v", h, n.InForce())
	}
}

// With no record to take it from, a requirement reads its type's otherwise:
// proposed, whatever it stores in force.
func TestHeldStatusOtherwise(t *testing.T) {
	g := load(t,
		file("ini_a1a1a1", "slug: search", "status: active"),
		file("req_a1a1a1", "statement: A", "part_of: [ini_a1a1a1]"),
		file("req_b2b2b2", "statement: B", "status: accepted", "part_of: [ini_a1a1a1]"),
		file("req_c3c3c3", "statement: C", "status: proposed", "part_of: [ini_a1a1a1]"),
	)
	for _, id := range []string{"req_a1a1a1", "req_b2b2b2", "req_c3c3c3"} {
		h := g.Node(id).HeldStatus()
		if h.Status != "proposed" || h.Holder != nil || !h.Otherwise() || h.Inherited() {
			t.Errorf("%s: %+v", id, h)
		}
	}
}

// StatusSources lists each record of a holder type the edge leads to, and
// Reopens gives the holder only while its status is one the type reopens.
func TestStatusSourcesAndReopens(t *testing.T) {
	g := load(t,
		file("ini_a1a1a1", "slug: search", "status: active"),
		file("prd_a1a1a1", "status: accepted"),
		file("prd_b2b2b2", "status: proposed"),
		file("req_a1a1a1", "statement: A", "part_of: [ini_a1a1a1, prd_a1a1a1]"),
		file("req_b2b2b2", "statement: B", "part_of: [prd_b2b2b2]"),
		file("req_c3c3c3", "statement: C", "part_of: [prd_a1a1a1, prd_b2b2b2]"),
		file("req_d4d4d4", "statement: D", "status: rejected", "part_of: [prd_a1a1a1]"),
	)
	if got := ids(g.Node("req_c3c3c3").StatusSources()); len(got) != 2 || got[0] != "prd_a1a1a1" || got[1] != "prd_b2b2b2" {
		t.Errorf("sources = %v", got)
	}
	if got := ids(g.Node("req_a1a1a1").StatusSources()); len(got) != 1 || got[0] != "prd_a1a1a1" {
		t.Errorf("the initiative isn't a holder: %v", got)
	}
	if h := g.Node("req_a1a1a1").Reopens(); h == nil || h.ID != "prd_a1a1a1" {
		t.Errorf("Reopens = %v, want the accepted PRD", h)
	}
	if h := g.Node("req_b2b2b2").Reopens(); h != nil {
		t.Errorf("a proposed PRD isn't reopened: %v", h)
	}
	if h := g.Node("prd_a1a1a1").Reopens(); h == nil || h.ID != "prd_a1a1a1" {
		t.Errorf("Reopens = %v, want the accepted PRD itself", h)
	}
	if h := g.Node("prd_b2b2b2").Reopens(); h != nil {
		t.Errorf("a proposed PRD isn't locked: %v", h)
	}
	if h := g.Node("req_d4d4d4").Reopens(); h != nil {
		t.Errorf("a rejected requirement holds its own status: %v", h)
	}
}

// Which edge, which holder types and which otherwise status come from the
// type, not from names in Go.
func TestStatusFromComesFromTheType(t *testing.T) {
	g := load(t,
		file("plan_k2x8wd", "status: accepted"),
		file("step_2c7rq1", "part_of: plan_k2x8wd"),
		file("step_8v0ynf", "follows: step_2c7rq1"),
	)
	other := *g.Node("step_8v0ynf").Type()
	other.StatusFrom = &registry.StatusFrom{Edge: "follows", To: []string{"step"}, Otherwise: "accepted"}
	g.Node("step_8v0ynf").File.Type = &other
	if h := g.Node("step_8v0ynf").HeldStatus(); h.Status != "accepted" || h.Holder == nil || h.Holder.ID != "plan_k2x8wd" {
		t.Errorf("through follows: %+v", h)
	}
	other.StatusFrom = &registry.StatusFrom{Edge: "follows", To: []string{"plan"}}
	if h := g.Node("step_8v0ynf").HeldStatus(); h.Holder == nil || h.Holder.ID != "step_8v0ynf" {
		t.Errorf("no holder of a To type: %+v", h)
	}
}
