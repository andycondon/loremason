package graph

import (
	"strings"

	"github.com/andycondon/loremason/internal/diag"
)

// HeldFile is a file a record says is kept in the workspace, as its header
// gives it; nothing here has looked at the disk.
type HeldFile struct {
	Node      *Node
	Path      string   // as written
	SHA256    string   // as written
	SumSet    bool     // the checksum field is present, even if empty
	PathField string   // the type's field for the path, for messages
	SumField  string   // the type's field for the checksum, for messages
	PathAt    diag.Pos // where the path is written
	SumAt     diag.Pos // where the checksum is written; PathAt when it isn't
}

// HeldFile returns the file the node says is held. ok is false for a
// sub-record, a node whose file couldn't be read or is misplaced, when the
// node's type declares no held file, or when its path field is blank: empty or
// only the spaces the schema's line rule counts as space (space, tab, newline,
// form feed, carriage return), which the schema reports. A path of any other
// whitespace, such as U+00A0, is held and left to PathProblem. Being held
// depends only on the path field: a record with a path is held, whatever else
// it says.
func (n *Node) HeldFile() (HeldFile, bool) {
	if n.IsSubrecord() || n.File == nil || n.File.Record == nil || n.File.Misplaced() {
		return HeldFile{}, false
	}
	spec := n.Type().HeldFile
	if spec == nil {
		return HeldFile{}, false
	}
	path := n.Fields.Text(spec.Path)
	if strings.Trim(path, schemaSpace) == "" {
		return HeldFile{}, false
	}
	h := HeldFile{
		Node:      n,
		Path:      path,
		SHA256:    n.Fields.Text(spec.SHA256),
		PathField: spec.Path,
		SumField:  spec.SHA256,
		PathAt:    n.File.At(n.Fields.KeyLine(spec.Path)),
	}
	_, h.SumSet = n.Fields.Get(spec.SHA256)
	h.SumAt = h.PathAt
	if h.SumSet {
		h.SumAt = n.File.At(n.Fields.KeyLine(spec.SHA256))
	}
	return h, true
}

// schemaSpace is the set of characters common.json's line rule counts as
// space (Go regexp \S). TestBlankPathAgreesWithTheSchema keeps the two in step.
const schemaSpace = " \t\n\f\r"

// PathProblem says, in words for the message, what is wrong with the path's
// text, or "" when it is lexically a clean path from the workspace root. The
// problems, each with its wording, the first found: whitespace at either end
// ("remove the spaces around the path"); absolute ("write it relative to the
// workspace root, without the leading /"); a backslash ("use / between
// folders"); a ".." segment ("it leads outside the workspace"); a "."
// segment ("write it without ./"); an empty segment, from a doubled or
// trailing / ("remove the extra /"). Links on disk are the disk pass's
// concern (os.Root).
func (h HeldFile) PathProblem() string {
	p := h.Path
	switch {
	case strings.TrimSpace(p) != p:
		return "remove the spaces around the path"
	case strings.HasPrefix(p, "/"):
		return "write it relative to the workspace root, without the leading /"
	case strings.Contains(p, `\`):
		return "use / between folders"
	}
	segments := strings.Split(p, "/")
	for _, s := range segments {
		if s == ".." {
			return "it leads outside the workspace"
		}
	}
	for _, s := range segments {
		if s == "." {
			return "write it without ./"
		}
	}
	for _, s := range segments {
		if s == "" {
			return "remove the extra /"
		}
	}
	return ""
}

// SumWellFormed reports whether SHA256 is 64 lowercase hexadecimal
// characters, the form common.json's sha256 requires; a sum that isn't,
// including an empty one, is left to the schema's error.
// TestSumWellFormedAgreesWithTheSchema keeps the two in step.
func (h HeldFile) SumWellFormed() bool {
	if len(h.SHA256) != 64 {
		return false
	}
	for _, c := range h.SHA256 {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// HeldFiles returns every record's held file, in file order. A file that is
// misplaced, or has no record, holds nothing (Node.HeldFile says so).
func (g *Graph) HeldFiles() []HeldFile {
	var out []HeldFile
	for _, f := range g.Files {
		if f.Node == nil {
			continue
		}
		if h, ok := f.Node.HeldFile(); ok {
			out = append(out, h)
		}
	}
	return out
}
