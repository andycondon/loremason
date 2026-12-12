package check

import (
	"github.com/andycondon/loremason/internal/graph"
)

// list reports a record in force whose type declares a list
// (registry.ListSpec) and whose body doesn't hold it as the records give it
// now: no list at all, a hand-kept section of the list's heading, or a list
// that differs, at its first line that differs. `mason sync` repairs each,
// so none keeps sync from the file. What sync can't repair is an error of
// its own: a change it would make to a sealed revision (which needs `mason
// revise` first), a marker left without its pair, and a body ending in
// fenced code. Records that are misplaced, unreadable, out of force or
// still the bare template aren't checked, nor is a list while a record that
// may belong in it can't be read.
func (c *checker) list(f *graph.File) {
	n := f.Node
	if f.Misplaced() || f.Record == nil || !n.InForce() || n.Unwritten() || c.g.MembersUnread(n) {
		return
	}
	lb, ok := n.BodyWithList()
	if !ok {
		return
	}
	m, _ := n.MemberList()
	heading := n.Type().List.Heading
	at := f.At(f.Record.BodyLine)
	switch lb.How {
	case graph.ListAppended:
		c.ds.Fixablef(at, "has no %s; run `mason sync`", m.What())
	case graph.ListReplacedSection:
		c.ds.Fixablef(at, "has a hand-kept %s section in place of its %s; run `mason sync`", heading, m.What())
	case graph.ListLeftSealed:
		if lb.Would == graph.ListReplacedSection {
			c.ds.Contentf(at, "has a hand-kept %s section in place of its %s; run `mason revise --non-breaking %s`, then `mason sync`", heading, m.What(), n.ID)
		} else {
			c.ds.Contentf(at, "writing its %s would change revision %d, which is sealed; run `mason revise --non-breaking %s`, then `mason sync`", m.What(), n.Current().Rev, n.ID)
		}
	case graph.ListBroken:
		if lb.MissingEnd {
			c.ds.Contentf(f.At(lb.Line), "the %s has lost its end marker, so sync can't tell where it ends; put the end marker back (or undo the edit), then run `mason sync`", m.What())
		} else {
			c.ds.Contentf(f.At(lb.Line), "the %s has lost its start marker, so sync can't tell where it starts; put the start marker back (or undo the edit), then run `mason sync`", m.What())
		}
	case graph.ListInOpenFence:
		c.ds.Contentf(at, "has no %s, and its body ends inside fenced code, where one added at the end would read as code; close the fence, then run `mason sync`", m.What())
	case graph.ListRewritten:
		if line, got, want, ok := n.ListDifference(); ok {
			c.ds.Fixablef(f.At(line), "the %s is out of date: this line reads `%s`, and should read `%s`; run `mason sync`", m.What(), got, want)
		}
	}
}

// listLostMarker reports whether n's body holds one marker of its list
// without the other (graph.ListBroken).
func listLostMarker(n *graph.Node) bool {
	lb, ok := n.BodyWithList()
	return ok && lb.How == graph.ListBroken
}
