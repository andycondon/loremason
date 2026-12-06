package check

import "github.com/andycondon/loremason/internal/graph"

// heldFilePath checks that the file a record holds is written as a clean
// path from the workspace root. Misplaced and unreadable files aren't checked.
func (c *checker) heldFilePath(f *graph.File) {
	if f.Record == nil || f.Misplaced() {
		return
	}
	h, ok := f.Node.HeldFile()
	if !ok {
		return
	}
	if problem := h.PathProblem(); problem != "" {
		c.ds.Errorf(h.PathAt, "`%s` must be a path inside the workspace, relative to its root (such as datasheets/x.pdf); %s", h.PathField, problem)
	}
}

// sameHeldFile warns about a record whose file has the same checksum as an
// earlier record's.
func (c *checker) sameHeldFile() {
	first := map[string]graph.HeldFile{}
	for _, h := range c.g.HeldFiles() {
		if !h.SumWellFormed() {
			continue
		}
		if earlier, seen := first[h.SHA256]; seen {
			c.ds.Warnf(h.SumAt, "same file as %s (%s %s…); if it's the same document, use that record instead", earlier.Node.ID, h.SumField, h.SHA256[:12])
		} else {
			first[h.SHA256] = h
		}
	}
}
