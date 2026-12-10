// Package diag holds the errors and warnings a check finds, each at a place
// in a file.
package diag

import (
	"cmp"
	"fmt"
	"slices"
)

// Pos is a place in a file.
type Pos struct {
	Path string // relative to the workspace, with forward slashes
	Line int
}

// Severity is how much a diagnostic matters.
type Severity uint8

const (
	Error   Severity = iota // keeps tools that write away from the file
	Fixable                 // an error that `mason sync` repairs, so it doesn't keep sync from the file
	Content                 // an error in a record's body that fails validate but doesn't keep tools that write away from the file, so the author can still revise and sync it
	Warning
)

// Diagnostic is one thing wrong with a file.
type Diagnostic struct {
	Pos
	Severity Severity
	Msg      string
}

func (d Diagnostic) String() string {
	level := "error"
	if d.Severity == Warning {
		level = "warning"
	}
	return fmt.Sprintf("%s:%d: %s: %s", d.Path, d.Line, level, d.Msg)
}

// List collects diagnostics.
type List []Diagnostic

// Errorf adds an error.
func (l *List) Errorf(at Pos, format string, args ...any) {
	*l = append(*l, Diagnostic{Pos: at, Msg: fmt.Sprintf(format, args...)})
}

// Fixablef adds an error that `mason sync` repairs.
func (l *List) Fixablef(at Pos, format string, args ...any) {
	*l = append(*l, Diagnostic{Pos: at, Severity: Fixable, Msg: fmt.Sprintf(format, args...)})
}

// Contentf adds an error in a record's body, which fails validate but doesn't
// keep tools that write away from the file.
func (l *List) Contentf(at Pos, format string, args ...any) {
	*l = append(*l, Diagnostic{Pos: at, Severity: Content, Msg: fmt.Sprintf(format, args...)})
}

// Warnf adds a warning.
func (l *List) Warnf(at Pos, format string, args ...any) {
	*l = append(*l, Diagnostic{Pos: at, Severity: Warning, Msg: fmt.Sprintf(format, args...)})
}

// Sort orders diagnostics by file, then line, then message, so output is the
// same on every run.
func (l List) Sort() {
	slices.SortStableFunc(l, func(a, b Diagnostic) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Msg, b.Msg))
	})
}

// Count returns the number of errors and warnings.
func (l List) Count() (errs, warnings int) {
	for _, d := range l {
		if d.Severity == Warning {
			warnings++
		} else {
			errs++
		}
	}
	return
}

// Since returns the diagnostics in l that aren't in before, matched by
// path, severity and message, each match used once. Lines are ignored,
// since a written field can move the lines below it. Because it matches by
// message, a diagnostic whose text names the status (such as "dec_a is
// proposed") shows as new when only the status changed.
func (l List) Since(before List) List {
	type key struct {
		Path     string
		Severity Severity
		Msg      string
	}
	seen := map[key]int{}
	for _, d := range before {
		seen[key{d.Path, d.Severity, d.Msg}]++
	}
	var out List
	for _, d := range l {
		k := key{d.Path, d.Severity, d.Msg}
		if seen[k] > 0 {
			seen[k]--
			continue
		}
		out = append(out, d)
	}
	return out
}
