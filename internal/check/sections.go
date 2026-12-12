package check

import (
	"fmt"
	"strings"

	"github.com/andycondon/loremason/internal/graph"
)

// sections reports each level-2 heading the type's Sections lists that the
// body lacks, for a record in force whose work isn't done (Node.Unfinished). A
// heading with nothing under it counts. Types with no Sections, misplaced and
// unreadable files, and closed or done records aren't checked.
func (c *checker) sections(f *graph.File) {
	if len(f.Type.Sections) == 0 || f.Misplaced() || f.Record == nil || !f.Node.Unfinished() {
		return
	}
	for _, name := range f.Node.MissingSections() {
		c.ds.Contentf(f.At(f.Record.BodyLine), "the %s has no `## %s` section; add it", strings.ReplaceAll(f.Type.Name, "_", " "), name)
	}
}

// repeatedSections warns about each heading that repeats an earlier one's text
// at the same level in the same record, ignoring case, on any record type
// (Node.RepeatedHeadings). The warning is at each later heading, and its
// reason and advice depend on the heading and the record (repeatAdvice).
func (c *checker) repeatedSections(f *graph.File) {
	for _, r := range f.Node.RepeatedHeadings() {
		first := "the one"
		if r.First.Text != r.Again.Text {
			first = fmt.Sprintf("`%s %s`", strings.Repeat("#", r.First.Level), r.First.Text)
		}
		c.ds.Warnf(f.At(r.Again.Line), "%s has another `%s %s` section after %s at line %d%s; %s", f.Node.ID, strings.Repeat("#", r.Again.Level), r.Again.Text, first, r.First.Line, caseNote(r), repeatAdvice(f, r))
	}
}

// caseNote is " (case ignored)" when the two headings differ in case, and ""
// when they are spelled the same.
func caseNote(r graph.Repeat) string {
	if r.First.Text != r.Again.Text {
		return " (case ignored)"
	}
	return ""
}

// repeatAdvice says why a repeated heading matters and what to do. Only
// level-2 sections are read by name (Node.Section), so only for them does the
// warning say a rule sees only the first. Renaming a heading changes the body,
// so where the body is part of the meaning: a fixed record whose fingerprint
// is written down can't be changed and is left or replaced, and a sealed
// revision whose fingerprint is written down needs `mason revise` first, as
// the fixed and sealed checks require.
func repeatAdvice(f *graph.File, r graph.Repeat) string {
	n := f.Node
	why := "a reference to it by name can't say which one is meant"
	if r.Again.Level == 2 {
		why = "a rule that reads a section by name sees only the first"
	}
	body := f.Type.BodyIsMeaning()
	cur := n.Current()
	switch {
	case body && f.Type.Fixed && !n.RecordedFingerprint().IsZero():
		return fmt.Sprintf("%s, but %s never changes, so leave it, or replace it with a new record", why, n.ID)
	case body && cur != nil && !cur.FP.IsZero() && n.Sealed(cur.Rev):
		return fmt.Sprintf("%s, so run `mason revise %s --non-breaking` (or `--breaking`), then merge them or rename one", why, n.ID)
	}
	return why + ", so merge them or rename one"
}
