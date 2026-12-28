package graph

import (
	"slices"
	"strings"
)

// RowCite is one citation of a row of a record: a value of a sub-record that
// names the row, as its kind's cites_rows says.
type RowCite struct {
	From      *Node  // the citing sub-record
	Field     string // its field that cites
	Item      string // the row's item, as written but for its spaces evened out
	Condition string // the row's condition, likewise; "" for none
	Accepted  bool   // the citing record lists the condition among those it accepts
}

// RowCites returns every citation of a row of n, in file order. Only a link by
// the edge a kind's cites_rows names counts. A value that isn't a map or names
// no item gives nothing.
func (n *Node) RowCites() []RowCite {
	var out []RowCite
	var last *Node // an entry's links to n are next to each other in Incoming
	for _, e := range n.Incoming {
		from := e.From
		if !from.IsSubrecord() || from == last {
			continue
		}
		spec := from.Type().Subrecords[from.ListField()].CitesRows
		if spec == nil || e.Name != spec.Edge {
			continue
		}
		last = from
		var accepts []string
		if spec.Accepts != "" {
			list, _ := from.Record().Fields.Get(spec.Accepts)
			for _, item := range list.Items() {
				if s, ok := item.Text(); ok {
					accepts = append(accepts, evenSpaces(s))
				}
			}
		}
		for _, field := range from.Fields.Fields() {
			v, _ := from.Fields.Get(field)
			m, ok := v.Map()
			if !ok {
				continue
			}
			item, condition := evenSpaces(m.Text(spec.Item)), evenSpaces(m.Text(spec.Condition))
			if item == "" {
				continue
			}
			out = append(out, RowCite{From: from, Field: field, Item: item, Condition: condition, Accepted: slices.Contains(accepts, condition)})
		}
	}
	return out
}

// evenSpaces trims s and makes each run of spaces within it one space.
func evenSpaces(s string) string { return strings.Join(strings.Fields(s), " ") }
