package check

import (
	"strings"

	"github.com/andycondon/loremason/internal/graph"
)

// promoted reports what a promoted record (Node.Promoted) holds beyond its
// title, its links and its issue link: a body of more than one line, the
// header field its type declares for progress (Type.Progress.Field), or a link
// by its type's tracking edge (Type.TrackedBy) to an artifact that isn't of
// kind `issue`. A link to a missing or non-artifact target is left to target.
// Misplaced and unreadable files aren't checked.
//
// These are content errors, not errors that break the file: the fix is an edit
// to a record that may be sealed, so revise and sync must still work on it.
func (c *checker) promoted(f *graph.File) {
	if f.Misplaced() || f.Record == nil || !f.Node.Promoted() {
		return
	}
	const lead = "a promoted task holds only its title, its links and its issue link; "
	lines := 0
	for _, l := range strings.Split(f.Record.Body, "\n") {
		if strings.TrimSpace(l) != "" {
			lines++
		}
	}
	if lines > 1 {
		c.ds.Contentf(f.At(f.Record.BodyLine), lead+"its content belongs in the issue")
	}
	if spec := f.Type.Progress; spec != nil {
		if _, ok := f.Node.Fields.Get(spec.Field); ok {
			c.ds.Contentf(f.At(f.Node.Fields.KeyLine(spec.Field)), lead+"remove `%s`, since the issue holds its state", spec.Field)
		}
	}
	for _, e := range f.Node.Links(f.Type.TrackedBy) {
		if e.Target == nil || e.Target.Kind.Name != "artifact" {
			continue
		}
		if kind := e.Target.Fields.Text("kind"); kind != "issue" {
			c.ds.Contentf(e.At.Pos, lead+"`%s` must lead to an artifact of kind `issue`, not `%s`", e.At.Field, kind)
		}
	}
}
