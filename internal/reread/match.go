package reread

import (
	"slices"

	"github.com/andycondon/loremason/internal/extraction"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/partrecord"
	"github.com/andycondon/loremason/internal/retitle"
)

// pair is a filed row and the newly read one that is certainly the same, in the
// wording the record keeps.
type pair[R partrecord.Row] struct{ filed, read R }

// tableMatch is how the new rows of one kind stand to the filed ones.
type tableMatch[R partrecord.Row] struct {
	pairs []pair[R]
	read  []R // the new rows with no pair
	filed []R // the filed rows with no pair
	kept  []R // every new row in order, the paired ones in the filed wording
}

// matching is how the rows of a new reading stand to those of a filed record.
type matching struct {
	file    *extraction.File // the new file, its paired entries in the filed wording
	ratings tableMatch[partrecord.RatingRow]
	pkg     tableMatch[partrecord.PackageRow]
	pinout  tableMatch[partrecord.PinRow]
	other   []graph.Block // the filed blocks that aren't a table of rows
}

// match pairs the file's rows with those of the filed record's blocks. It
// doesn't change f.
func match(f *extraction.File, blocks []graph.Block) matching {
	filed := partrecord.ReadFiled(blocks)
	m := matching{
		ratings: matchRows(f.RatingRows(), filed.Ratings),
		pkg:     matchRows(f.PackageRows(), filed.Package),
		pinout:  matchRows(f.PinRows(), filed.Pinout),
		other:   filed.Other,
	}
	kept := *f
	kept.Ratings, kept.Package, kept.Pinout = slices.Clone(f.Ratings), slices.Clone(f.Package), slices.Clone(f.Pinout)
	for i, r := range m.ratings.kept {
		kept.Ratings[i].Item, kept.Ratings[i].Condition = r.Item, r.Condition
	}
	for i, r := range m.pkg.kept {
		kept.Package[i].Item = r.Item
	}
	for i, r := range m.pinout.kept {
		kept.Pinout[i].Pin, kept.Pinout[i].Name = r.Pin, r.Name
	}
	m.file = &kept
	return m
}

// matchRows pairs the new rows of one kind with the filed ones. Two rows are a
// pair only when each is the only one the other could be.
func matchRows[R partrecord.Matchable[R]](read, filed []R) tableMatch[R] {
	m := tableMatch[R]{kept: slices.Clone(read)}
	// The rows each could be: the filed ones for a new row, and how many new
	// ones for a filed row.
	could, claims := make([][]int, len(read)), make([]int, len(filed))
	for i, r := range read {
		for j, w := range filed {
			if _, ok := w.Worded(r); ok {
				could[i] = append(could[i], j)
				claims[j]++
			}
		}
	}
	paired := make([]bool, len(filed))
	for i, r := range read {
		if len(could[i]) != 1 || claims[could[i][0]] != 1 {
			m.read = append(m.read, r)
			continue
		}
		j := could[i][0]
		paired[j] = true
		m.kept[i], _ = filed[j].Worded(r)
		m.pairs = append(m.pairs, pair[R]{filed: filed[j], read: m.kept[i]})
	}
	for j, w := range filed {
		if !paired[j] {
			m.filed = append(m.filed, w)
		}
	}
	return m
}

// newRows gives the new rows with no pair, of every kind.
func (m matching) newRows() []partrecord.Row {
	return slices.Concat(partrecord.AsRows(m.ratings.read), partrecord.AsRows(m.pkg.read), partrecord.AsRows(m.pinout.read))
}

// filedRows gives the filed rows with no pair, of every kind.
func (m matching) filedRows() []partrecord.Row {
	return slices.Concat(partrecord.AsRows(m.ratings.filed), partrecord.AsRows(m.pkg.filed), partrecord.AsRows(m.pinout.filed))
}

// changedPair is a pair whose filed row says something the new one doesn't.
type changedPair struct{ filed, read partrecord.Row }

// changed gives the pairs that changed, of every kind.
func (m matching) changed() []changedPair {
	return slices.Concat(changedIn(m.ratings.pairs), changedIn(m.pkg.pairs), changedIn(m.pinout.pairs))
}

func changedIn[R partrecord.Matchable[R]](pairs []pair[R]) []changedPair {
	var out []changedPair
	for _, p := range pairs {
		if p.filed.ChangedIn(p.read) {
			out = append(out, changedPair{p.filed, p.read})
		}
	}
	return out
}

// titled gives what the filed title is compared with.
func (m matching) titled() retitle.Part {
	p := retitle.Part{Number: m.file.Part.PartNumber}
	add := func(item, value string, r partrecord.Row, read *string) {
		w := retitle.Row{Item: item, Value: value, Read: read}
		for _, c := range r.Cells() {
			if c.Column != "Value" {
				w.Others = append(w.Others, c.Text)
			}
		}
		p.Rows = append(p.Rows, w)
	}
	for _, x := range m.ratings.pairs {
		add(x.filed.Item, x.filed.Value, x.filed, &x.read.Value)
	}
	for _, x := range m.pkg.pairs {
		add(x.filed.Item, x.filed.Value, x.filed, &x.read.Value)
		p.Packages = append(p.Packages, x.filed.Value)
	}
	for _, r := range m.ratings.filed {
		add(r.Item, r.Value, r, nil)
	}
	for _, r := range m.pkg.filed {
		add(r.Item, r.Value, r, nil)
		p.Packages = append(p.Packages, r.Value)
	}
	for _, r := range m.pkg.kept {
		p.Packages = append(p.Packages, r.Value)
	}
	// A pin has no value: its cells are only searched.
	pin := func(r partrecord.PinRow) {
		var w retitle.Row
		for _, c := range r.Cells() {
			w.Others = append(w.Others, c.Text)
		}
		p.Rows = append(p.Rows, w)
	}
	for _, x := range m.pinout.pairs {
		pin(x.filed)
	}
	for _, r := range m.pinout.filed {
		pin(r)
	}

	// The Summary and the Extraction section repeat the ratings, so an old
	// number there says nothing.
	for _, b := range m.other {
		if b.Section == partrecord.SecSummary || b.Section == partrecord.SecExtraction {
			continue
		}
		if b.Table == nil {
			p.Text = append(p.Text, b.Text)
		} else {
			p.Text = append(p.Text, b.Table.Columns...)
			for _, cells := range b.Table.Rows {
				p.Text = append(p.Text, cells...)
			}
		}
	}
	return p
}
