package extraction

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/number"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/suggest"
	"github.com/andycondon/loremason/internal/words"
)

// entryKinds gives, for each field of the file that lists entries, what one of
// its entries is called and the field that names it.
var entryKinds = map[string]struct{ called, namedBy string }{
	"ratings": {"rating", "item"},
	"package": {"package entry", "item"},
	"pinout":  {"pin", "name"},
	"errata":  {"erratum", "id"},
}

// entryName is what an error calls the entry at index i of its list: its kind,
// its place from 1, and its name when it has one.
func entryName(called string, i int, name string) string {
	if name = words.OneLine(name); name != "" {
		return fmt.Sprintf("%s %d (%s)", called, i+1, name)
	}
	return fmt.Sprintf("%s %d", called, i+1)
}

var (
	readWays       = []string{"text", "image", "check"}
	decimalMarkers = []string{"point", "comma"}
)

// Check reports whether the file is complete and right enough to write a part
// record from; t is the part type. It returns nil, or an error giving every
// fault on its own line, each naming the entry it is in. Text that is only
// white space counts as none. It never converts or mends a value.
func (f *File) Check(t *registry.Type) error {
	var c checker
	c.top(f, t)
	for i, r := range f.Ratings {
		c.rating(entryName(entryKinds["ratings"].called, i, r.Item), r)
	}
	for i, p := range f.Package {
		e := c.entry(entryName(entryKinds["package"].called, i, p.Item), p.Source,
			fields{"item": p.Item, "value": p.Value})
		e.need("item", "value")
	}
	for i, p := range f.Pinout {
		e := c.entry(entryName(entryKinds["pinout"].called, i, p.Name), p.Source,
			fields{"pin": p.Pin, "name": p.Name, "function": p.Function})
		e.need("name")
	}
	for i, x := range f.Errata {
		e := c.entry(entryName(entryKinds["errata"].called, i, x.ID), x.Source,
			fields{"id": x.ID, "summary": x.Summary, "applies_to": x.AppliesTo, "workaround": x.Workaround})
		e.need("summary")
	}
	return errors.Join(c.faults...)
}

type checker struct{ faults []error }

// fields is the text of each field a judged or unsettled item can be about.
type fields map[string]string

// entry is what is being checked: an entry, or the top of the file, whose name
// is "".
type entry struct {
	c      *checker
	name   string
	fields fields
}

func (e entry) fault(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if e.name != "" {
		msg = e.name + ": " + msg
	}
	e.c.faults = append(e.c.faults, errors.New(msg))
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func (e entry) need(names ...string) {
	for _, name := range names {
		if blank(e.fields[name]) {
			e.fault("no %s", name)
		}
	}
}

func (c *checker) top(f *File, t *registry.Type) {
	e := entry{c: c, fields: fields{"summary": f.Summary, "title_words": f.Part.TitleWords}}
	for _, r := range []struct{ field, value, why string }{
		{"part.manufacturer", f.Part.Manufacturer, "who makes the part"},
		{"part.part_number", f.Part.PartNumber, "the maker's number for it"},
		{"part.title_words", f.Part.TitleWords, "the words of the part's title after its number"},
		{"summary", f.Summary, "what the part is, in a few sentences"},
		{"datasheet.artifact", f.Datasheet.Artifact, "the ID of the datasheet's artifact"},
	} {
		if blank(r.value) {
			e.fault("no %s: %s", r.field, r.why)
		}
	}
	allowed := t.Values("lifecycle")
	if v := f.Part.Lifecycle; !blank(v) && !slices.Contains(allowed, v) {
		e.fault("part.lifecycle is `%s`; a part's is %s%s", v, words.OrList(allowed), suggest.Hint(suggest.Near(v, allowed)))
	}
	if v := f.Datasheet.DecimalMarker; !blank(v) && !slices.Contains(decimalMarkers, v) {
		e.fault("datasheet.decimal_marker is `%s`, not %s or null", v, strings.Join(decimalMarkers, ", "))
	}
	e.notes(f.Judged, f.Unsettled)
}

func (c *checker) rating(name string, r Rating) {
	numbers := []struct{ field, text string }{
		{"min", r.Min}, {"typ", r.Typ}, {"nom", r.Nom}, {"max", r.Max}, {"unlabelled", r.Unlabelled},
	}
	e := c.entry(name, r.Source, fields{
		"item": r.Item, "min": r.Min, "typ": r.Typ, "nom": r.Nom, "max": r.Max, "unlabelled": r.Unlabelled,
		"unit": r.Unit, "statement": r.Statement, "condition": r.Condition, "note": r.Note,
	})
	e.need("item")
	hasValue := false
	for _, n := range numbers {
		hasValue = hasValue || !blank(n.text)
	}
	switch {
	case blank(r.Statement) && !hasValue:
		e.fault("neither a value (min, typ, nom, max or unlabelled) nor a statement")
	case !blank(r.Statement) && (hasValue || !blank(r.Unit)):
		e.fault("a statement stands alone, with no min, typ, nom, max, unlabelled or unit beside it")
	}
	for _, n := range numbers {
		held := false
		for _, found := range number.AllWritten(n.text) {
			switch {
			case found.Held:
				held = true
			case !number.InOneForm(found.Text):
				e.fault("%s `%s` isn't in the form of a number: digits, or digits, a point and digits; "+
					"one that can't be read safely is held, with a ? straight after it", n.field, found.Text)
			}
		}
		if !held {
			continue
		}
		if !slices.ContainsFunc(r.Unsettled, func(u Unsettled) bool { return u.In == n.field }) {
			e.fault("%s holds a held number and no unsettled item is for it", n.field)
		}
		// A blank or unknown read_from is already a fault.
		if slices.Contains(readWays, r.ReadFrom) && r.ReadFrom != "check" {
			e.fault("%s holds a held number, so read_from is check, not %s", n.field, r.ReadFrom)
		}
	}
}

// entry checks what every entry has, and returns it to check the rest of.
func (c *checker) entry(name string, s Source, f fields) entry {
	e := entry{c: c, name: name, fields: f}
	if s.Page < 1 {
		e.fault("no page: give the PDF page it was read from, counted from 1")
	}
	switch {
	case blank(s.ReadFrom):
		e.fault("no read_from: %s", words.OrList(readWays))
	case !slices.Contains(readWays, s.ReadFrom):
		e.fault("read_from is `%s`, not %s", s.ReadFrom, words.OrList(readWays))
	}
	e.notes(s.Judged, s.Unsettled)
	return e
}

// notes checks the judged and unsettled items beside some fields.
func (e entry) notes(judged []Judged, unsettled []Unsettled) {
	names := func(note, in string) bool {
		if !blank(e.fields[in]) {
			return true
		}
		e.fault("%s is in `%s`, which names no field with text beside it", note, in)
		return false
	}
	for i, j := range judged {
		note := fmt.Sprintf("judged item %d", i+1)
		names(note, j.In)
		if blank(j.Reading) {
			e.fault("%s has no reading", note)
		}
		if blank(j.Reason) {
			e.fault("%s has no reason", note)
		}
	}
	for i, u := range unsettled {
		note := fmt.Sprintf("unsettled item %d", i+1)
		if names(note, u.In) && !slices.ContainsFunc(number.AllWritten(e.fields[u.In]), func(n number.Written) bool { return n.Held }) {
			e.fault("%s is in %s, which holds no held number (a ? straight after it)", note, u.In)
		}
		readings := 0
		for _, r := range u.Readings {
			if !blank(r) {
				readings++
			}
		}
		if readings < 2 {
			e.fault("%s needs two readings", note)
		}
		if blank(u.LookedAt) {
			e.fault("%s has no looked_at", note)
		}
	}
}
