package circuit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/words"
)

// Compare holds the drawing against the intended circuit of a Report, and
// returns one sentence for each difference: the parts that are in only one of
// the two, then the values, then the nets and the pins listed as unconnected,
// each in the file's order, then the drawn pins that the circuit doesn't
// mention. It returns none when they match. It is for a Report
// without Faults only: what a faulted pin means isn't known.
//
// They match when both have the same parts, the pins of each intended net are
// exactly the pins of one drawn net, each pin listed as unconnected is alone on
// its drawn net or isn't drawn, and every drawn pin is on an intended net or
// listed, and each part to which the circuit gives a value has that value in the
// drawing, however it is written. Net names of the drawing aren't compared, nor
// is the value of a part to which the circuit gives none.
//
// A pin written by number is the drawn pin of that number. A name stands for
// the Pin cells of the record's rows with that name. A cell that is a number
// has to be drawn. Another cell, such as `SWD`, counts when the drawing has a
// pin of exactly that number; when it hasn't, it is left out if another cell of
// the name counts.
func Compare(r Report, d Drawing) []string {
	c := comparison{report: r, drawn: readDrawn(d), labels: map[drawnKey]string{}}
	c.parts()
	c.values()
	nets := make([][]wanted, len(r.Circuit.Nets))
	for i, n := range r.Circuit.Nets {
		for _, pin := range n.Pins {
			nets[i] = append(nets[i], c.wants(pin)...)
		}
	}
	var unconnected []wanted
	for _, pin := range r.Circuit.Unconnected {
		unconnected = append(unconnected, c.wants(pin)...)
	}
	c.nets(nets)
	c.unconnected(unconnected)
	c.unmentioned()
	return c.said
}

// drawnKey is a pin as the drawing tells it apart.
type drawnKey struct{ part, number string }

// drawn is the drawing, looked up by pin.
type drawn struct {
	parts []string
	value map[string]string  // by reference
	nets  [][]drawnKey       // each pin once on a net
	on    map[drawnKey][]int // the nets a pin is on; KiCad may give a number on two
	pins  []drawnKey         // each pin once, in the drawing's order
}

func readDrawn(d Drawing) drawn {
	out := drawn{value: map[string]string{}, on: map[drawnKey][]int{}}
	for _, p := range d.Parts {
		out.parts = append(out.parts, p.Ref)
		out.value[p.Ref] = p.Value
	}
	for i, net := range d.Nets {
		var keys []drawnKey
		for _, p := range net {
			k := drawnKey{p.Part, p.Number}
			if slices.Contains(keys, k) {
				continue
			}
			keys = append(keys, k)
			if len(out.on[k]) == 0 {
				out.pins = append(out.pins, k)
			}
			out.on[k] = append(out.on[k], i)
		}
		out.nets = append(out.nets, keys)
	}
	return out
}

// wanted is one pin that the intended circuit means by what it writes.
type wanted struct {
	key   drawnKey
	label string // how a sentence names it
	drawn bool
}

type comparison struct {
	report Report
	drawn  drawn
	labels map[drawnKey]string // how the circuit's own writing names a pin
	said   []string
}

func (c *comparison) say(parts ...string) {
	c.said = append(c.said, strings.Join(parts, ""))
}

func (c *comparison) parts() {
	var intended []string
	for _, p := range c.report.Circuit.Parts {
		intended = append(intended, p.Ref)
		if !slices.Contains(c.drawn.parts, p.Ref) {
			c.say(p.Ref, " is missing from the drawing")
		}
	}
	for i, ref := range c.drawn.parts {
		if !slices.Contains(intended, ref) && !slices.Contains(c.drawn.parts[:i], ref) {
			c.say(ref, " is missing from the intended circuit")
		}
	}
}

// values says which parts have another value in the drawing than the circuit
// gives them.
func (c *comparison) values() {
	for _, p := range c.report.Circuit.Parts {
		drawn := c.drawn.value[p.Ref]
		if p.Value == "" || !c.inBoth(p.Ref) || sameValue(p.Value, drawn) {
			continue
		}
		intended := fmt.Sprintf("%s's value is %q in the intended circuit", p.Ref, p.Value)
		if drawn == "" {
			c.say(intended, ", and the drawing gives it none")
		} else {
			c.say(intended, fmt.Sprintf(" and %q in the drawing", drawn))
		}
	}
}

// inBoth reports whether the part is in the circuit and in the drawing. The
// pins of any other part aren't judged: the part itself is the difference.
func (c *comparison) inBoth(ref string) bool {
	return slices.Contains(c.drawn.parts, ref) &&
		slices.ContainsFunc(c.report.Circuit.Parts, func(p Part) bool { return p.Ref == ref })
}

// wants returns the pins that a written pin stands for, none when its part
// isn't in the drawing. A name with no cell that counts gives one pin that
// isn't drawn.
func (c *comparison) wants(pin Pin) []wanted {
	if !c.inBoth(pin.Part) {
		return nil
	}
	written := pin.String()
	want := func(number, label string) wanted {
		k := drawnKey{pin.Part, number}
		if _, ok := c.labels[k]; !ok {
			c.labels[k] = label
		}
		return wanted{key: k, label: label, drawn: len(c.drawn.on[k]) > 0}
	}
	if _, byName := c.report.rows[pin.Part]; !byName {
		return []wanted{want(pin.Name, written)}
	}
	var out []wanted
	for _, cell := range c.report.cells[writtenPin{pin.Part, pin.Name}] {
		if isNumber(cell) || len(c.drawn.on[drawnKey{pin.Part, cell}]) > 0 {
			out = append(out, want(cell, written+" (pin "+cell+")"))
		}
	}
	if len(out) == 0 {
		return []wanted{{key: drawnKey{part: pin.Part}, label: written}}
	}
	return out
}

// label names a drawn pin: as the circuit writes it, or else as the part's
// record does.
func (c *comparison) label(k drawnKey) string {
	if l, ok := c.labels[k]; ok {
		return l
	}
	rows, byName := c.report.rows[k.part]
	if !byName {
		return k.part + "." + k.number
	}
	listed := false
	for _, row := range rows {
		if row.pin != k.number {
			continue
		}
		if row.name != "" {
			return k.part + "." + row.name + " (pin " + k.number + ")"
		}
		listed = true
	}
	if listed {
		return k.part + "'s pin " + k.number
	}
	return k.part + "'s pin " + k.number + ", which its part record doesn't list"
}

// nets says what differs on each intended net. A net's drawn pins may be split
// over drawn nets: those apart from the largest group are off the net, and all
// of them when no group is largest. Nets whose largest groups are on one drawn
// net are joined, and the sentence for the join names the pins on that net.
// What is said of a net ends with the pins of other nets that the drawing puts
// on the drawn net of its largest group.
func (c *comparison) nets(nets [][]wanted) {
	home := make([]int, len(nets)) // the drawn net of each net's largest group, or -1
	said := make([][]string, len(nets))
	for i, pins := range nets {
		name := c.report.Circuit.Nets[i].Name
		var missing, twice, apart []string
		var on []int // the drawn nets that hold the net's pins
		groups := map[int][]wanted{}
		var seen []drawnKey
		for _, p := range pins {
			switch {
			case !p.drawn:
				missing = append(missing, p.label)
			case slices.Contains(seen, p.key):
			case len(c.drawn.on[p.key]) > 1:
				seen = append(seen, p.key)
				twice = append(twice, p.label)
			default:
				seen = append(seen, p.key)
				at := c.drawn.on[p.key][0]
				if groups[at] == nil {
					on = append(on, at)
				}
				groups[at] = append(groups[at], p)
			}
		}

		home[i] = -1
		most := 0
		for _, at := range on {
			switch n := len(groups[at]); {
			case n > most:
				most, home[i] = n, at
			case n == most:
				home[i] = -1
			}
		}
		for _, at := range on {
			if at != home[i] {
				for _, p := range groups[at] {
					apart = append(apart, p.label)
				}
			}
		}

		if len(missing) > 0 {
			said[i] = append(said[i], "net "+name+": the drawing has no pin "+words.AndList(missing))
		}
		if len(twice) > 0 {
			said[i] = append(said[i], "net "+name+": the drawing has "+words.AndList(twice)+" on more than one net")
		}
		switch {
		case len(on) < 2:
		case home[i] < 0:
			said[i] = append(said[i], "net "+name+": the drawing doesn't connect "+words.AndList(apart)+" as one net")
		default:
			said[i] = append(said[i], "net "+name+": the drawing leaves "+words.AndList(apart)+" off the net")
		}
	}

	for i := range nets {
		c.said = append(c.said, said[i]...)
		if home[i] < 0 || slices.Contains(home[:i], home[i]) {
			continue
		}
		var names, pins []string
		for j := i; j < len(nets); j++ {
			if home[j] != home[i] {
				continue
			}
			names = append(names, c.report.Circuit.Nets[j].Name)
			for _, p := range nets[j] {
				// A pin that is elsewhere has a sentence of its own.
				at := c.drawn.on[p.key]
				if len(at) == 1 && at[0] == home[j] && !slices.Contains(pins, p.label) {
					pins = append(pins, p.label)
				}
			}
		}
		subject, on := "net "+names[0], "it"
		if len(names) > 1 {
			c.say("the drawing joins nets ", words.AndList(names), ", with the pins ", words.AndList(pins))
			subject, on = "nets "+words.AndList(names), "them"
		}
		if others := c.strays(nets, home, home[i]); len(others) > 0 {
			c.say(subject, ": the drawing also puts ", words.AndList(others), " on ", on, ", which the intended circuit has elsewhere")
		}
	}
}

// strays names the pins on a drawn net that are only there and are of no
// intended net whose largest group is there. home gives that drawn net for each
// intended net.
func (c *comparison) strays(nets [][]wanted, home []int, drawnNet int) []string {
	var seen []drawnKey
	for i, pins := range nets {
		if home[i] == drawnNet {
			for _, p := range pins {
				seen = append(seen, p.key)
			}
		}
	}
	var out []string
	for _, pins := range nets {
		for _, p := range pins {
			at := c.drawn.on[p.key]
			if len(at) == 1 && at[0] == drawnNet && !slices.Contains(seen, p.key) {
				seen = append(seen, p.key)
				out = append(out, p.label)
			}
		}
	}
	return out
}

// unconnected says which pins listed as unconnected the drawing connects.
func (c *comparison) unconnected(pins []wanted) {
	for _, p := range pins {
		if !p.drawn {
			continue
		}
		var others []string
		var seen []drawnKey
		for _, at := range c.drawn.on[p.key] {
			for _, k := range c.drawn.nets[at] {
				if k != p.key && !slices.Contains(seen, k) {
					seen = append(seen, k)
					others = append(others, c.label(k))
				}
			}
		}
		if len(others) > 0 {
			c.say(p.label, " is listed as unconnected, and the drawing connects it to ", words.AndList(others))
		}
	}
}

// unmentioned says which drawn pins the circuit puts on no net and doesn't list
// as unconnected. Writing a pin gave it a label.
func (c *comparison) unmentioned() {
	for _, k := range c.drawn.pins {
		if _, ok := c.labels[k]; !ok && c.inBoth(k.part) {
			c.say(c.label(k), ": the intended circuit neither puts this drawn pin on a net nor lists it as unconnected")
		}
	}
}
