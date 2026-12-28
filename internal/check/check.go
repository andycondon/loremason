// Package check validates a workspace's graph. It only reads.
//
// Loading the graph reports what keeps files, names and links out of it.
// The rules here then check what's left: that each file is in the right
// place, that each header has the shape its schema gives, that each link
// points at something of a type its edge allows, that revisions and pins
// are consistent and sealed revisions haven't changed, that each record's body
// has the sections its type requires and no two sections of the same name at
// the same level, that a record in force doesn't link only to records its type
// calls out of date (Type.OutdatedLinks), that a record whose type declares a
// list holds it as the records give it, and that no two records look like the
// same thing. Held files' paths must stay inside the
// workspace, and no two records may hold the same file.
//
// HeldFilesOnDisk is the one check that reads files other than records: it
// compares each held file's checksum with the file's. It is separate from
// Graph because it reads every held file in full; validate runs it, and the
// commands that write don't. mason rehash also reads a held file, through
// Disk.Sum, to record its checksum.
//
// RequiredLinks is a second pass outside Graph: it needs to know whether a
// tracked record's work is closed, which only a provider holds; validate runs
// it with Held.
package check

import (
	"fmt"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/id"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/suggest"
	"github.com/andycondon/loremason/internal/words"
)

// Result is what a check found, and the graph it checked.
type Result struct {
	Graph       *graph.Graph
	Records     int
	Diagnostics diag.List
}

type checker struct {
	reg *registry.Registry
	g   *graph.Graph
	ds  diag.List
}

// Run loads the graph at root and checks it.
func Run(root string, reg *registry.Registry, allowed graph.Allowed) (*Result, error) {
	g, ds, err := graph.Load(root, reg, allowed)
	if err != nil {
		return nil, err
	}
	return Graph(g, ds, reg), nil
}

// Graph checks a loaded graph. loaded holds the diagnostics graph.Load
// returned, which are included in the result.
func Graph(g *graph.Graph, loaded diag.List, reg *registry.Registry) *Result {
	c := &checker{reg: reg, g: g, ds: loaded}
	for _, f := range g.Files {
		c.placement(f)
		c.shape(f)
		c.heldFilePath(f)
		c.revisionNumbers(f)
		c.sealed(f)
		c.fixed(f)
		c.disputedBelief(f)
		c.atMostOne(f)
		c.timeNoOffset(f)
		c.sections(f)
		c.list(f)
		c.repeatedSections(f)
		c.outdatedLinks(f)
		c.statusFrom(f)
		c.tracked(f)
	}
	for _, e := range g.Edges {
		c.target(e)
		c.revisionRefs(e)
		c.constraints(e)
	}
	c.oneInForce()
	c.duplicates()
	c.sameHeldFile()
	c.acks()
	c.ds.Sort()
	return &Result{Graph: g, Records: len(g.Files), Diagnostics: c.ds}
}

// Broken returns the paths of the files that have errors, not just
// warnings, errors that `mason sync` repairs, or content errors in the body (a
// missing section, or a promoted task holding more than its link), which the
// author fixes with `mason revise` and `mason sync`. Tools that write leave
// these files alone.
func (r *Result) Broken() map[string]bool {
	broken := map[string]bool{}
	for _, d := range r.Diagnostics {
		if d.Severity == diag.Error {
			broken[d.Path] = true
		}
	}
	return broken
}

// placement checks that the filename is an ID whose prefix matches the
// folder, and that the id field matches the filename.
func (c *checker) placement(f *graph.File) {
	rid := f.Node.ID
	if prefix, ok := id.Prefix(rid); !ok {
		c.ds.Errorf(f.At(1), "the filename must be an ID such as %s_7k3m9q.md", f.Folder.Prefix)
	} else if t := c.reg.ByPrefix(prefix); t == nil {
		c.ds.Errorf(f.At(1), "no record type has the prefix `%s_`; records in this folder start with `%s_`", prefix, f.Folder.Prefix)
	} else if f.Misplaced() {
		c.ds.Errorf(f.At(1), "`%s_` is the prefix of type %s, so this file belongs in graph/%s/", prefix, t.Name, t.Folder())
	}
	if got := f.Node.Fields.Text("id"); got != "" && got != rid {
		c.ds.Errorf(f.At(f.Node.Fields.KeyLine("id")), "the id `%s` doesn't match the filename `%s.md`", got, rid)
	}
}

// target checks that a link points at something, of a type its edge allows.
func (c *checker) target(e *graph.Edge) {
	n := e.Target
	switch {
	case n == nil:
		c.ds.Errorf(e.At.Pos, "`%s` points at `%s`, which doesn't exist%s", e.At.Field, e.To, c.missingHint(e.To))
	case !e.Def.Allows(n.Kind) && e.Def.WarnOtherTypes:
		c.ds.Warnf(e.At.Pos, "`%s` points at `%s`, which is of type %s; it should point at %s", e.At.Field, e.To, n.Kind.Name, words.OrList(e.Def.To))
	case !e.Def.Allows(n.Kind):
		c.ds.Errorf(e.At.Pos, "`%s` points at `%s`, which is of type %s; it must point at %s", e.At.Field, e.To, n.Kind.Name, words.OrList(e.Def.To))
	}
}

// missingHint says what a reference to nothing might have meant: another
// sub-record of the same record, or a name a typo away.
func (c *checker) missingHint(r graph.Ref) string {
	parent := c.g.Parent(r)
	switch {
	case parent == nil:
		return suggest.Hint(suggest.Closest(r.Name, c.g.Names(), 2))
	case len(parent.Children) == 0:
		return fmt.Sprintf("; `%s` has no entries to point at", parent.ID)
	default:
		return fmt.Sprintf("; `%s` has %s", parent.ID, strings.Join(parent.Locals(), ", "))
	}
}

// duplicates warns about a record that looks like the same thing as an
// earlier one.
func (c *checker) duplicates() {
	first := map[string]*graph.File{}
	for _, f := range c.g.Files {
		id, ok := f.Node.Identity()
		if !ok {
			continue
		}
		if earlier := first[id.Key]; earlier != nil {
			warnDuplicate(&c.ds, id, earlier.Node)
		} else {
			first[id.Key] = f
		}
	}
}

// warnDuplicate warns, at id's place, that other has the same identity.
func warnDuplicate(ds *diag.List, id graph.Identity, other *graph.Node) {
	ds.Warnf(id.At, "same %s as %s; if they're the same thing, use that record instead", words.AndList(id.Fields), other.ID)
}

// duplicatesAfter returns the warnings duplicates reports at later files about
// n, turned round to stand at n's own file. It returns none when n isn't the
// first of its identity, since duplicates already warns at n's file then.
func (r *Result) duplicatesAfter(n *graph.Node) (ds diag.List) {
	own, ok := n.Identity()
	if !ok {
		return nil
	}
	first := false
	for _, f := range r.Graph.Files {
		if other, ok := f.Node.Identity(); !ok || other.Key != own.Key {
			continue
		}
		switch {
		case f.Node == n:
			first = true
		case !first:
			return nil
		default:
			warnDuplicate(&ds, own, f.Node)
		}
	}
	return ds
}

// uniqueNodes returns nodes without repeats, in order.
func uniqueNodes(nodes []*graph.Node) []*graph.Node {
	seen := map[*graph.Node]bool{}
	var out []*graph.Node
	for _, n := range nodes {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// About returns the file that holds the record a name (an ID or alias, or
// parent/local for a sub-record) refers to, and that record's diagnostics,
// sorted: Graph's at its file; the warning that another record has the same
// identity, turned round to stand at this file when Graph put it at the other's;
// and the held-file diagnostics, as the files
// are on d, of its own held file (if its type holds one) and of the files
// held by the records it links to, such as a part's datasheets; those are
// at the linked records' files, and are the only held files read. A link
// that names no record is skipped here; Graph reports it. A record whose
// header is broken is still found by its ID, since the graph keeps it under
// its file's name. A name that carries a revision, as in bel_7k3m9q@r2, is
// an error, since a record's file has no revisions of its own. An unknown
// name gives the error Lookup gives, with its suggestion.
func (r *Result) About(d Disk, name string) (path string, ds diag.List, err error) {
	ref, err := graph.ParseRef(name)
	if err != nil {
		return "", nil, err
	}
	if ref.Rev != 0 {
		return "", nil, fmt.Errorf("`%s` names a revision; name the record, `%s`", name, ref.Name)
	}
	n, err := r.Graph.Lookup(name)
	if err != nil {
		return "", nil, err
	}
	path = n.File.Path
	for _, x := range r.Diagnostics {
		if x.Path == path {
			ds = append(ds, x)
		}
	}
	ds = append(ds, r.duplicatesAfter(n.Record())...)
	nodes := []*graph.Node{n.Record()}
	for _, e := range n.Record().Outgoing {
		if e.Target != nil { // a link that names no record holds no file; Graph reports it
			nodes = append(nodes, e.Target.Record())
		}
	}
	ds = append(ds, HeldFilesOf(d, uniqueNodes(nodes)...)...)
	ds.Sort()
	return path, ds, nil
}
