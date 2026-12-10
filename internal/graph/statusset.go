package graph

import "github.com/andycondon/loremason/internal/record"

// StatusSet is the trail mason status leaves on a record: the status it set,
// and the session key and actor it ran under ("" when not named). Out and
// Node.StatusSet are the one place its form is known.
type StatusSet struct {
	Status  string
	Session string
	Actor   string
}

// Out is the trail as the header writes it: a flow map, leaving out an empty
// session or actor.
func (s StatusSet) Out() record.Out {
	fields := []record.KV{{Key: "status", Val: record.Str(s.Status)}}
	if s.Session != "" {
		fields = append(fields, record.KV{Key: "session", Val: record.Str(s.Session)})
	}
	if s.Actor != "" {
		fields = append(fields, record.KV{Key: "actor", Val: record.Str(s.Actor)})
	}
	return record.FlowMap(fields...)
}

// StatusSet returns the record's trail when its type declares a
// status_set_field, the record has it, and the trail's status is the
// record's status now (Node.Status). A later hand edit of the status makes
// ok false.
func (n *Node) StatusSet() (s StatusSet, ok bool) {
	if n.IsSubrecord() {
		return StatusSet{}, false
	}
	field := n.Type().StatusSetField
	if field == "" {
		return StatusSet{}, false
	}
	v, has := n.Fields.Get(field)
	if !has {
		return StatusSet{}, false
	}
	m, isMap := v.Map()
	if !isMap {
		return StatusSet{}, false
	}
	s = StatusSet{Status: m.Text("status"), Session: m.Text("session"), Actor: m.Text("actor")}
	if s.Status == "" || s.Status != n.Status() {
		return StatusSet{}, false
	}
	return s, true
}
