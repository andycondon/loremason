// Package retitle works out a part record's title when its part is read again:
// it keeps the filed words, writes the numbers in the one form and corrects a
// rating that the new reading gives differently.
package retitle

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/andycondon/loremason/internal/number"
	"github.com/andycondon/loremason/internal/ratingcell"
	"github.com/andycondon/loremason/internal/wording"
	"github.com/andycondon/loremason/internal/words"
)

// Unsettled is a rating in a title that a person must settle: its text as the
// title gives it, with its unit, and why it can't be told.
type Unsettled struct{ Text, Why string }

// Row is a filed row as a title is compared with it.
type Row struct {
	Item   string
	Value  string   // its Value cell, "" for a row that has none
	Others []string // its other cells
	Read   *string  // the Value of the new row it is paired with, if any
}

// Part is what a filed title is compared with: the filed record and the new
// reading of its part.
type Part struct {
	Number   string   // the part number
	Rows     []Row    // the filed rows
	Packages []string // the Value cells of the package's facts, filed and new
	Text     []string // the filed text outside the rows that may repeat a rating
}

// Title is the filed title with only its numbers changed: each to the form the
// record takes, and a rating that the new reading gives differently to the new
// value. unsure has each rating that can't be told, in title order. It keeps
// its value. A number with white space in it that could be one number or two,
// with no filed row to say which, is one of those and stays as written.
func (p Part) Title(filed string) (title string, unsure []Unsettled) {
	c := newTitleContext(p, filed)
	done := 0
	for _, q := range c.ratings {
		texts, why := c.settle(q)
		if why != "" {
			texts = make([]string, len(q.Figures))
			for i, f := range q.Figures {
				texts[i] = f.Raw
				if !q.MayName {
					texts[i] = wording.OneFormIfSure(f)
				}
			}
		}
		title += filed[done:q.Start]
		from := len(title)
		done = q.Start
		for i, f := range q.Figures {
			title += filed[done:f.At] + texts[i]
			done = f.At + len(f.Raw)
		}
		title += filed[done:q.End]
		done = q.End
		if why != "" {
			unsure = append(unsure, Unsettled{Text: title[from:], Why: why})
		}
	}
	return title + filed[done:], unsure
}

// ---- what a Value cell gives ----

// value is one thing a Value cell says, under its label. It is no quantity
// when ok is false.
type value struct {
	wording.Quantity
	label ratingcell.Label
	bound string
	ok    bool
}

// cellValues reads a Value cell. Its notes in brackets are no values.
func cellValues(cell string) []value {
	var out []value
	for _, c := range ratingcell.Claims(cell) {
		if c.Kind == ratingcell.Note {
			continue
		}
		v := value{label: c.Label}
		text := strings.TrimLeft(c.Text, "<>≤≥~ ")
		v.bound = strings.ReplaceAll(c.Text[:len(c.Text)-len(text)], " ", "")
		if found := wording.Quantities(text, nil); len(found) > 0 && found[0].Start == 0 && !found[0].InWords {
			q := found[0]
			last := q.Figures[len(q.Figures)-1]
			rest := strings.TrimSpace(strings.TrimPrefix(text[last.At+len(last.Raw):], "?"))
			if (number.Find(rest, 0) == nil || wording.IsArea(rest)) &&
				!ratingcell.HasLabel(rest) {
				v.Quantity, v.ok = q, true
				v.Unit = wording.NormUnit(rest)
			}
		}
		out = append(out, v)
	}
	return out
}

// ---- the title ----

// filedRow is a filed row with what its Value gives.
type filedRow struct {
	Row
	values []value
}

type titleContext struct {
	part    Part
	rows    []filedRow
	units   []string
	ratings []wording.Quantity // the title's, in order
}

func newTitleContext(p Part, filed string) titleContext {
	c := titleContext{part: p}
	for _, w := range p.Rows {
		r := filedRow{Row: w, values: cellValues(w.Value)}
		c.rows = append(c.rows, r)
		for _, v := range r.values {
			if v.ok && v.Unit != "" && !slices.Contains(c.units, v.Unit) {
				c.units = append(c.units, v.Unit)
			}
		}
	}

	names := partNumberSpans(filed, p.Number)
	codes := c.packageCodes()
	for _, found := range wording.Quantities(masked(filed, names), c.units) {
		for _, q := range c.byRows(found) {
			if len(q.Figures) == 1 && q.Unit == "" && slices.Contains(codes, q.Figures[0].Raw) {
				continue
			}
			c.ratings = append(c.ratings, q)
		}
	}
	return c
}

// rowsGive reports whether a filed row gives the number as a value, with this
// unit.
func (c titleContext) rowsGive(f wording.Figure, unit string) bool {
	return slices.ContainsFunc(c.rows, func(r filedRow) bool {
		return slices.ContainsFunc(r.values, func(v value) bool { return v.ok && v.Gives(f, unit) })
	})
}

// byRows lets the filed rows say whether each number of a title's quantity
// with white space in it is one number or two. The quantity is split there
// when they give only what follows the space, and the number is marked when
// they give both readings or neither.
func (c titleContext) byRows(q wording.Quantity) []wording.Quantity {
	for i, f := range q.Figures {
		first, after, ok := wording.CutSpaced(f.Raw)
		if !ok {
			continue
		}
		second := wording.Figure{Raw: f.Raw[after:], At: f.At + after, Held: f.Held}
		whole, rest := c.rowsGive(f, q.Unit), c.rowsGive(second, q.Unit)
		switch {
		case whole == rest:
			q.Figures[i].Either = true
		case rest:
			head, next := q, q
			head.Figures = append(slices.Clone(q.Figures[:i]), wording.Figure{Sign: f.Sign, Raw: first, At: f.At})
			head.Unit, head.End = "", f.At+len(first)
			next.Figures = append([]wording.Figure{second}, q.Figures[i+1:]...)
			next.Start = second.At
			return append([]wording.Quantity{head}, c.byRows(next)...)
		}
	}
	return []wording.Quantity{q}
}

// masked is the title with everything up to the end of the part number, and
// the part number anywhere else, as marks of the same length, so that no
// number of it is read or shares a unit with one outside it.
func masked(title string, names [][2]int) string {
	out := []byte(title)
	for i, n := range names {
		if i == 0 {
			n[0] = 0
		}
		for k := n[0]; k < n[1]; k++ {
			out[k] = ';'
		}
	}
	return string(out)
}

// partNumberSpans gives where the part number stands in the title, case and
// white space aside, and not as part of a longer number.
func partNumberSpans(title, partNumber string) [][2]int {
	want := []rune(strings.ToLower(words.Unspaced(partNumber)))
	if len(want) == 0 {
		return nil
	}
	var have []rune
	var at []int
	for i, r := range title {
		if !unicode.IsSpace(r) {
			have, at = append(have, unicode.ToLower(r)), append(at, i)
		}
	}
	var out [][2]int
	for i := 0; i+len(want) <= len(have); i++ {
		if !slices.Equal(have[i:i+len(want)], want) {
			continue
		}
		start := at[i]
		last := at[i+len(want)-1]
		end := last + utf8.RuneLen([]rune(title[last:])[0])
		before, _ := utf8.DecodeLastRuneInString(title[:start])
		after, _ := utf8.DecodeRuneInString(title[end:])
		if unicode.IsDigit(want[0]) && unicode.IsDigit(before) || unicode.IsDigit(want[len(want)-1]) && unicode.IsDigit(after) {
			continue
		}
		out = append(out, [2]int{start, end})
	}
	return out
}

var packageCode = regexp.MustCompile(`^\d{4,5}$`)

// packageCodes gives the codes, such as 0603, that a Package row gives, filed
// or new.
func (c titleContext) packageCodes() []string {
	var out []string
	for _, cell := range c.part.Packages {
		for _, v := range cellValues(cell) {
			if v.ok && v.Unit == "" && len(v.Figures) == 1 && packageCode.MatchString(v.Figures[0].Raw) {
				out = append(out, v.Figures[0].Raw)
			}
		}
	}
	return out
}

// settle gives the text each number of a title's rating takes, or why it
// can't be told.
func (c titleContext) settle(q wording.Quantity) (texts []string, why string) {
	if slices.ContainsFunc(q.Figures, func(f wording.Figure) bool { return f.Held }) {
		return nil, "the title holds it as not settled"
	}
	if slices.ContainsFunc(q.Figures, func(f wording.Figure) bool { return f.Either && c.rowsGive(f, q.Unit) }) {
		return nil, "it can be read as one number or two, and filed rows give both"
	}
	switch {
	case q.MayName:
		return nil, "it may be part of a name"
	case q.InWords:
		return nil, "its unit is spelled out, which isn't compared with a symbol"
	}
	var found []*filedRow
	for i := range c.rows {
		r := &c.rows[i]
		if !slices.ContainsFunc(q.Figures, func(f wording.Figure) bool {
			return !slices.ContainsFunc(r.values, func(v value) bool { return v.ok && v.Gives(f, q.Unit) })
		}) {
			found = append(found, r)
		}
	}
	switch {
	case len(found) == 0:
		return nil, "no filed row gives it as a value, with this unit"
	case len(found) > 1:
		var rows []string
		for _, r := range found {
			rows = append(rows, r.says())
		}
		return nil, "several filed rows give it: " + strings.Join(rows, "; ")
	case found[0].Read == nil:
		return nil, fmt.Sprintf("the filed row %q that gives it has no match in the new reading", found[0].Item)
	}

	r := found[0]
	now := cellValues(*r.Read)
	for i, f := range q.Figures {
		text := ""
		for _, was := range r.values {
			if !was.ok || was.Unit != q.Unit {
				continue
			}
			for k, g := range was.Figures {
				if g.Sign != f.Sign || !wording.SameFigure(f, g) {
					continue
				}
				got, reason := c.newNumber(q, i, r, was, k, now)
				if reason == "" && text != "" && got != text {
					reason = "it stands in more than one place of its row, which now differ"
				}
				if reason != "" {
					return nil, reason + "; " + r.says()
				}
				text = got
			}
		}
		texts = append(texts, text)
	}
	return texts, ""
}

// says names the row and what the new reading gives for it.
func (r *filedRow) says() string {
	if r.Read == nil {
		return fmt.Sprintf("%q has no match in the new reading", r.Item)
	}
	return fmt.Sprintf("the new reading gives %q for %q", words.OrSay(*r.Read, "(empty)"), r.Item)
}

// newNumber gives the text that the i-th number of the title's rating takes,
// when it is the k-th number of the filed value was, in the row r whose new
// values are now.
func (c titleContext) newNumber(q wording.Quantity, i int, r *filedRow, was value, k int, now []value) (text, why string) {
	labelled := func(values []value) []value {
		var out []value
		for _, v := range values {
			if v.label == was.label {
				out = append(out, v)
			}
		}
		return out
	}
	same := labelled(now)
	if len(same) == 0 && was.label == ratingcell.Unlabelled && len(r.values) == 1 && len(now) == 1 {
		same = now
	}
	if len(labelled(r.values)) != 1 || len(same) != 1 {
		return "", "which new value stands in its place isn't certain"
	}
	v := same[0]
	if !v.ok || len(v.Figures) != len(was.Figures) || v.Size != was.Size {
		return "", "the new value in its place can't be compared with it"
	}
	old, n := was.Figures[k], v.Figures[k]
	switch {
	case n.Held:
		return "", "the new value is not settled"
	case v.Unit != q.Unit:
		return "", "the new value is in another unit"
	case wording.SaidAlike(old.Sign+old.Raw, n.Sign+n.Raw):
		kept, ok := wording.Same(q.Figures[i].Raw, n.Raw)
		if !ok {
			return "", "it may not be the number the new value gives"
		}
		return kept, ""
	case q.Size:
		return "", "it is a size, which isn't changed"
	case n.Sign != old.Sign || v.bound != was.bound:
		return "", "the new value differs in its sign or bound"
	case !number.InOneForm(n.Raw):
		return "", "the new number can be read in more than one way"
	case c.titleGives(q.Figures[i], q.Unit) != 1:
		return "", "the title gives it more than once"
	case c.standsElsewhere(r, old, q.Unit):
		return "", "it changed, but the filed record also gives the old number elsewhere"
	}
	return n.Raw, ""
}

// titleGives counts the title's numbers that are f, with this unit.
func (c titleContext) titleGives(f wording.Figure, unit string) int {
	n := 0
	for _, q := range c.ratings {
		for _, g := range q.Figures {
			if q.Unit == unit && wording.SameFigure(f, g) {
				n++
			}
		}
	}
	return n
}

// standsElsewhere reports whether the number, with its unit, is in a cell of a
// filed row other than the Value of the row from, or in the filed text outside
// the rows. A number there with white space in it counts as one number and as
// two.
func (c titleContext) standsElsewhere(from *filedRow, f wording.Figure, unit string) bool {
	in := func(text string) bool {
		return slices.ContainsFunc(wording.Quantities(text, c.units), func(q wording.Quantity) bool {
			return slices.ContainsFunc(q.Figures, func(g wording.Figure) bool { return wording.MayGive(g.Raw, q.Unit, f, unit) })
		})
	}
	for i := range c.rows {
		r := &c.rows[i]
		if slices.ContainsFunc(r.Others, in) || r != from && in(r.Value) {
			return true
		}
	}
	return slices.ContainsFunc(c.part.Text, in)
}
