package graph

import "testing"

// A task pinned to revision 1 of a belief that is now at revision 2 with a new
// claim: the change carries both claims and the one revision between.
func TestChangeOfAMovedTarget(t *testing.T) {
	g := load(t,
		file("bel_7k3m9q", "claim: a new claim", "revisions:", "  - rev: 1", "    claim: an old claim", "  - {rev: 2, change: breaking}"),
		file("task_9w4hzd", "relies_on:", "  - {to: bel_7k3m9q, rev: 1, fp: \"fp1:000000000000\"}"),
	)
	ch := edge(t, g, "task_9w4hzd", "relies_on").Change()
	if !ch.Concerns.Has(Stale) {
		t.Errorf("Concerns = %v, want stale", ch.Concerns)
	}
	if ch.From != 1 || ch.To != 2 {
		t.Errorf("From, To = %d, %d, want 1, 2", ch.From, ch.To)
	}
	if got := ch.Before["claim"].Plain(); got != "an old claim" {
		t.Errorf("Before claim = %v, want an old claim", got)
	}
	if got := ch.After["claim"].Plain(); got != "a new claim" {
		t.Errorf("After claim = %v, want a new claim", got)
	}
	if len(ch.Between) != 1 || ch.Between[0].Rev != 2 {
		t.Errorf("Between = %+v, want revision 2", ch.Between)
	}
	if ch.Commit != "" || ch.DoubtedBy != nil {
		t.Errorf("Commit %q, DoubtedBy %v, want neither", ch.Commit, ch.DoubtedBy)
	}
}

// A doubted belief whose pin is current: the change names the undermining
// evidence, and there's nothing before, since nothing has moved.
func TestChangeOfADoubtedLinkWithCurrentPin(t *testing.T) {
	belief := []string{
		ev("ev_e1e1e1", "2026-11-22T10:00:00Z"),
		ev("ev_e2e2e2", "2026-11-23T10:00:00Z", "undermines: [ev_e1e1e1]"),
		file("bel_b1b1b1", "status: held", "support: [{id: s1, evidence: ev_e1e1e1, direction: supports}]"),
	}
	fp := load(t, belief...).Node("bel_b1b1b1").Fingerprint().String()
	g := load(t, append(belief,
		file("dec_d1d1d1", "status: accepted", "relies_on: [{to: bel_b1b1b1, rev: 1, fp: \""+fp+"\"}]"),
	)...)
	ch := edge(t, g, "dec_d1d1d1", "relies_on").Change()
	if !ch.Concerns.Has(Doubted) || ch.Concerns.Has(Stale) {
		t.Errorf("Concerns = %v, want doubted only", ch.Concerns)
	}
	if ch.From != 1 || ch.To != 1 {
		t.Errorf("From, To = %d, %d, want 1, 1", ch.From, ch.To)
	}
	if ch.Before != nil || ch.Between != nil || ch.Commit != "" {
		t.Errorf("Before %v, Between %v, Commit %q, want none", ch.Before, ch.Between, ch.Commit)
	}
	if len(ch.DoubtedBy) != 1 || ch.DoubtedBy[0].ID != "ev_e2e2e2" {
		t.Errorf("DoubtedBy = %v, want ev_e2e2e2", ch.DoubtedBy)
	}
}
