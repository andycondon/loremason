package circuit

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/words"
)

// Proposal is what accepting a drawing into the intended circuit would do. All
// three are empty when the drawing already matches.
type Proposal struct {
	Changes []string // one sentence for each change, for the person to approve
	Blocked []string // one sentence for each thing in the way; the rest is then empty
	Text    []byte   // the intended circuit's file as it would be
}

// Propose works out what accepting the drawing would change in the intended
// circuit of a Report, so that Compare finds nothing between the two. It writes
// nothing. lines gives the BOM line of each new part by its reference. g and
// broken are as Check takes them. It is for a Report without Faults only.
//
// What already matches stays as written. The records of the parts chosen
// aren't compared: CompareRecords does that.
func Propose(r Report, d Drawing, lines map[string]string, g *graph.Graph, broken map[string]bool) Proposal {
	a := acceptance{
		comparison: comparison{report: r, drawn: readDrawn(d), labels: map[drawnKey]string{}},
		before:     r.Circuit,
		rows:       maps.Clone(r.rows),
		owner:      map[drawnKey]*wiring{},
		graph:      g,
	}
	a.parts(lines, broken)
	a.wirings()
	a.newWirings()
	want := Circuit{Parts: a.want}
	a.connect(&want)
	if len(a.blocked) > 0 {
		return Proposal{Blocked: a.blocked}
	}

	text, err := Rewrite(a.before.Text, want)
	if err != nil {
		return Proposal{Blocked: []string{err.Error()}}
	}
	after := Check(Parse(text), g, broken)
	var left []string
	for _, f := range after.Faults {
		left = append(left, f.Text)
	}
	if len(left) == 0 {
		left = Compare(after, d)
	}
	if len(left) > 0 {
		return Proposal{Blocked: left}
	}
	changes := a.say(after.Circuit)
	if len(changes) == 0 {
		return Proposal{}
	}
	return Proposal{Changes: changes, Text: text}
}

// Where the drawing has a pin, other than on a net of two or more pins, which
// is told by the drawn net's number.
const (
	alone  = -1 // alone on its drawn net
	absent = -2 // not drawn
)

// listed is the intended net of a pin that the file lists as unconnected, and
// unwritten that of a pin the file doesn't have.
const (
	listed    = -1
	unwritten = -2
)

// wiring is one pin as the circuit writes it, or would write it, and where the
// drawing has what it means.
type wiring struct {
	pin  Pin
	net  int      // the intended net it is written on, listed or unwritten
	pins []wanted // the drawn pins it means
	at   int      // a drawn net of two or more pins, alone or absent
}

// acceptance works out one Proposal.
type acceptance struct {
	comparison
	before  Circuit
	want    []Part
	rows    map[string][]pinRow    // as Report.rows, with the new parts'
	records map[string]*graph.Node // the selected part of each new part
	unsaid  map[string]string      // by reference, the value of a new part that isn't written
	wired   []*wiring              // those the file has, in its order, then the new ones
	owner   map[drawnKey]*wiring   // the wiring that means a drawn pin
	graph   *graph.Graph
	blocked []string
}

func (a *acceptance) block(format string, args ...any) {
	a.blocked = append(a.blocked, fmt.Sprintf(format, args...))
}

// parts decides which parts the circuit would have, and their values.
func (a *acceptance) parts(lines map[string]string, broken map[string]bool) {
	a.records, a.unsaid = map[string]*graph.Node{}, map[string]string{}
	for _, p := range a.before.Parts {
		if !slices.Contains(a.drawn.parts, p.Ref) {
			continue
		}
		if drawn := a.drawn.value[p.Ref]; p.Value != "" && !sameValue(p.Value, drawn) {
			p.Value = drawn
		}
		a.want = append(a.want, p)
	}

	var added []string
	for i, ref := range a.drawn.parts {
		if _, ok := partOf(a.before, ref); ok || slices.Contains(a.drawn.parts[:i], ref) {
			continue
		}
		added = append(added, ref)
		if lines[ref] == "" {
			a.block("%s is new, and needs a line of the bill of materials", ref)
			continue
		}
		p := Part{Ref: ref, BOMLine: lines[ref]}
		j, fault := judgePart(p, a.graph, broken)
		if fault != "" {
			a.block("%s", fault)
			continue
		}
		// A chip's value in KiCad is often its name, and the file never names
		// the selected part.
		if value := a.drawn.value[ref]; value != "" {
			if _, ok := readQuantities(value); ok {
				p.Value = value
			} else {
				a.unsaid[ref] = value
			}
		}
		if j.byName {
			if a.rows == nil {
				a.rows = map[string][]pinRow{}
			}
			a.rows[ref], a.records[ref] = j.pins, j.part
		}
		a.want = append(a.want, p)
	}

	for _, ref := range slices.Sorted(maps.Keys(lines)) {
		if !slices.Contains(added, ref) {
			a.block("a BOM line is given for %s, which isn't a new part", ref)
		}
	}
}

// wirings finds where the drawing has each pin that the file writes, of the
// parts that stay.
func (a *acceptance) wirings() {
	add := func(pin Pin, net int) {
		if a.inBoth(pin.Part) {
			a.wire(pin, net, a.wants(pin))
		}
	}
	for i, n := range a.before.Nets {
		for _, pin := range n.Pins {
			add(pin, i)
		}
	}
	for _, pin := range a.before.Unconnected {
		add(pin, listed)
	}
}

// newWirings writes each drawn pin that the file doesn't have: by the record's
// name for a part whose pins go by name, and otherwise by number.
func (a *acceptance) newWirings() {
	for _, k := range a.drawn.pins {
		if _, ok := a.owner[k]; ok {
			continue
		}
		if _, ok := partOf(Circuit{Parts: a.want}, k.part); !ok {
			continue
		}
		rows, byName := a.rows[k.part]
		if !byName {
			pin := Pin{Part: k.part, Name: k.number}
			a.wire(pin, unwritten, []wanted{{key: k, label: pin.String(), drawn: true}})
			continue
		}
		name, inRecord := "", false
		for _, row := range rows {
			if row.pin == k.number {
				inRecord = true
				name = cmp.Or(name, row.name)
			}
		}
		if name == "" {
			lack := "doesn't list it"
			if inRecord {
				lack = "gives it no name"
			}
			a.block("%s's pin %s can't be written: %s's pins go by name, and the record of its selected part%s %s",
				k.part, k.number, k.part, a.recordOf(k.part), lack)
			continue
		}
		pin := Pin{Part: k.part, Name: name}
		_, cells, fault, _ := meaning(pin, rows, selectedRecord)
		if fault != "" {
			a.block("%s", fault)
			continue
		}
		var pins []wanted
		for _, cell := range cells {
			c := drawnKey{k.part, cell}
			if on := len(a.drawn.on[c]) > 0; on || isNumber(cell) {
				pins = append(pins, wanted{key: c, label: pin.String() + " (pin " + cell + ")", drawn: on})
			}
		}
		a.wire(pin, unwritten, pins)
	}
}

// recordOf names a part's selected record, when it is at hand.
func (a *acceptance) recordOf(ref string) string {
	part := a.records[ref]
	if part == nil {
		part = a.report.parts[ref].part
	}
	if part == nil {
		return ""
	}
	return ", " + part.ID + ","
}

// wire records a written pin and where the drawing has it. The file puts a
// name in one place, so it blocks a name whose pins aren't all there.
func (a *acceptance) wire(pin Pin, net int, pins []wanted) {
	w := &wiring{pin: pin, net: net, pins: pins, at: absent}
	a.wired = append(a.wired, w)
	var places []int
	var numbers []string
	twice := false
	for _, p := range pins {
		a.owner[p.key] = w
		numbers = append(numbers, p.key.number)
		place := absent
		if on := a.drawn.on[p.key]; len(on) > 1 {
			twice = true
			a.block("%s is on more than one net of the drawing, and the file puts a pin in one place", p.label)
		} else if len(on) == 1 {
			place = alone
			if len(a.drawn.nets[on[0]]) > 1 {
				place = on[0]
			}
		}
		if !slices.Contains(places, place) {
			places = append(places, place)
		}
	}
	switch {
	case twice || len(places) == 0:
	case slices.Max(places) < 0: // none is on a net
		w.at = slices.Max(places)
	case len(places) == 1:
		w.at = places[0]
	default:
		a.block("%s is pins %s, which the drawing doesn't have all in one place, and the file can't say that: a name means all its pins, on one net or unconnected",
			pin, words.AndList(numbers))
	}
}

// connect gives want its nets and unconnected pins. Intended nets and drawn
// nets of two or more pins are paired one to one, those that share most pins
// first. An intended net with no pair goes, and a drawn net with none becomes
// a new net.
func (a *acceptance) connect(want *Circuit) {
	paired := map[int]int{} // by intended net, its drawn net
	taken := map[int]bool{}
	type pair struct{ shared, net, drawn int }
	var pairs []pair
	for i := range a.before.Nets {
		shared := map[int]int{}
		for _, w := range a.wired {
			if w.net != i {
				continue
			}
			for _, p := range w.pins {
				for _, at := range a.drawn.on[p.key] {
					if len(a.drawn.nets[at]) > 1 {
						shared[at]++
					}
				}
			}
		}
		for at, n := range shared {
			pairs = append(pairs, pair{n, i, at})
		}
	}
	slices.SortFunc(pairs, func(x, y pair) int {
		return cmp.Or(cmp.Compare(y.shared, x.shared), cmp.Compare(x.net, y.net), cmp.Compare(x.drawn, y.drawn))
	})
	for _, p := range pairs {
		if _, ok := paired[p.net]; !ok && !taken[p.drawn] {
			paired[p.net], taken[p.drawn] = p.drawn, true
		}
	}

	// A net of one pin that the drawing has alone already matches.
	single := map[*wiring]bool{}
	for i, n := range a.before.Nets {
		var on []*wiring
		for _, w := range a.wired {
			if w.net == i {
				on = append(on, w)
			}
		}
		if len(n.Pins) == 1 && len(on) == 1 && len(on[0].pins) == 1 && on[0].at == alone {
			single[on[0]] = true
			want.Nets = append(want.Nets, n)
			continue
		}
		at, ok := paired[i]
		if !ok {
			continue
		}
		kept := Net{Name: n.Name}
		for _, w := range on {
			if w.at == at {
				kept.Pins = append(kept.Pins, w.pin)
			}
		}
		for _, w := range a.wired {
			if w.net != i && w.at == at {
				kept.Pins = append(kept.Pins, w.pin)
			}
		}
		want.Nets = append(want.Nets, kept)
	}

	var names []string
	for _, n := range a.before.Nets {
		names = append(names, n.Name)
	}
	for at, keys := range a.drawn.nets {
		if len(keys) < 2 || taken[at] {
			continue
		}
		var n Net
		for _, k := range keys {
			if w := a.owner[k]; w != nil && w.at == at && !slices.Contains(n.Pins, w.pin) {
				n.Pins = append(n.Pins, w.pin)
			}
		}
		if len(n.Pins) == 0 {
			continue
		}
		n.Name = newNetName(n.Pins[0], names)
		names = append(names, n.Name)
		want.Nets = append(want.Nets, n)
	}

	// A listed pin that isn't drawn stays listed; a net's pin that isn't drawn
	// goes.
	for _, w := range a.wired {
		if w.net == listed && w.at < 0 || w.net != listed && w.at == alone && !single[w] {
			want.Unconnected = append(want.Unconnected, w.pin)
		}
	}
}

// newNetName names a new net after its first pin, with a name none of names is.
func newNetName(first Pin, names []string) string {
	base := "NET_" + strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '_'
	}, first.String())
	name := base
	for i := 2; slices.Contains(names, name); i++ {
		name = base + "_" + strconv.Itoa(i)
	}
	return name
}

// say writes a sentence for each difference between the circuit before and
// after, so that nothing is written unsaid.
func (a *acceptance) say(after Circuit) []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }

	var gone []string
	for _, p := range a.before.Parts {
		now, ok := partOf(after, p.Ref)
		switch {
		case !ok:
			gone = append(gone, p.Ref)
			var connections []string
			for _, w := range wires(a.before) {
				switch {
				case w.pin.Part != p.Ref:
				case w.net == "":
					connections = append(connections, w.pin.String()+" listed as unconnected")
				default:
					connections = append(connections, w.pin.String()+" on net "+w.net)
				}
			}
			if len(connections) == 0 {
				add("lose %s, which has no connections", p.Ref)
			} else {
				add("lose %s and its connections: %s", p.Ref, words.AndList(connections))
			}
		case now.Value == p.Value:
		case now.Value == "":
			add("take away %s's value %s, as the drawing gives it none", p.Ref, p.Value)
		default:
			add("give %s value %s in place of %s", p.Ref, now.Value, p.Value)
		}
	}
	for _, p := range after.Parts {
		if _, ok := partOf(a.before, p.Ref); ok {
			continue
		}
		title := ""
		if line, err := a.graph.Lookup(p.BOMLine); err == nil {
			title = line.Fields.Text(fieldTitle)
		}
		value := ""
		switch {
		case p.Value != "":
			value = ", with the value " + p.Value
		case a.unsaid[p.Ref] != "":
			value = fmt.Sprintf("; its value in the drawing, %q, isn't written", a.unsaid[p.Ref])
		}
		add("add %s on BOM line %s (%q)%s", p.Ref, p.BOMLine, title, value)
	}

	// The pins of a part that goes are said with the part.
	lost := func(before, after []Pin) []string {
		stay := slices.DeleteFunc(slices.Clone(before), func(p Pin) bool { return slices.Contains(gone, p.Part) })
		return without(stay, after)
	}
	net := func(c Circuit, name string) (Net, bool) {
		i := slices.IndexFunc(c.Nets, func(n Net) bool { return n.Name == name })
		if i < 0 {
			return Net{}, false
		}
		return c.Nets[i], true
	}
	for _, n := range a.before.Nets {
		now, ok := net(after, n.Name)
		loses, gains := lost(n.Pins, now.Pins), without(now.Pins, n.Pins)
		switch {
		case !ok && len(loses) == 0:
			add("remove net %s", n.Name)
		case !ok:
			add("remove net %s, which loses %s", n.Name, words.AndList(loses))
		case len(loses) > 0 && len(gains) > 0:
			add("net %s: lose %s and gain %s", n.Name, words.AndList(loses), words.AndList(gains))
		case len(loses) > 0:
			add("net %s: lose %s", n.Name, words.AndList(loses))
		case len(gains) > 0:
			add("net %s: gain %s", n.Name, words.AndList(gains))
		}
	}
	for _, n := range after.Nets {
		if _, ok := net(a.before, n.Name); !ok {
			add("add net %s with %s; the name is sparky's own, for you to rename",
				n.Name, words.AndList(without(n.Pins, nil)))
		}
	}
	if pins := without(after.Unconnected, a.before.Unconnected); len(pins) > 0 {
		add("list %s as unconnected", words.AndList(pins))
	}
	if pins := lost(a.before.Unconnected, after.Unconnected); len(pins) > 0 {
		add("no longer list %s as unconnected", words.AndList(pins))
	}
	return out
}
