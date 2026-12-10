package check

import (
	"fmt"
	"strings"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
)

// acks warns about acknowledgements left where older workspaces kept them:
// an `acked` on a link that no longer follows an outside source, and an old
// field (a task's issue_fp) on a record tracked in an artifact. Each warning
// names mason sync, which moves or drops them.
func (c *checker) acks() {
	for _, e := range c.g.Edges {
		if !e.State.Acked.IsZero() && !e.Watches() {
			c.ds.Warnf(e.At.Pos, "`acked` on %s records nothing: it doesn't follow %s's outside source; run mason sync to drop it", e.Item.Path, e.To)
		}
	}
	for _, f := range c.g.Files {
		n := f.Node
		if n == nil {
			continue
		}
		o, ok := n.Outside()
		if !ok || o.Artifact != n {
			continue
		}
		if o.Kind != graph.TrackedSource || len(o.OldAcks) == 0 {
			continue
		}
		if _, agree := o.OldAgreed(); !o.Own.IsZero() || agree {
			for _, a := range o.OldAcks {
				if !o.Own.IsZero() && a.FP != o.Own {
					c.ds.Warnf(oldAckAt(a), "%s holds %s, but %s already holds the acknowledgement; run mason sync to drop it", a.Holder.ID, a.Holder.Type().OldAckField, n.ID)
					continue
				}
				c.ds.Warnf(oldAckAt(a), "%s holds %s; run mason sync to move it to %s", a.Holder.ID, a.Holder.Type().OldAckField, n.ID)
			}
			continue
		}
		var parts []string
		for _, a := range o.OldAcks {
			parts = append(parts, fmt.Sprintf("%s (%s)", a.Holder.ID, a.FP))
		}
		c.ds.Warnf(oldAckAt(o.OldAcks[0]), "%s hold different acknowledgements of %s; remove the wrong %s, then run mason sync (it leaves them alone until all but one are removed)",
			strings.Join(parts, " and "), n.ID, o.OldAcks[0].Holder.Type().OldAckField)
	}
}

func oldAckAt(a graph.OldAck) diag.Pos {
	h := a.Holder
	return h.File.At(h.Fields.KeyLine(h.Type().OldAckField))
}
