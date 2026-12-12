package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/words"
)

// outdatedLinks warns about a record in force whose type declares an
// outdated_links rule (Type.OutdatedLinks) and whose links by the rule's edge
// to records of the rule's type all lead to records in one of the rule's
// statuses: it points only at what is out of date. A link to a record of
// another type, to a sub-record or to nothing is not counted. Any link to a
// record in another status, or no counted link at all, means no warning.
// The warning is at the edge's key line and names each counted target, in
// link order, without repeats. Misplaced and unreadable files aren't checked.
func (c *checker) outdatedLinks(f *graph.File) {
	rule := f.Type.OutdatedLinks
	if f.Misplaced() || f.Record == nil || rule == nil || !f.Node.InForce() {
		return
	}
	var targets []*graph.Node
	for _, e := range f.Node.Links(rule.Edge) {
		if e.Target == nil || e.Target.IsSubrecord() || e.Target.Kind.Name != rule.To {
			continue
		}
		if !slices.Contains(rule.Status, e.Target.Status()) {
			return
		}
		targets = append(targets, e.Target)
	}
	counted := uniqueNodes(targets)
	if len(counted) == 0 {
		return
	}
	ids := make([]string, len(counted))
	for i, n := range counted {
		ids[i] = n.ID
	}
	c.ds.Warnf(f.At(f.Node.Fields.KeyLine(rule.Edge)), "every %s that `%s` leads to is %s: %s; point it at what is in force now",
		rule.To, rule.Edge, words.OrList(rule.Status), strings.Join(ids, ", "))
}

// Closed reports whether a provider holds a tracked record's work as
// closed. A nil Closed holds none as closed.
type Closed func(n *graph.Node) bool

// scopeKey names one scope's members of one type, so RequiredLinks works
// each out once per call.
type scopeKey struct {
	scope *graph.Node
	kind  string
}

// scopeMembers returns scope's members (Graph.Members) that are records,
// not sub-records, of type kind and in force, sorted by ID.
func scopeMembers(g *graph.Graph, scope *graph.Node, kind string) []*graph.Node {
	var out []*graph.Node
	for _, m := range g.Members(scope) {
		if !m.IsSubrecord() && m.Kind.Name == kind && m.InForce() {
			out = append(out, m)
		}
	}
	return out
}

// RequiredLinks returns a warning for each record whose type declares
// requires_link (Type.RequiresLink), has no link by its edge that counts
// (Node.RequiredLinkMet: one to a record in force under a scope_has record
// in force), and is part of a scope (Node.Scopes) with members in force of
// its scope_has type, while its work can still change: w := n.Work(), and it
// warns when w != graph.WorkGone && !w.Done(closed != nil && closed(n)). The
// warning is at the edge's key line, or the record's first line when the
// field is absent, and names each scope with its members, in link order. A
// record whose links all lead elsewhere warns as one with none does, worded
// to say its links don't count. Misplaced
// and unreadable files aren't checked. It is a second pass outside Graph:
// it needs to know whether a tracked record's work is closed, which only a
// provider holds.
func RequiredLinks(g *graph.Graph, closed Closed) diag.List {
	var ds diag.List
	seen := map[scopeKey][]*graph.Node{}
	for _, f := range g.Files {
		if f.Misplaced() || f.Record == nil || f.Type.RequiresLink == nil {
			continue
		}
		rule := f.Type.RequiresLink
		n := f.Node
		w := n.Work()
		if w == graph.WorkGone || w.Done(closed != nil && closed(n)) {
			continue
		}
		if n.RequiredLinkMet(*rule) {
			continue
		}
		var parts []string
		for _, scope := range n.Scopes() {
			k := scopeKey{scope, rule.ScopeHas}
			members, ok := seen[k]
			if !ok {
				members = scopeMembers(g, scope, rule.ScopeHas)
				seen[k] = members
			}
			if len(members) == 0 {
				continue
			}
			ids := make([]string, len(members))
			for i, m := range members {
				ids[i] = m.ID
			}
			what := words.Article(rule.ScopeHas)
			if len(members) > 1 {
				what = rule.ScopeHas + "s"
			}
			parts = append(parts, fmt.Sprintf("%s has %s in force: %s", scope.ID, what, strings.Join(ids, ", ")))
		}
		if len(parts) == 0 {
			continue
		}
		pos := f.At(1)
		if _, ok := n.Fields.Get(rule.Edge); ok {
			pos = f.At(n.Fields.KeyLine(rule.Edge))
		}
		if len(n.Links(rule.Edge)) > 0 {
			ds.Warnf(pos, "no `%s` link leads to a record in force under %s in force, though %s; add one", rule.Edge, words.Article(rule.ScopeHas), strings.Join(parts, "; "))
			continue
		}
		ds.Warnf(pos, "no `%s` link, though %s; add one", rule.Edge, strings.Join(parts, "; "))
	}
	return ds
}
