package buildrun

import (
	"path"
	"slices"
	"strings"
	"unicode"
)

// ownership is which files of a product are a brief's: files are the
// product's tracked files, own the brief's, and others those of the other
// briefs of its wave, all from the product's folder.
type ownership struct {
	files       []Path
	own, others []Path
}

// blames reports whether a gate command's failure counts against the brief:
// its output names one of the brief's files, or a file in a folder holding
// one that no other brief of the wave lists, or names no file at all. A
// failure that names only other files is left to the full test suite.
func (o ownership) blames(output string) bool {
	folders := map[string]bool{}
	for _, f := range o.own {
		folders[path.Dir(string(f))] = true
	}
	known := slices.Concat(o.files, o.own, o.others)
	named := false
	for _, word := range strings.FieldsFunc(output, separates) {
		word = strings.TrimPrefix(strings.TrimSuffix(word, "."), "./")
		for _, f := range known {
			if !names(word, string(f)) {
				continue
			}
			named = true
			if slices.Contains(o.own, f) || (!slices.Contains(o.others, f) && folders[path.Dir(string(f))]) {
				return true
			}
		}
	}
	return !named
}

// separates reports whether a rune ends a file's name in a command's output,
// as the colon before a line number does.
func separates(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("\"'`()[]{}<>,;=:", r)
}

// names reports whether word names file: its path, a longer path ending in
// it, or its base name alone.
func names(word, file string) bool {
	base := path.Base(file)
	// A base name with no dot, such as build, is too easily a word of prose.
	return word == file || strings.HasSuffix(word, "/"+file) || (word == base && strings.Contains(base, "."))
}
