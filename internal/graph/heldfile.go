package graph

import (
	"strings"

	"github.com/andycondon/loremason/internal/diag"
)

// HeldFile is a file a record says is kept in the workspace or in a product's
// checkout, as its header gives it; nothing here has looked at the disk. A
// path of the form "<product>:<rel>" names a file in that product's checkout;
// any other path is from the workspace root.
type HeldFile struct {
	Node      *Node
	Path      string   // as written
	Product   string   // the product id before the first colon of Path; "" for a workspace path
	Rel       string   // Path without the "<product>:" prefix; all of Path for a workspace path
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
	product, rel := splitProduct(path)
	h := HeldFile{
		Node:      n,
		Path:      path,
		Product:   product,
		Rel:       rel,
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

// ProductID reports whether s is a product id: lowercase letters, digits and
// "-", at least one character, the first a letter or digit. This is the one
// home of the id's syntax.
func ProductID(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '-' && i > 0:
		default:
			return false
		}
	}
	return true
}

// ProductIDForm is the words for ProductID's rule, for messages.
const ProductIDForm = "lowercase letters, digits and -, starting with a letter or digit"

// splitProduct splits a held path at its first colon when the text before it
// is a ProductID; otherwise the path is a workspace path and product is "".
// Not a split: a URL (the text after the colon starts "//"), and a drive
// letter (one letter, then ":/" or ":\"); PathProblem words both.
func splitProduct(path string) (product, rel string) {
	before, after, ok := strings.Cut(path, ":")
	if !ok || !ProductID(before) || strings.HasPrefix(after, "//") || isDriveLetter(before, after) {
		return "", path
	}
	return before, after
}

// isDriveLetter reports whether a path split at its first colon into before
// and after begins with a Windows drive, such as c:/ or c:\.
func isDriveLetter(before, after string) bool {
	return len(before) == 1 && (strings.HasPrefix(after, "/") || strings.HasPrefix(after, `\`))
}

// Example is a path of the form the file's root takes, for "such as" in
// messages: "<product>:docs/x.pdf" for a product path, else "datasheets/x.pdf".
func (h HeldFile) Example() string {
	if h.Product != "" {
		return h.Product + ":docs/x.pdf"
	}
	return "datasheets/x.pdf"
}

// Within names where the path is rooted, for messages: "the workspace", or
// "the <Product> checkout" for a product path.
func (h HeldFile) Within() string {
	if h.Product == "" {
		return "the workspace"
	}
	return "the " + h.Product + " checkout"
}

// PathProblem says, in words for the message, what is wrong with the path's
// text, or "" when Rel is lexically a clean path from the root of Within().
// First, for either kind: text before the first ":" with no "/" in it and
// text after it starting "//" ("this is a URL, not a file path"). For a
// product path, an empty Rel ("name a file after the product's colon"). For a
// workspace path, a drive letter, one letter then ":/" or ":\" (the colon
// message below). Then, for either kind, the first found: whitespace at either end ("remove the spaces
// around the path"); absolute ("write it relative to <within> root, without
// the leading /"); a backslash ("use / between folders"); for a workspace
// path, a colon before the first / ("a colon before the first / names a
// product ..."); a ".." segment ("it leads outside <within>"); a "."
// segment ("write it without ./"); an empty segment, from a doubled or
// trailing / ("remove the extra /"). Links on disk are the disk pass's
// concern (os.Root).
func (h HeldFile) PathProblem() string {
	p := h.Rel
	const colonProblem = "a colon before the first / names a product, and product ids are " + ProductIDForm + "; a workspace path can't have one there"
	if before, after, ok := strings.Cut(h.Path, ":"); ok && !strings.Contains(before, "/") && strings.HasPrefix(after, "//") {
		return "this is a URL, not a file path"
	}
	if h.Product != "" && p == "" {
		return "name a file after the product's colon"
	}
	if h.Product == "" {
		if before, after, ok := strings.Cut(p, ":"); ok && isDriveLetter(before, after) {
			return colonProblem
		}
	}
	switch {
	case strings.TrimSpace(p) != p:
		return "remove the spaces around the path"
	case strings.HasPrefix(p, "/"):
		return "write it relative to " + h.Within() + " root, without the leading /"
	case strings.Contains(p, `\`):
		return "use / between folders"
	}
	if h.Product == "" {
		if before, _, _ := strings.Cut(p, "/"); strings.Contains(before, ":") {
			return colonProblem
		}
	}
	segments := strings.Split(p, "/")
	for _, s := range segments {
		if s == ".." {
			return "it leads outside " + h.Within()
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

// HeldWithSum gives the held files whose recorded checksum is sum, in file
// order, those in a product's checkout included. An artifact with no checksum,
// or a malformed one, never matches.
func (g *Graph) HeldWithSum(sum string) []HeldFile {
	var held []HeldFile
	for _, h := range g.HeldFiles() {
		if h.SumWellFormed() && h.SHA256 == sum {
			held = append(held, h)
		}
	}
	return held
}
