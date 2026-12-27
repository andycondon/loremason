// Package margin is the chain record type's code: the names of its fields and
// roles, the reading of a chain and the part records it cites (chain.go,
// ratings.go), quantities with units (quantity.go), the one form a number is
// read in (number.go), the check over them (check.go), and the rule for a
// load's total across two rails (total.go). It reads only records. The design is in docs/context-graph/.
package margin

import (
	"errors"
	"fmt"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/record"
)

// The chain type's names: the type, its fields, an element's fields and the
// keys of a value. TestFieldsAgreeWithTheSchema keeps them in step with
// packs/sparky/schema/chain.json.
const (
	chainType = "chain"

	fieldCurrent  = "current"
	fieldAccepts  = "accepts"
	fieldElements = "elements"

	fieldRole          = "role"
	fieldPart          = "part"
	fieldVoltage       = "voltage"
	fieldResistance    = "resistance"
	fieldDrop          = "drop"
	fieldCurrentRating = "current_rating"
	fieldTotal         = "total"
	fieldOtherRail     = "other_rail"

	keyValue     = "value"
	keyRating    = "rating"
	keyCondition = "condition"
	keySource    = "source"
)

// Role is what an element does in the chain. The zero value is a role that is
// missing or unknown.
type Role int

const (
	Supply Role = iota + 1
	Series
	Load
)

// roleNames are the words the chain writes for each role.
var roleNames = map[Role]string{Supply: "supply", Series: "series", Load: "load"}

// String returns the word the chain writes, or "" for the zero Role.
func (r Role) String() string { return roleNames[r] }

// roleOf reads a role as written; it is the zero Role for anything else.
func roleOf(s string) Role {
	for r, name := range roleNames {
		if name == s {
			return r
		}
	}
	return 0
}

// fieldUnit returns the unit a chain field is written in: voltage, total and
// drop in volts, resistance in ohms, current and current_rating in amps. It is 0
// for any other field.
func fieldUnit(field string) Unit {
	switch field {
	case fieldVoltage, fieldTotal, fieldDrop:
		return Volt
	case fieldResistance:
		return Ohm
	case fieldCurrentRating, fieldCurrent:
		return Amp
	}
	return 0
}

// Chain is a chain record as the check reads it.
type Chain struct {
	Node     *graph.Node
	Current  Cited     // Raw as written; Source is the chain itself
	Accepts  []string  // the conditions the design accepts, spaces evened out
	Elements []Element // in file order
	// Linked holds the chains the elements name as their other rail, by ID. It
	// is nil when no element names one, and in a chain that is itself linked.
	Linked map[string]LinkedChain
}

// LinkedChain is a chain another one links to: the chain as read, or Err, why
// it couldn't be.
type LinkedChain struct {
	Chain Chain
	Err   error
}

// Element is one entry of the chain.
type Element struct {
	Node *graph.Node // the entry
	Role Role        // Supply, Series or Load; zero when the role is missing or unknown
	Part *graph.Node // the linked record, nil when none; may be of another type

	OtherRail *graph.Node // the record other_rail links to, nil when it has none; may be of another type

	Voltage, Total, Resistance, Drop, CurrentRating *Cited // nil when the entry has none
}

// Name is how a message names the element: its local ID and title, such as
// "e4 (Buffer)".
func (e Element) Name() string {
	return fmt.Sprintf("%s (%s)", e.Node.Local, e.Title())
}

// Title is the entry's title.
func (e Element) Title() string { return e.Node.Fields.Text("title") }

// Given returns the values the entry has, in field order (voltage, total,
// resistance, drop, current_rating), for the Needs check.
func (e Element) Given() []*Cited {
	var out []*Cited
	for _, c := range []*Cited{e.Voltage, e.Total, e.Resistance, e.Drop, e.CurrentRating} {
		if c != nil {
			out = append(out, c)
		}
	}
	return out
}

// Cited is one value as the chain writes it.
type Cited struct {
	Field     string   // voltage, total, resistance, drop, current_rating or current
	Raw       string   // the value as written, such as 30 mohm
	Quantity  Quantity // zero when Raw doesn't parse; Err says why
	Err       error
	Rating    string // the Item of the part row it cites; "" for a stated value
	Condition string // the condition it cites
	Source    string // where a stated value comes from; for the chain's current, the chain's ID
}

// cited builds a Cited from the text Raw, parsing it.
func cited(field, raw string) *Cited {
	c := &Cited{Field: field, Raw: raw}
	c.Quantity, c.Err = ParseQuantity(raw)
	return c
}

// collapse evens out a cell's or name's spaces; case is kept.
func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// citedField reads the value a map holds under field, nil when it has none.
func citedField(m record.Map, field string) *Cited {
	v, ok := m.Get(field)
	if !ok {
		return nil
	}
	vm, ok := v.Map()
	if !ok {
		c := &Cited{Field: field}
		c.Err = errors.New("isn't written as {value: …}")
		return c
	}
	c := cited(field, vm.Text(keyValue))
	c.Rating = vm.Text(keyRating)
	c.Condition = vm.Text(keyCondition)
	c.Source = vm.Text(keySource)
	return c
}

// Find resolves name (an ID or alias, through Graph.Lookup) to a chain. It
// refuses, saying which and what to run: an unknown name, a record that isn't a
// chain (an element's ID names its chain), and a chain whose file is in broken
// (the files check.Result.Broken names). A part with errors doesn't block the
// run: its rows are read as they are. Refusing a broken chain file is what
// guarantees the schema held: every role is a known word or missing, and every
// value is a map.
//
// It also reads each chain an element links to with other_rail, into
// Chain.Linked, by the same rules; one it refuses has its error there, and the
// chain asked for is still read. It follows no link of a linked chain.
func Find(g *graph.Graph, name string, broken map[string]bool) (Chain, error) {
	n, err := g.Lookup(name)
	if err != nil {
		return Chain{}, err
	}
	c, err := read(n, name, broken)
	if err != nil {
		return Chain{}, err
	}
	for _, e := range c.Elements {
		if e.OtherRail == nil {
			continue
		}
		if c.Linked == nil {
			c.Linked = map[string]LinkedChain{}
		}
		var l LinkedChain
		l.Chain, l.Err = read(e.OtherRail, e.OtherRail.ID, broken)
		c.Linked[e.OtherRail.ID] = l
	}
	return c, nil
}

// read reads the chain at n, which the caller named name, refusing it as Find
// says. It leaves Linked nil.
func read(n *graph.Node, name string, broken map[string]bool) (Chain, error) {
	if n.IsSubrecord() {
		if rec := n.Record(); rec.Kind.Name == chainType {
			return Chain{}, fmt.Errorf("`%s` is an element of %s; run `sparky margin %s`", name, rec.ID, rec.ID)
		}
	}
	if n.Kind.Name != chainType {
		return Chain{}, fmt.Errorf("%s is a %s, not a chain; `sparky margin` takes a chain", n.ID, n.Kind.Name)
	}
	if n.File.Record == nil || broken[n.File.Path] {
		return Chain{}, fmt.Errorf("%s has errors; fix them first (see `mason validate`)", n.File.Path)
	}
	c := Chain{Node: n, Current: *cited(fieldCurrent, n.Fields.Text(fieldCurrent))}
	c.Current.Source = n.ID
	if v, ok := n.Fields.Get(fieldAccepts); ok {
		for _, item := range v.Items() {
			if s, ok := item.Scalar(); ok {
				c.Accepts = append(c.Accepts, collapse(s))
			}
		}
	}
	for _, en := range n.Entries(fieldElements) {
		e := Element{
			Node:          en,
			Role:          roleOf(en.Fields.Text(fieldRole)),
			Voltage:       citedField(en.Fields, fieldVoltage),
			Total:         citedField(en.Fields, fieldTotal),
			Resistance:    citedField(en.Fields, fieldResistance),
			Drop:          citedField(en.Fields, fieldDrop),
			CurrentRating: citedField(en.Fields, fieldCurrentRating),
		}
		if edges := en.Links(fieldPart); len(edges) > 0 {
			e.Part = edges[0].Target
		}
		if edges := en.Links(fieldOtherRail); len(edges) > 0 {
			e.OtherRail = edges[0].Target
		}
		c.Elements = append(c.Elements, e)
	}
	return c, nil
}
