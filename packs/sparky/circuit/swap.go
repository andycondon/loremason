package circuit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/words"
)

// This file judges a part swap: whether the intended circuit changed only as
// the swap's list of matched pins calls for. It is strict, so what it can't be
// sure of is a fault.

// Swap is what CheckSwap found. Each entry is one sentence.
type Swap struct {
	Faults  []string // why the swap can't be judged, or what changed that the list doesn't call for
	Dropped []string // connected old pins that no new pin replaces; for review, not faults
}

// Finished reports whether the swap is done: the circuit changed as the list
// calls for, and the drawing matches it and the records. differences are
// Compare's, and records is CompareRecords'; its warnings don't count.
func (s Swap) Finished(differences []string, records Records) bool {
	return len(s.Faults) == 0 && len(differences) == 0 && len(records.Differences) == 0
}

// CheckSwap holds the intended circuit as it is now, after, against the circuit
// as it was before the swap, as Parse read it, and the list of matched pins.
// The swapped parts are those that the list's old pins name. When something
// keeps it from judging, Faults says what, and nothing else is judged. It reads
// no disk.
func CheckSwap(before Circuit, after Report, m Matches, g *graph.Graph) Swap {
	j := &swapJudge{before: before, after: after, list: m, renamed: map[string]string{}}
	j.readable(g)
	if len(j.out.Faults) == 0 {
		j.swappedParts(g)
	}
	if len(j.out.Faults) > 0 {
		return j.out
	}
	j.replacingParts()
	j.parts()
	j.renamedNets()
	j.otherPins()
	j.newPins()
	j.listed()
	j.dropped()
	return j.out
}

type swapJudge struct {
	before Circuit
	after  Report
	list   Matches
	out    Swap

	old       *graph.Node // the old part's record
	oldRows   []pinRow
	line      string   // the swapped parts' BOM line
	swapped   []string // references, in the list's order
	replacing []string // references, in the order of the list and then the circuit

	renamed map[string]string // by a net's old name, its new one
}

func (j *swapJudge) fault(format string, args ...any) {
	j.out.Faults = append(j.out.Faults, fmt.Sprintf(format, args...))
}

// readable faults what keeps the circuits, the list and the old part's record
// from being read.
func (j *swapJudge) readable(g *graph.Graph) {
	if len(j.after.Faults) > 0 {
		j.fault("the intended circuit has faults; fix them first")
	}
	lined := func(what string, faults []Fault) {
		for _, f := range faults {
			if f.At == 0 {
				j.fault("%s", f.Text)
			} else {
				j.fault("line %d of %s: %s", f.At, what, f.Text)
			}
		}
	}
	lined("the list of matched pins", j.list.Faults)
	lined("the intended circuit from before the swap", j.before.Faults)
	// A list that names no old part has a fault that says so.
	if j.list.OldPart == "" {
		return
	}
	unfit := func(format string, args ...any) {
		j.fault("`%s` in the list of matched pins: `%s` "+format, append([]any{keyOldPart, j.list.OldPart}, args...)...)
	}
	part, err := g.Lookup(j.list.OldPart)
	switch {
	case err != nil:
		unfit("isn't a part record: %s", err)
	case part.IsSubrecord() || part.Kind.Name != partType:
		unfit("isn't a part record")
	case part.File.Record == nil:
		unfit("can't be read; fix %s first (see `mason validate`)", part.File.Path)
	default:
		rows, err := pinsOf(part)
		if err != nil {
			unfit("can't be read: %s", err)
			return
		}
		j.old, j.oldRows = part, rows
	}
}

// swappedParts reads which parts are swapped, and faults them when they aren't
// parts that the old part was chosen for and now isn't.
func (j *swapJudge) swappedParts(g *graph.Graph) {
	on := "" // the first swapped part that is on a line
	for _, m := range j.list.Pins {
		ref := m.Old.Part
		if slices.Contains(j.swapped, ref) {
			continue
		}
		j.swapped = append(j.swapped, ref)
		p, ok := partOf(j.before, ref)
		switch {
		case !ok:
			j.fault("%s is an old pin in the list of matched pins, and the intended circuit from before the swap has no %s", m.Old, ref)
		case p.BOMLine == "":
			j.fault("%s gave no BOM line before the swap", ref)
		case j.line == "":
			j.line, on = p.BOMLine, ref
		case p.BOMLine != j.line:
			j.fault("the swapped parts have to be on one BOM line, and before the swap %s was on %s and %s on %s", on, j.line, ref, p.BOMLine)
		}
	}
	if len(j.out.Faults) > 0 {
		return
	}
	j.oldPartOnLine(g)
	j.oldPinsBefore()
}

// oldPartOnLine faults a line that doesn't have the old part as a candidate
// that is no longer selected.
func (j *swapJudge) oldPartOnLine(g *graph.Graph) {
	line, err := g.Lookup(j.line)
	if err != nil || line.IsSubrecord() || line.Kind.Name != bomLineType || line.File.Record == nil {
		j.fault("`%s`, the swapped parts' BOM line, isn't a readable BOM line", j.line)
		return
	}
	found := false
	for _, cand := range line.Entries(fieldCandidates) {
		links := cand.Links(fieldPart)
		if len(links) == 0 || links[0].Target != j.old {
			continue
		}
		if cand.Status() == statusSelected {
			j.fault("%s still has the old part, %s, selected", j.line, j.old.ID)
			return
		}
		found = true
	}
	if !found {
		j.fault("%s, the swapped parts' BOM line, has no candidate for the old part, %s", j.line, j.old.ID)
	}
}

// oldPinsBefore faults a swapped part's pin that the circuit from before gives
// twice, or that the old part's record doesn't have.
func (j *swapJudge) oldPinsBefore() {
	seen := map[string]bool{}
	for _, w := range wires(j.before) {
		if !slices.Contains(j.swapped, w.pin.Part) {
			continue
		}
		ids, why, known := pinIDs(w.pin, j.oldRows)
		switch {
		case known:
		case why != "":
			j.fault("%s is in the intended circuit from before the swap: %s", w.pin, why)
			continue
		default:
			j.fault("%s is in the intended circuit from before the swap, and the old part, %s, has no such pin", w.pin, j.old.ID)
			continue
		}
		twice := false
		for _, id := range ids {
			key := w.pin.Part + "." + id
			twice = twice || seen[key]
			seen[key] = true
		}
		if twice {
			j.fault("%s is given twice in the intended circuit from before the swap", w.pin)
		}
	}
}

// replacingParts finds the parts that replace the swapped ones: the list's new
// parts, any new part on the swapped line, and a swapped part that is still
// there. It faults those that can't.
func (j *swapJudge) replacingParts() {
	var refs, listed []string
	for _, m := range j.list.Pins {
		listed = append(listed, m.New.Part)
	}
	refs = append(refs, listed...)
	for _, p := range j.after.Circuit.Parts {
		_, was := partOf(j.before, p.Ref)
		if !was && p.BOMLine == j.line || slices.Contains(j.swapped, p.Ref) {
			refs = append(refs, p.Ref)
		}
	}
	for i, ref := range refs {
		p, there := partOf(j.after.Circuit, ref)
		if !there || slices.Contains(refs[:i], ref) {
			continue // a listed pin of a part that isn't there is faulted as such
		}
		_, was := partOf(j.before, ref)
		if was && !slices.Contains(j.swapped, ref) {
			j.fault("%s was there before the swap and isn't swapped, so it can't replace a pin", ref)
			continue
		}
		j.replacing = append(j.replacing, ref)
		if p.BOMLine != j.line {
			j.fault("%s replaces a swapped part, so it has to be on %s, and it is on %s", ref, j.line, p.BOMLine)
		}
		given := slices.ContainsFunc(wires(j.after.Circuit), func(w wire) bool { return w.pin.Part == ref })
		if !was && !given && !slices.Contains(listed, ref) {
			j.fault("%s is new on %s and the intended circuit gives it no pin, so it replaces nothing", ref, j.line)
		}
	}
	for _, p := range j.before.Parts {
		now, there := partOf(j.after.Circuit, p.Ref)
		if there && p.BOMLine == j.line && now.BOMLine == j.line && !slices.Contains(j.swapped, p.Ref) && !slices.Contains(listed, p.Ref) {
			j.fault("%s is on %s too, whose selected part changes, and the list of matched pins has none of its pins; the list has to cover it", p.Ref, j.line)
		}
	}
}

// untouched reports whether the part neither is swapped nor replaces one.
func (j *swapJudge) untouched(ref string) bool {
	return !slices.Contains(j.swapped, ref) && !slices.Contains(j.replacing, ref)
}

// parts faults each untouched part that was removed or added, or whose value or
// BOM line isn't written as it was.
func (j *swapJudge) parts() {
	for _, p := range j.before.Parts {
		now, there := partOf(j.after.Circuit, p.Ref)
		switch {
		case !j.untouched(p.Ref):
		case !there:
			j.fault("%s has been removed", p.Ref)
		default:
			if now.Value != p.Value {
				j.fault("%s's value was %s and is now %s", p.Ref, orNone(p.Value), orNone(now.Value))
			}
			if now.BOMLine != p.BOMLine {
				j.fault("%s's BOM line was %s and is now %s", p.Ref, orNone(p.BOMLine), orNone(now.BOMLine))
			}
		}
	}
	for _, p := range j.after.Circuit.Parts {
		if _, was := partOf(j.before, p.Ref); !was && j.untouched(p.Ref) {
			j.fault("%s has been added", p.Ref)
		}
	}
}

// renamedNets finds the nets that are under a new name with just the pins that
// they are expected to have, and faults each once.
func (j *swapJudge) renamedNets() {
	// The keys of the pins expected on each old net, and of those on each new
	// one. The pins of a part that was added or removed are left out.
	expected, actual := map[string][]string{}, map[string][]string{}
	for _, n := range j.before.Nets {
		for _, pin := range n.Pins {
			switch _, there := partOf(j.after.Circuit, pin.Part); {
			case slices.Contains(j.swapped, pin.Part):
				old := j.oldKey(pin)
				for _, m := range j.list.Pins {
					if j.oldKey(m.Old) == old {
						expected[n.Name] = append(expected[n.Name], j.newKey(m.New))
					}
				}
			case there && j.untouched(pin.Part):
				expected[n.Name] = append(expected[n.Name], pin.String())
			}
		}
	}
	for _, n := range j.after.Circuit.Nets {
		for _, pin := range n.Pins {
			switch _, was := partOf(j.before, pin.Part); {
			case slices.Contains(j.replacing, pin.Part):
				actual[n.Name] = append(actual[n.Name], j.newKey(pin))
			case was && j.untouched(pin.Part):
				actual[n.Name] = append(actual[n.Name], pin.String())
			}
		}
	}
	named := func(c Circuit, name string) bool {
		return slices.ContainsFunc(c.Nets, func(n Net) bool { return n.Name == name })
	}
	taken := map[string]bool{}
	for _, old := range j.before.Nets {
		if named(j.after.Circuit, old.Name) || len(expected[old.Name]) == 0 {
			continue
		}
		for _, n := range j.after.Circuit.Nets {
			if !named(j.before, n.Name) && !taken[n.Name] && sameSet(expected[old.Name], actual[n.Name]) {
				taken[n.Name] = true
				j.renamed[old.Name] = n.Name
				j.fault("net %s is now called %s", old.Name, n.Name)
				break
			}
		}
	}
}

// otherPins faults each pin of an untouched part that isn't where it was.
func (j *swapJudge) otherPins() {
	was := places(j.before, Pin.String)
	now := places(j.after.Circuit, Pin.String)
	seen := map[string]bool{}
	for _, w := range append(wires(j.before), wires(j.after.Circuit)...) {
		key := w.pin.String()
		_, inBefore := partOf(j.before, w.pin.Part)
		_, inAfter := partOf(j.after.Circuit, w.pin.Part)
		// The pins of a part that was added or removed say nothing more.
		if seen[key] || !j.untouched(w.pin.Part) || inBefore != inAfter {
			continue
		}
		seen[key] = true
		if !j.samePlace(was[key], now[key]) {
			j.fault("%s was %s and is now %s", key, where(was[key]), where(now[key]))
		}
	}
}

// newPins holds each pin that the circuit gives a replacing part to the one old
// pin that it is matched with.
func (j *swapJudge) newPins() {
	was := places(j.before, j.oldKey)
	for _, w := range wires(j.after.Circuit) {
		if !slices.Contains(j.replacing, w.pin.Part) {
			continue
		}
		key := j.newKey(w.pin)
		var matched []Pin
		for _, m := range j.list.Pins {
			if j.newKey(m.New) == key {
				matched = append(matched, m.Old)
			}
		}
		switch len(matched) {
		case 0:
			j.fault("%s has no match in the list of matched pins", w.pin)
		case 1:
			old := matched[0]
			before := was[j.oldKey(old)]
			if j.has(old) && !j.samePlace(before, []string{w.net}) {
				j.fault("%s is %s, and %s, which it replaces, was %s",
					w.pin, where([]string{w.net}), old, where(before))
			}
		default:
			var olds []string
			for _, old := range matched {
				olds = append(olds, old.String())
			}
			j.fault("%s has more than one match in the list of matched pins: %s", w.pin, words.AndList(olds))
		}
	}
}

// listed faults each entry of the list that names a pin which isn't there.
func (j *swapJudge) listed() {
	given := places(j.after.Circuit, j.newKey)
	for _, m := range j.list.Pins {
		if !j.has(m.Old) {
			if _, why, _ := pinIDs(m.Old, j.oldRows); why != "" {
				j.fault("%s is matched with %s: %s", m.New, m.Old, why)
			} else {
				j.fault("%s is matched with %s, and %s has no such pin", m.New, m.Old, m.Old.Part)
			}
		}
		// A listed part that can't replace one has its own fault.
		_, there := partOf(j.after.Circuit, m.New.Part)
		if there && !slices.Contains(j.replacing, m.New.Part) {
			continue
		}
		if len(given[j.newKey(m.New)]) == 0 {
			j.fault("the list of matched pins has %s, which the intended circuit doesn't give", m.New)
		}
	}
}

// dropped names each swapped part's pin that was on a net and that no new pin
// replaces.
func (j *swapJudge) dropped() {
	for _, n := range j.before.Nets {
		for _, pin := range n.Pins {
			if !slices.Contains(j.swapped, pin.Part) {
				continue
			}
			key := j.oldKey(pin)
			if !slices.ContainsFunc(j.list.Pins, func(m Match) bool { return j.oldKey(m.Old) == key }) {
				j.out.Dropped = append(j.out.Dropped, fmt.Sprintf("%s was on net %s, and no new pin replaces it", pin, n.Name))
			}
		}
	}
}

// has reports whether the swapped part has the old pin: as its record says
// when that numbers its pins, and otherwise as the circuit from before does.
func (j *swapJudge) has(pin Pin) bool {
	if numbered(j.oldRows) {
		_, _, known := pinIDs(pin, j.oldRows)
		return known
	}
	return slices.ContainsFunc(wires(j.before), func(w wire) bool { return w.pin.String() == pin.String() })
}

// oldKey tells a swapped part's pin apart, however it is written.
func (j *swapJudge) oldKey(pin Pin) string {
	ids, _, _ := pinIDs(pin, j.oldRows)
	return pin.Part + "." + strings.Join(ids, ",")
}

// newKey tells a replacing part's pin apart, however it is written.
func (j *swapJudge) newKey(pin Pin) string {
	ids, _, _ := pinIDs(pin, j.after.rows[pin.Part])
	return pin.Part + "." + strings.Join(ids, ",")
}

// samePlace reports whether a pin is where it was, under the nets' new names.
func (j *swapJudge) samePlace(was, now []string) bool {
	moved := make([]string, len(was))
	for i, net := range was {
		moved[i] = net
		if name, ok := j.renamed[net]; ok {
			moved[i] = name
		}
	}
	return sameSet(moved, now)
}

// pinIDs returns what tells apart the pins that a written pin stands for. When
// the rows number the pins, known is false for a pin that they don't bear out,
// which stands for what is written, as every pin of other rows does. why says
// what is wrong with such a pin when that is more than that the record lacks
// it; it is for the old part's pins, and calls the record the old part's.
func pinIDs(pin Pin, rows []pinRow) (ids []string, why string, known bool) {
	if !numbered(rows) {
		return []string{pin.Name}, "", true
	}
	ids, _, fault, plain := meaning(pin, rows, oldRecord)
	switch {
	case fault == "":
		return ids, "", true
	case plain:
		fault = ""
	}
	return []string{pin.Name}, fault, false
}

// wire is one pin where a circuit puts it.
type wire struct {
	pin Pin
	net string // "" for a pin listed as unconnected
}

// wires returns the circuit's pins: each net's, then the unconnected ones.
func wires(c Circuit) []wire {
	var out []wire
	for _, n := range c.Nets {
		for _, pin := range n.Pins {
			out = append(out, wire{pin, n.Name})
		}
	}
	for _, pin := range c.Unconnected {
		out = append(out, wire{pin: pin})
	}
	return out
}

// places returns the nets of each pin of the circuit, "" for unconnected.
func places(c Circuit, key func(Pin) string) map[string][]string {
	out := map[string][]string{}
	for _, w := range wires(c) {
		out[key(w.pin)] = append(out[key(w.pin)], w.net)
	}
	return out
}

// where says where a pin is, given its nets.
func where(nets []string) string {
	if len(nets) == 0 {
		return "nowhere"
	}
	var out []string
	for _, net := range nets {
		if net == "" {
			out = append(out, "listed as unconnected")
		} else {
			out = append(out, "on net "+net)
		}
	}
	return words.AndList(out)
}

// sameSet reports whether two lists hold the same strings, in any order.
func sameSet(a, b []string) bool {
	set := func(s []string) []string { return slices.Compact(slices.Sorted(slices.Values(s))) }
	return slices.Equal(set(a), set(b))
}

func partOf(c Circuit, ref string) (Part, bool) {
	i := slices.IndexFunc(c.Parts, func(p Part) bool { return p.Ref == ref })
	if i < 0 {
		return Part{}, false
	}
	return c.Parts[i], true
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
