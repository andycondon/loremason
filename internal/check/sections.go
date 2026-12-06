package check

import (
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
