package graph

import (
	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/record"
)

// Pin is what a pinned link records about its target: the revision and
// fingerprint it was pinned at.
type Pin struct {
	Rev int
	FP  fingerprint.FP
}

// LinkState is everything a link records beyond its target: a pin, an
// acknowledgement, and the evidence for the last re-check or acknowledgement.
// readLink and Out are the one place the map form {to, rev, fp, acked, via}
// is known.
type LinkState struct {
	Pin   *Pin           // set when the link records the target's revision
	Acked fingerprint.FP // what the link acknowledges of an outside source; zero when nothing
	Via   *Ref           // the evidence for the last re-check or acknowledgement, if there is one
}

// readLink reads the state in a {to, rev, fp, acked, via} link. The pin is
// set when the link has rev or fp, as an initiative's {to, role} entries
// don't. Bad values are the schema check's to report.
func readLink(m record.Map) LinkState {
	var s LinkState
	rev, hasRev := m.Get("rev")
	_, hasFP := m.Get("fp")
	if hasRev || hasFP {
		s.Pin = &Pin{}
		s.Pin.FP, _ = fingerprint.Parse(m.Text("fp"))
		if hasRev {
			rev.Decode(&s.Pin.Rev)
		}
	}
	s.Acked, _ = fingerprint.Parse(m.Text("acked"))
	if via, err := ParseRef(m.Text("via")); err == nil {
		s.Via = &via
	}
	return s
}

// Out writes a link with its state. to is the target as the link names it.
// A link with no pin and no acknowledgement is written as the bare reference,
// since a via alone says nothing.
func (s LinkState) Out(to string) record.Out {
	if s.Pin == nil && s.Acked.IsZero() {
		return record.Str(to)
	}
	fields := []record.KV{{Key: "to", Val: record.Str(to)}}
	if s.Pin != nil {
		fields = append(fields,
			record.KV{Key: "rev", Val: record.Int(s.Pin.Rev)},
			record.KV{Key: "fp", Val: record.Quoted(s.Pin.FP.String())},
		)
	}
	if !s.Acked.IsZero() {
		fields = append(fields, record.KV{Key: "acked", Val: record.Quoted(s.Acked.String())})
	}
	if s.Via != nil {
		fields = append(fields, record.KV{Key: "via", Val: record.Str(s.Via.String())})
	}
	return record.FlowMap(fields...)
}
