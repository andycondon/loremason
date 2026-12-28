package partrecord

import (
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/number"
	"github.com/andycondon/loremason/internal/ratingcell"
	"github.com/andycondon/loremason/internal/wording"
	"github.com/andycondon/loremason/internal/words"
)

// Cell is one cell of a row, under its column's heading.
type Cell struct{ Column, Text string }

// Row is one row of a part record's table, of any kind.
type Row interface {
	// Table is the kind's name in a report.
	Table() string
	// Cells gives the columns the record has for the kind, in order, then what
	// a filed row has under any other heading.
	Cells() []Cell
}

// Matchable is a row that a filed row of its own kind can be matched with.
type Matchable[R any] interface {
	Row
	// Worded returns the newly read row in the wording of this filed one, when
	// the two are certainly the same. It doesn't compare values or pages.
	Worded(read R) (R, bool)
	// ChangedIn reports whether this filed row says something that the newly
	// read one doesn't.
	ChangedIn(read R) bool
}

// Origin is what every row has: where its fact was read, and the cells of a
// filed row under headings the record has no column for, none of them empty.
type Origin struct {
	Page, ReadFrom string
	Other          []Cell
}

func (o Origin) with(own ...Cell) []Cell {
	return append(append(own, Cell{"Page", o.Page}, Cell{"Read from", o.ReadFrom}), o.Other...)
}

// RatingRow is a row of the Ratings table.
type RatingRow struct {
	Item, Value, Condition string
	Origin
}

func (r RatingRow) Table() string { return "Ratings" }

func (r RatingRow) Cells() []Cell {
	return r.Origin.with(Cell{"Item", r.Item}, Cell{"Value", r.Value}, Cell{"Condition", r.Condition})
}

func (r RatingRow) Worded(read RatingRow) (RatingRow, bool) {
	item, sameItem := wording.Same(r.Item, read.Item)
	condition, sameCondition := wording.Same(r.Condition, read.Condition)
	read.Item, read.Condition = item, condition
	return read, sameItem && sameCondition
}

func (r RatingRow) ChangedIn(read RatingRow) bool {
	return len(r.Other) > 0 || losesValue(r.Value, read.Value) ||
		held(r.Item) != held(read.Item) || held(r.Value) != held(read.Value) || held(r.Condition) != held(read.Condition)
}

// PackageRow is a row of the package's facts.
type PackageRow struct {
	Item, Value string
	Origin
}

func (r PackageRow) Table() string { return "Package" }

func (r PackageRow) Cells() []Cell {
	return r.Origin.with(Cell{"Item", r.Item}, Cell{"Value", r.Value})
}

func (r PackageRow) Worded(read PackageRow) (PackageRow, bool) {
	item, same := wording.Same(r.Item, read.Item)
	read.Item = item
	return read, same
}

func (r PackageRow) ChangedIn(read PackageRow) bool {
	return len(r.Other) > 0 || losesValue(r.Value, read.Value) ||
		held(r.Item) != held(read.Item) || held(r.Value) != held(read.Value)
}

// PinRow is a row of the pinout.
type PinRow struct {
	Pin, Name, Function string
	Origin
}

func (r PinRow) Table() string { return "Pinout" }

func (r PinRow) Cells() []Cell {
	return r.Origin.with(Cell{"Pin", r.Pin}, Cell{"Name", r.Name}, Cell{"Function", r.Function})
}

// Worded compares every number in a pin and its name as a name.
func (r PinRow) Worded(read PinRow) (PinRow, bool) {
	ok := wording.SameName(r.Pin, read.Pin) && wording.SameName(r.Name, read.Name)
	read.Pin, read.Name = r.Pin, r.Name
	return read, ok
}

func (r PinRow) ChangedIn(read PinRow) bool {
	return len(r.Other) > 0 || losesText(r.Function, read.Function) || held(r.Function) != held(read.Function)
}

// columnsOf gives the columns the record has for a kind of row.
func columnsOf(r Row) []string {
	var out []string
	for _, c := range r.Cells() {
		out = append(out, c.Column)
	}
	return out
}

// AsRows gives the rows of one kind as rows of any.
func AsRows[R Row](rows []R) []Row {
	out := make([]Row, len(rows))
	for i, r := range rows {
		out[i] = r
	}
	return out
}

// ---- a filed record's rows ----

// Filed is a filed record's rows of each kind, and the blocks that aren't a
// table of rows.
type Filed struct {
	Ratings []RatingRow
	Package []PackageRow
	Pinout  []PinRow
	Other   []graph.Block
}

// ReadFiled reads a filed record's blocks. A table's section and columns say
// which kind of row it holds.
func ReadFiled(blocks []graph.Block) Filed {
	var out Filed
	for _, b := range blocks {
		has := func(column string) bool { return b.Table != nil && slices.Contains(b.Table.Columns, column) }
		switch {
		case b.Section == SecRatings && has("Item"):
			for _, c := range rowsOf(*b.Table) {
				out.Ratings = append(out.Ratings, RatingRow{c.take("Item"), c.take("Value"), c.take("Condition"), c.origin()})
			}
		case b.Section == SecPackage && has("Pin"):
			for _, c := range rowsOf(*b.Table) {
				out.Pinout = append(out.Pinout, PinRow{c.take("Pin"), c.take("Name"), c.take("Function"), c.origin()})
			}
		case b.Section == SecPackage && has("Item"):
			for _, c := range rowsOf(*b.Table) {
				out.Package = append(out.Package, PackageRow{c.take("Item"), c.take("Value"), c.origin()})
			}
		default:
			out.Other = append(out.Other, b)
		}
	}
	return out
}

// filedCells is a filed row as its table gives it, before its kind is known: the
// text under each heading.
type filedCells map[string]string

// rowsOf gives a filed table's rows. No cell is dropped: those under one
// heading are joined, and those past the last heading are under "".
func rowsOf(t graph.Table) []filedCells {
	out := make([]filedCells, len(t.Rows))
	for i, cells := range t.Rows {
		out[i] = filedCells{}
		for n, text := range cells {
			column := ""
			if n < len(t.Columns) {
				column = t.Columns[n]
			}
			out[i][column] = words.Beside(out[i][column], text)
		}
	}
	return out
}

// take removes and returns the text under a heading.
func (c filedCells) take(column string) string {
	text := c[column]
	delete(c, column)
	return text
}

// origin takes all that is left, so it comes last.
func (c filedCells) origin() Origin {
	o := Origin{Page: c.take("Page"), ReadFrom: c.take("Read from")}
	for column, text := range c {
		if text != "" {
			o.Other = append(o.Other, Cell{column, text})
		}
	}
	slices.SortFunc(o.Other, func(a, b Cell) int { return strings.Compare(a.Column, b.Column) })
	return o
}

// ---- what a cell says ----

// held counts the numbers in a text that are held.
func held(s string) int {
	n := 0
	for _, found := range number.AllWritten(s) {
		if found.Held {
			n++
		}
	}
	return n
}

// losesValue reports whether a filed Value cell says something the new one
// doesn't: a value under its label, or a note.
func losesValue(filed, read string) bool {
	return losesClaim(ratingcell.Claims(filed), ratingcell.Claims(read))
}

// losesText is losesValue for a cell that holds words, not values.
func losesText(filed, read string) bool {
	return losesClaim(ratingcell.TextClaims(filed), ratingcell.TextClaims(read))
}

func losesClaim(filed, read []ratingcell.Claim) bool {
	return slices.ContainsFunc(filed, func(was ratingcell.Claim) bool {
		return !slices.ContainsFunc(read, func(now ratingcell.Claim) bool {
			return was.Label == now.Label && (was.Kind == ratingcell.Note) == (now.Kind == ratingcell.Note) &&
				wording.SaidAlike(was.Text, now.Text)
		})
	})
}
