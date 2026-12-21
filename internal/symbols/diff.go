package symbols

import (
	"bytes"
	"cmp"
	"slices"

	"github.com/andycondon/loremason/internal/diag"
)

// Diff is what changed between two symbol tables. Each list is sorted by
// Name.
type Diff struct {
	Added   []Symbol
	Removed []Symbol
	Changed []Change
}

// Change is one symbol that is in both tables with a different signature or
// source hash.
type Change struct {
	Old, New Symbol
}

// Compare returns what changed from t to new, matching symbols by Name. A
// symbol only in new is Added (its new Symbol), one only in t is Removed (its
// old Symbol), and one in both with a different Signature or SourceHash is
// Changed. Kind and Callers are not compared, nor are the tables' languages.
func (t *Table) Compare(new *Table) Diff {
	var d Diff
	old := make(map[string]Symbol, len(t.Symbols))
	for _, s := range t.Symbols {
		old[s.Name] = s
	}
	seen := make(map[string]bool, len(new.Symbols))
	for _, s := range new.Symbols {
		seen[s.Name] = true
		o, ok := old[s.Name]
		switch {
		case !ok:
			d.Added = append(d.Added, s)
		case o.Signature != s.Signature || o.SourceHash != s.SourceHash:
			d.Changed = append(d.Changed, Change{Old: o, New: s})
		}
	}
	for _, s := range t.Symbols {
		if !seen[s.Name] {
			d.Removed = append(d.Removed, s)
		}
	}
	bySymbol := func(a, b Symbol) int { return cmp.Compare(a.Name, b.Name) }
	slices.SortFunc(d.Added, bySymbol)
	slices.SortFunc(d.Removed, bySymbol)
	slices.SortFunc(d.Changed, func(a, b Change) int { return cmp.Compare(a.New.Name, b.New.Name) })
	return d
}

// Empty reports whether no symbol was added, removed or changed.
func (d Diff) Empty() bool {
	return len(d.Added) == 0 && len(d.Removed) == 0 && len(d.Changed) == 0
}

// SignatureChanged reports whether the Signature differs between Old and New.
// Both it and SourceChanged may be true.
func (c Change) SignatureChanged() bool { return c.Old.Signature != c.New.Signature }

// SourceChanged reports whether the SourceHash differs between Old and New.
func (c Change) SourceChanged() bool { return c.Old.SourceHash != c.New.SourceHash }

// DiffFiles checks the old and new tables with Parse and returns what changed
// from old to new. When either isn't well formed it returns the zero Diff,
// both lists of diagnostics, old's first, each naming its own file, and the
// paths of the tables that failed. The same bytes at the same path are checked
// once. This is the one home of the rule that a table that isn't well formed
// can't be diffed.
func DiffFiles(oldPath string, old []byte, newPath string, new []byte) (Diff, diag.List, []string) {
	oldTable, ods := Parse(oldPath, old)
	var newTable *Table
	var nds diag.List
	if oldPath == newPath && bytes.Equal(old, new) {
		newTable = oldTable
	} else {
		newTable, nds = Parse(newPath, new)
	}
	var failed []string
	if len(ods) > 0 {
		failed = append(failed, oldPath)
	}
	if len(nds) > 0 {
		failed = append(failed, newPath)
	}
	if len(failed) > 0 {
		return Diff{}, append(ods, nds...), failed
	}
	return oldTable.Compare(newTable), nil, nil
}
