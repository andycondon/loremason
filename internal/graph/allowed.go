package graph

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Allowed is a workspace's list of file name patterns, in path.Match syntax,
// for files that may sit beside records in a type folder. Loading skips them
// without a word. Matching is literal and case-sensitive.
type Allowed []string

// UnmarshalYAML reads a list of patterns, and says so plainly when the
// config has anything else under `allow`.
func (a *Allowed) UnmarshalYAML(n *yaml.Node) error {
	bad := errors.New("`allow` should be a list of file name patterns")
	if n.Kind != yaml.SequenceNode {
		return bad
	}
	out := make(Allowed, 0, len(n.Content))
	for _, c := range n.Content {
		if c.Kind != yaml.ScalarNode {
			return bad
		}
		out = append(out, c.Value)
	}
	*a = out
	return nil
}

// Has reports whether name, a file's base name, matches a pattern. Matching is
// case-sensitive. A name that ends in .md is never allowed, whatever the
// pattern: those are records.
func (a Allowed) Has(name string) bool {
	if path.Ext(name) == ".md" {
		return false
	}
	for _, p := range a {
		if ok, err := path.Match(p, name); err == nil && ok {
			return true
		}
	}
	return false
}

// Skips reports whether loading and the index signature leave a path alone.
// rel is its path under graph/, with slashes; p is its full path and d its
// entry. Only a regular file (a symlink counts as what it points to) directly
// in a type folder, with a name that Has, is skipped. A folder, a broken
// symlink, a file outside a type folder or one ending in .md is not.
func (a Allowed) Skips(rel, p string, d fs.DirEntry) bool {
	if len(a) == 0 || strings.Count(rel, "/") != 1 {
		return false
	}
	return a.Has(path.Base(rel)) && isRegularFile(p, d)
}

// Check returns an error naming the first pattern that can't be used: one
// that is malformed, that contains a /, or that ends in .md and so could
// match record files. A name ending in .md is never skipped whatever the
// pattern, so a pattern such as * stays safe, but it is refused only when it
// ends in .md itself.
func (a Allowed) Check() error {
	for _, p := range a {
		switch {
		case strings.Contains(p, "/"):
			return fmt.Errorf("allow pattern %q contains a /; patterns match file names, not paths", p)
		case strings.HasSuffix(p, ".md"):
			return fmt.Errorf("allow pattern %q ends in .md, so it could match record files", p)
		}
		if _, err := path.Match(p, ""); err != nil {
			return fmt.Errorf("allow pattern %q is malformed: %w", p, err)
		}
	}
	return nil
}
