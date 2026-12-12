package graph

import "github.com/andycondon/loremason/internal/record"

// SetBy is the command that set a status: mason status (the zero value, and
// every trail written before the others existed), or mason new or mason
// revise reopening a record a changed one takes its status from.
type SetBy uint8

const (
	SetByStatus SetBy = iota
	SetByNew
	SetByRevise
)

var setByNames = map[SetBy]string{SetByNew: "new", SetByRevise: "revise"}

// String is the command's name: "status", "new" or "revise".
func (b SetBy) String() string {
	if s, ok := setByNames[b]; ok {
		return s
	}
	return "status"
}

func parseSetBy(s string) SetBy {
	for b, name := range setByNames {
		if name == s {
			return b
		}
	}
	return SetByStatus
}

// StatusSet is the trail mason leaves on a record whose status it set: the
// status, the command that set it (By), the record whose change set it
// (Changed, zero for SetByStatus), and the session key and actor it ran
// under ("" when not named). Out and Node.StatusSet are the one place its
// form is known.
type StatusSet struct {
	Status  string
	By      SetBy
	Changed Ref
	Session string
	Actor   string
}

// Out is the trail as the header writes it: a flow map, leaving out by for
// mason status, and an empty changed, session or actor.
func (s StatusSet) Out() record.Out {
	fields := []record.KV{{Key: "status", Val: record.Str(s.Status)}}
	if s.By != SetByStatus {
		fields = append(fields, record.KV{Key: "by", Val: record.Str(s.By.String())})
	}
	if s.Changed.Name != "" {
		fields = append(fields, record.KV{Key: "changed", Val: record.Str(s.Changed.String())})
	}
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
	s = StatusSet{Status: m.Text("status"), By: parseSetBy(m.Text("by")), Session: m.Text("session"), Actor: m.Text("actor")}
	if c := m.Text("changed"); c != "" {
		if ref, err := ParseRef(c); err == nil {
			s.Changed = ref
		}
	}
	if s.Status == "" || s.Status != n.Status() {
		return StatusSet{}, false
	}
	return s, true
}
