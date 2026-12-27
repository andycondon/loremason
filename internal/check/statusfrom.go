package check

import (
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/words"
)

// statusFrom checks a record whose type takes its status from another
// (Type.StatusFrom, read through graph.Node.HeldStatus): a stored status in
// force on a record that takes its status from another is a warning, whether
// or not they agree, since mason sync removes it; so is one that differs
// from the type's Otherwise, read when there is no such record; a record
// with two or more records to take its status from is an error naming each.
func (c *checker) statusFrom(f *graph.File) {
	from := f.Type.StatusFrom
	if f.Misplaced() || f.Record == nil || from == nil {
		return
	}
	n := f.Node
	if src := n.StatusSources(); len(src) > 1 {
		ids := make([]string, len(src))
		for i, s := range src {
			ids[i] = s.ID
		}
		c.ds.Errorf(f.At(n.Fields.KeyLine(from.Edge)), "%s takes its status from one record, but `%s` leads to %d: %s; keep one",
			n.ID, from.Edge, len(src), words.AndList(ids))
	}
	h := n.HeldStatus()
	if !h.StoredInForce() {
		return
	}
	at := f.At(n.Fields.KeyLine(n.Kind.StatusName()))
	switch {
	case h.Inherited():
		c.ds.Warnf(at, "%s stores status `%s`, but it takes its status from %s, which is %s; mason sync removes it",
			n.ID, h.Own, h.Holder.ID, h.Status)
	case h.Otherwise() && h.Own != h.Status:
		c.ds.Warnf(at, "%s stores status `%s`, but it is %s, so it reads as %s",
			n.ID, h.Own, f.Type.NoStatusHolder(), h.Status)
	}
}
