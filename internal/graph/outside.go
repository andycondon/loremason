package graph

import (
	"cmp"
	"slices"

	"github.com/andycondon/loremason/internal/fingerprint"
)

// SourceKind is the kind of outside source an artifact names.
type SourceKind uint8

const (
	FileSource    SourceKind = iota + 1 // a held file; its checksum is the acknowledgement (Type.HeldFile)
	TrackedSource                       // content tracked at the artifact's url (Type.AckField)
)

// OldAck is an acknowledgement still held where older workspaces kept it: a
// tracked record's Type.OldAckField.
type OldAck struct {
	Holder *Node
	FP     fingerprint.FP
}

// Outside is an outside source as the graph holds it.
type Outside struct {
	Artifact *Node // the record naming the source
	Kind     SourceKind
	// Acked is what was acknowledged. FileSource: checksumFP of the recorded
	// sha256, zero when none or malformed. TrackedSource: the artifact's
	// AckField; when that is unset, the one value every OldAck agrees on, so
	// a workspace not yet upgraded reads as it did; zero otherwise.
	Acked fingerprint.FP
	// Own is TrackedSource only: the artifact's own AckField, zero when
	// unset. Acked is Own, else OldAgreed.
	Own fingerprint.FP
	// URL is the artifact's url when its kind is tracked (its type declares
	// AckField), even if it also holds a file. It reads the `url` field, an
	// excepted name awaiting the initiative-concept design task; this is the
	// one home of that read.
	URL string
	// Observed is TrackedSource only: the content as last fetched in this
	// checkout (Graph.Observe); zero when none.
	Observed fingerprint.FP
	// OldAcks is TrackedSource only: the tracked records still holding the
	// old field, by Holder ID.
	OldAcks []OldAck
	// AckedVia is the evidence the artifact's AckViaField names: the rehash
	// that recorded the current acknowledgement. nil when unset, unresolved,
	// or not evidence.
	AckedVia *Node
}

// OldAgreed returns the one value every OldAck holds, and whether they all
// agree. ok is false when there are none or they differ.
func (o Outside) OldAgreed() (fp fingerprint.FP, ok bool) {
	if len(o.OldAcks) == 0 {
		return fingerprint.FP{}, false
	}
	for _, a := range o.OldAcks {
		if a.FP != o.OldAcks[0].FP {
			return fingerprint.FP{}, false
		}
	}
	return o.OldAcks[0].FP, true
}

// Changed reports a change not yet acknowledged: TrackedSource, Observed
// and Acked both set, and different. A held file's change is found on disk
// (check.Disk.Sum), not here.
func (o Outside) Changed() bool {
	return o.Kind == TrackedSource && !o.Observed.IsZero() && !o.Acked.IsZero() && o.Observed != o.Acked
}

// Watchers returns the links that follow the source (Edge.Watches): those
// into the artifact, and, for TrackedSource, those into each record tracked
// in it. In file order.
func (o Outside) Watchers() []*Edge {
	var out []*Edge
	seen := map[*Edge]bool{}
	add := func(n *Node) {
		for _, e := range n.Incoming {
			if !seen[e] && e.Watches() {
				seen[e] = true
				out = append(out, e)
			}
		}
	}
	add(o.Artifact)
	if o.Kind == TrackedSource {
		for _, r := range o.Artifact.TrackedIn() {
			add(r)
		}
	}
	slices.SortStableFunc(out, func(a, b *Edge) int {
		if c := cmp.Compare(a.At.Path, b.At.Path); c != 0 {
			return c
		}
		return cmp.Compare(a.At.Line, b.At.Line)
	})
	return out
}

// Outside returns the outside source n stands for: its own when n holds a
// file (FileSource wins), or when its type declares AckField and a tracking
// link (Type.TrackedBy) leads to it (TrackedSource); for a tracked record
// (Tracked), its tracking artifact's. ok is false otherwise.
func (n *Node) Outside() (Outside, bool) {
	if n.IsSubrecord() {
		return Outside{}, false
	}
	if h, ok := n.HeldFile(); ok {
		o := Outside{Artifact: n, Kind: FileSource, AckedVia: n.ackedVia}
		if n.Type().AckField != "" {
			o.URL = n.Fields.Text("url")
		}
		if h.SumWellFormed() {
			o.Acked = checksumFP(h.SHA256)
		}
		return o, true
	}
	if field := n.Type().AckField; field != "" {
		if tracked := n.TrackedIn(); len(tracked) > 0 {
			o := Outside{Artifact: n, Kind: TrackedSource, Observed: n.observed, AckedVia: n.ackedVia, URL: n.Fields.Text("url")}
			o.Own, _ = fingerprint.Parse(n.Fields.Text(field))
			o.Acked = o.Own
			for _, r := range tracked {
				name := r.Type().OldAckField
				if name == "" {
					continue
				}
				if fp, err := fingerprint.Parse(r.Fields.Text(name)); err == nil && !fp.IsZero() {
					o.OldAcks = append(o.OldAcks, OldAck{Holder: r, FP: fp})
				}
			}
			if o.Acked.IsZero() {
				if fp, ok := o.OldAgreed(); ok {
					o.Acked = fp
				}
			}
			return o, true
		}
	}
	if n.Tracked() {
		for _, e := range n.Links(n.Type().TrackedBy) {
			if e.Target != nil {
				if o, ok := e.Target.Outside(); ok {
					return o, true
				}
			}
		}
	}
	return Outside{}, false
}

// TrackedIn returns the records whose tracking link (Type.TrackedBy) leads to
// n, by ID.
func (n *Node) TrackedIn() []*Node {
	var out []*Node
	seen := map[*Node]bool{}
	for _, e := range n.Incoming {
		r := e.From.Record()
		if seen[r] || e.Name != r.Type().TrackedBy {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b *Node) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// checksumFP is the fingerprint a link records for a held file's checksum:
// method 1 over {"sha256": sum}. It calls fingerprint.Of, so if
// fingerprint.Method changes it must pin method 1; TestChecksumFPIsMethodOne
// fails until it does.
// Unexported: only Outside computes it.
func checksumFP(sum string) fingerprint.FP {
	// Must stay method 1 if fingerprint.Method changes: TestChecksumFPIsMethodOne.
	return fingerprint.Of(map[string]any{"sha256": sum}, "", false)
}

// Watches reports whether the link follows its target's outside source: its
// record isn't fixed, the target has an Outside, and its edge declares
// Watches (a part's datasheets) or propagates into a tracked record (a plan's
// derived_from to a promoted task). A mention, an about, a from, a task's
// own tracked_in and a blocked_by never watch.
func (e *Edge) Watches() bool {
	if e.From.Type().Fixed || e.Target == nil {
		return false
	}
	if _, ok := e.Target.Outside(); !ok {
		return false
	}
	return e.Def.Watches || (e.Def.Propagates && e.Target.Tracked())
}
