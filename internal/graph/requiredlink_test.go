package graph

import (
	"testing"

	"github.com/andycondon/loremason/internal/registry"
)

func TestNodeRequiredLinkMet(t *testing.T) {
	rule := registry.RequiresLink{Edge: "implements", ScopeHas: "prd"}
	const ini = "ini_a1a1a1"
	base := []string{
		file(ini, "slug: alpha", "status: active", "purpose: P."),
		file("prd_b1b1b1", "status: accepted", "part_of: "+ini),
		file("prd_b2b2b2", "status: superseded", "part_of: "+ini),
		file("req_c1c1c1", "statement: In force.", "status: accepted", "part_of: [prd_b1b1b1]"),
		file("req_c2c2c2", "statement: Superseded.", "status: superseded", "part_of: [prd_b1b1b1]"),
		file("req_c3c3c3", "statement: Rejected.", "status: rejected", "part_of: [prd_b1b1b1]"),
		file("req_c4c4c4", "statement: On the initiative.", "status: proposed", "part_of: ["+ini+"]"),
		file("req_c5c5c5", "statement: Under a superseded PRD.", "status: proposed", "part_of: [prd_b2b2b2]"),
		file("req_c6c6c6", "statement: Deprecated.", "status: deprecated", "part_of: [prd_b1b1b1]"),
	}
	for _, c := range []struct {
		name       string
		implements string
		want       bool
	}{
		{"no link", "[]", false},
		{"in force under a PRD in force", "[req_c1c1c1]", true},
		{"only superseded", "[req_c2c2c2]", false},
		{"only rejected", "[req_c3c3c3]", false},
		{"only deprecated", "[req_c6c6c6]", false},
		{"only on the initiative", "[req_c4c4c4]", false},
		{"only under a superseded PRD", "[req_c5c5c5]", false},
		{"superseded, then in force", "[req_c2c2c2, req_c1c1c1]", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := load(t, append(base, file("task_t1t1t1", "status: accepted", "part_of: "+ini, "progress: todo", "implements: "+c.implements))...)
			if got := g.Node("task_t1t1t1").RequiredLinkMet(rule); got != c.want {
				t.Errorf("RequiredLinkMet = %v, want %v", got, c.want)
			}
		})
	}
}
