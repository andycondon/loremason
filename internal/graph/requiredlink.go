package graph

import "github.com/andycondon/loremason/internal/registry"

// RequiredLinkMet reports whether one of n's links by rule.Edge leads to
// a record in force that is part_of, directly, a record in force of type
// rule.ScopeHas: for a task, a requirement in force under a PRD in force. A
// link to nothing, to a sub-record, to a record out of force, or to one under
// no such record counts as nothing. It is the one definition of a
// requires_link link that counts (for a task, "implements a requirement"),
// which validate's requires_link warning and mason where's stage both read.
func (n *Node) RequiredLinkMet(rule registry.RequiresLink) bool {
	for _, e := range n.Links(rule.Edge) {
		t := e.Target
		if t == nil || t.IsSubrecord() || !t.InForce() {
			continue
		}
		for _, s := range t.Scopes() {
			if !s.IsSubrecord() && s.Kind.Name == rule.ScopeHas && s.InForce() {
				return true
			}
		}
	}
	return false
}
