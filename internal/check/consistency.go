package check

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/words"
)

// offsetAtEnd matches a UTC designator or a numeric offset at the end of a
// time, once its spaces are removed.
var offsetAtEnd = regexp.MustCompile(`([zZ]|[+-]\d\d:\d\d)$`)

// Rules about records that agree with themselves and each other: a belief's
// status against its support, and the constraints an edge declares in
// schema/types.yaml (within, target_status, one_in_force), and a list of
// sub-records that allows at most one entry with a status (at_most_one). All
// are warnings.
// The design is in docs/context-graph/01-model.md, sections 3.2 and 4.

// disputedBelief warns about a belief still in force that has a support
// link that disputes it. The rule is for beliefs and is written here, not
// in types.yaml, because it reads a belief's own fields.
func (c *checker) disputedBelief(f *graph.File) {
	n := f.Node
	if !n.HasSupport() || f.Misplaced() || !n.InForce() {
		return
	}
	for _, link := range n.SupportLinks(graph.Disputes) {
		c.ds.Warnf(f.At(link.Fields.KeyLine(graph.DirectionField)), "the belief is %s, but %s disputes it; a rebut means the belief is incorrect: set its status, or remove the link", statusOf(n), link.ID)
	}
}

// atMostOne warns about a list of sub-records that has two or more entries
// with a status its kind allows only one of, such as two selected candidates.
// The statuses share one count: at most one entry has any of them. Only
// entries with an id are counted, since the graph holds no others (an entry
// with no id is already an error). The warning is at the second entry's
// status line.
func (c *checker) atMostOne(f *graph.File) {
	if f.Misplaced() {
		return
	}
	for _, list := range slices.Sorted(maps.Keys(f.Type.Subrecords)) {
		only := f.Type.Subrecords[list].AtMostOne
		var held []*graph.Node
		for _, e := range f.Node.Entries(list) {
			if slices.Contains(only, e.Status()) {
				held = append(held, e)
			}
		}
		if len(held) < 2 {
			continue
		}
		var locals []string
		for _, e := range held {
			locals = append(locals, e.Local)
		}
		second := held[1]
		c.ds.Warnf(f.At(second.Fields.KeyLine(second.Kind.StatusName())), "`%s` has %d entries with status %s (%s); keep at most one", list, len(held), words.OrList(only), strings.Join(locals, ", "))
	}
}

// timeNoOffset warns about an observed_at that has a time but no offset. Such
// a time is read as UTC, which is surprising for a hand-written local time.
// A date alone is midnight UTC on purpose, so it doesn't warn.
func (c *checker) timeNoOffset(f *graph.File) {
	n := f.Node
	if f.Misplaced() || n.Fields.KeyLine("observed_at") == 0 {
		return
	}
	s := strings.TrimSpace(n.Fields.Text("observed_at"))
	if _, ok := registry.ParseTime(s); !ok || len(s) <= len("2006-01-02") {
		return
	}
	if offsetAtEnd.MatchString(strings.Join(strings.Fields(s[len("2006-01-02"):]), "")) {
		return
	}
	c.ds.Warnf(f.At(n.Fields.KeyLine("observed_at")), "`observed_at` has a time but no offset, so it is read as UTC; add the offset, such as `2026-11-28T13:19-06:00`, or `Z` if it is UTC")
}

// constraints checks the per-link constraints of an edge: within and
// target_status.
func (c *checker) constraints(e *graph.Edge) {
	t := e.Target
	if t == nil || !e.Def.Allows(t.Kind) {
		return // target has already reported it
	}
	if e.Def.Within != "" && t.Parent != nil {
		parent := t.Parent
		if !c.linksTo(e.From, e.Def.Within, parent) {
			c.ds.Warnf(e.At.Pos, "`%s` points at `%s`, a sub-record of %s, but %s has no `%s` link to %s", e.At.Field, e.To, parent.ID, e.From.ID, e.Def.Within, parent.ID)
		}
	}
	// The target's status matters once the source is in force and sealed by
	// its own status, such as an accepted decision; a draft may point ahead.
	if len(e.Def.TargetStatus) > 0 && e.From.InForce() && e.From.SealedByStatus() && !slices.Contains(e.Def.TargetStatus, t.HeldStatus().Status) {
		c.ds.Warnf(e.At.Pos, "`%s` points at %s, which is %s; it should be %s", e.At.Field, t.ID, statusOf(t), words.OrList(e.Def.TargetStatus))
	}
}

// linksTo reports whether a record has a link by an edge to a node.
func (c *checker) linksTo(from *graph.Node, edge string, to *graph.Node) bool {
	for _, o := range from.Links(edge) {
		if o.Target == to {
			return true
		}
	}
	return false
}

// statusOf is the status a node's record reads as (graph.Node.HeldStatus)
// for a message, or "of no status".
func statusOf(n *graph.Node) string {
	if s := n.HeldStatus().Status; s != "" {
		return s
	}
	return "of no status"
}

// oneInForce warns when more than one record in force has a link by an edge
// marked one_in_force to the same target. For an edge that settles its
// target, the link must also settle it (an accepted decision answering a
// question, not a proposed one). The second and later links are the ones
// reported.
func (c *checker) oneInForce() {
	type key struct {
		edge string
		to   *graph.Node
	}
	first := map[key]*graph.Edge{}
	for _, e := range c.g.Edges {
		if !e.Def.OneInForce || e.Target == nil || !e.Def.Allows(e.Target.Kind) || !e.From.InForce() {
			continue
		}
		if len(e.Def.Settles) > 0 && !e.Settles() {
			continue
		}
		k := key{e.Name, e.Target}
		earlier := first[k]
		switch {
		case earlier == nil:
			first[k] = e
		case earlier.From != e.From:
			c.ds.Warnf(e.At.Pos, "`%s` points at %s, which %s already has a `%s` link to; only one record in force should (%s is %s, %s is %s)", e.At.Field, e.Target.ID, earlier.From.ID, e.Name, earlier.From.ID, statusOf(earlier.From), e.From.ID, statusOf(e.From))
		}
	}
}
