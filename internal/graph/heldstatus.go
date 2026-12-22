package graph

import "slices"

// HeldStatus is the status a record reads as, and where it comes from. It is
// the one home of the status_from rule (registry.StatusFrom): a record whose
// own status is empty or in force takes the status of the record its edge
// leads to (a step its plan's, a requirement its PRD's); a closed or fallen
// own status (rejected, deprecated, superseded) stands; with no record to
// take it from, it reads StatusFrom.Otherwise when the type sets one, and
// its own status otherwise.
type HeldStatus struct {
	Status string
	Holder *Node  // the record whose status it is: the record itself, or the one it takes it from; nil for StatusFrom.Otherwise or a cycle
	Own    string // the record's stored status, as Node.Status gives it
	of     *Node  // the record asked about
}

// Inherited reports whether the status is another record's, such as a step's
// plan or a requirement's PRD.
func (h HeldStatus) Inherited() bool { return h.Holder != nil && h.Holder != h.of }

// Otherwise reports whether the status is the type's StatusFrom.Otherwise,
// read because no record holds it (a requirement part of no PRD).
func (h HeldStatus) Otherwise() bool { return h.Holder == nil && h.Status != "" }

// StoredInForce reports whether the record stores a status of its own that
// is neither closed nor fallen, such as accepted: one that a status from
// elsewhere overrides.
func (h HeldStatus) StoredInForce() bool {
	t := h.of.Type()
	return h.Own != "" && !t.IsClosed(h.Own) && !t.IsFallen(h.Own)
}

// HeldStatus returns the status the node's record reads as: see the type.
// A sub-record reads as its record. Records that take their status from each
// other round a cycle read "", with no holder.
func (n *Node) HeldStatus() HeldStatus {
	rec := n.Record()
	h := HeldStatus{Own: rec.Status(), of: rec}
	seen := map[*Node]bool{}
	for cur := rec; !seen[cur]; {
		seen[cur] = true
		own, t := cur.Status(), cur.Type()
		from := t.StatusFrom
		if from == nil || t.IsClosed(own) || t.IsFallen(own) {
			h.Status, h.Holder = own, cur
			return h
		}
		src := cur.StatusSources()
		if len(src) == 0 {
			if from.Otherwise != "" {
				h.Status = from.Otherwise
				return h
			}
			h.Status, h.Holder = own, cur
			return h
		}
		cur = src[0]
	}
	return h
}

// StatusSources returns the records the node's record can take its status
// from: the resolved targets of its type's StatusFrom edge whose type is in
// StatusFrom.To, in file order, each once. HeldStatus takes the first; more
// than one is an error validate reports.
func (n *Node) StatusSources() []*Node {
	rec := n.Record()
	from := rec.Type().StatusFrom
	if from == nil {
		return nil
	}
	var out []*Node
	for _, e := range rec.Links(from.Edge) {
		if e.Target == nil {
			continue
		}
		t := e.Target.Record()
		if from.Holds(t.Type().Name) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// Locked reports whether the node's record is at a status that locks it
// (registry.Type.Locked), such as an accepted PRD: changing it, or a record
// that takes its status from it, needs reopening it first.
func (n *Node) Locked() bool {
	rec := n.Record()
	l := rec.Type().Locked
	return l != nil && slices.Contains(l.At, rec.Status())
}

// Reopens returns the locked record that changing the node's record puts back
// to an earlier status: the record itself (an accepted PRD goes back to
// proposed), or the one it takes its status from (a requirement's accepted
// PRD). It is nil when there is none now: the type reopens nothing, the
// record holds its own status, or the holder isn't Locked.
func (n *Node) Reopens() *Node {
	if n.Locked() {
		return n.Record()
	}
	from := n.Type().StatusFrom
	if from == nil || from.Reopens == nil {
		return nil
	}
	h := n.HeldStatus()
	if !h.Inherited() || !h.Holder.Locked() {
		return nil
	}
	return h.Holder
}
