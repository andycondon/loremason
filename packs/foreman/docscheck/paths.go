package docscheck

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// quotes may stand round a path.
const quotes = "\"'"

// closing is the punctuation and the quotes that may follow a path.
const closing = quotes + ".,;:!?)]"

// lineNumber is what may follow a file's path to name a place in it, as in
// a/b.go:12, a/b.go:12-20 or a/b.go:12:5.
var lineNumber = regexp.MustCompile(`(:\d+(-\d+)?)+$`)

// Paths fails a page whose code names a file path that isn't in the repo. files
// is every file of the repo, relative to the top level, with slashes, and alone
// decides what exists.
//
// A word of a page's code is taken as a path in the repo when it has a slash and
// its first part is a folder at the repo's top level. Any other word may name a
// file elsewhere, as may one with a placeholder or a pattern, and isn't read.
// The path exists when it is a file or a folder of the repo, seen from the top
// level or from the page's own folder.
//
// It gives at most one finding, never a warning: a line for each missing path,
// in page order, naming the page, the line and the path. A path whose text, as
// that line holds it, is in passOver isn't reported.
func Paths(pages []Page, files, passOver []string) []Finding {
	exists := map[string]bool{} // the files and the folders that hold them
	top := map[string]bool{}    // the folders at the top level
	for _, f := range files {
		exists[f] = true
		for dir := path.Dir(f); dir != "."; dir = path.Dir(dir) {
			exists[dir] = true
		}
		if first, _, ok := strings.Cut(f, "/"); ok {
			top[first] = true
		}
	}
	var report strings.Builder
	reported := map[string]bool{} // the lines of the report
	for _, p := range pages {
		for _, code := range codeOn(p) {
			for _, word := range strings.Fields(code.text) {
				written, ok := pathIn(word)
				if !ok || slices.Contains(passOver, written) {
					continue
				}
				rel := strings.TrimPrefix(written, "./")
				first, _, slash := strings.Cut(rel, "/")
				if !slash || !top[first] {
					continue
				}
				if exists[path.Clean(rel)] || exists[path.Join(path.Dir(code.page), rel)] {
					continue
				}
				line := fmt.Sprintf("%s:%d: `%s` doesn't exist\n", code.page, code.line, written)
				if !reported[line] {
					reported[line] = true
					report.WriteString(line)
				}
			}
		}
	}
	if report.Len() == 0 {
		return nil
	}
	return pathsFinding(report.String())
}

// pathIn is the path a word of code writes, without the quotes, the punctuation
// and the line number round it. ok is false for a word with a placeholder or a
// pattern.
func pathIn(word string) (written string, ok bool) {
	// Looked for first, since the trimming below would take some of them off.
	if strings.ContainsAny(word, "<>*{}[$…") || strings.Contains(word, "...") {
		return "", false
	}
	written = strings.TrimRight(strings.TrimLeft(word, quotes), closing)
	written = lineNumber.ReplaceAllString(written, "")
	return written, !strings.Contains(written, "?")
}

// PathsNotChecked is the finding that the paths couldn't be checked, with the
// whole of why. It fails the check.
func PathsNotChecked(why error) []Finding {
	return pathsFinding("the paths weren't checked: " + why.Error())
}

func pathsFinding(text string) []Finding {
	return []Finding{{From: "paths", Text: text}}
}
