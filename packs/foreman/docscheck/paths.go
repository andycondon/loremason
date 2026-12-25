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
// level or from the page's own folder, without the quotes, the punctuation, the
// line number and the anchor round it.
//
// A space after a backslash is part of its word: the path is looked up without
// the backslash and reported with it. A quote that opens a word and is closed
// later on the line may hold a path with spaces: when the whole quoted text is a
// path that exists, nothing in it is reported. Otherwise its words are read one
// by one, like any others.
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
			// there reports whether the path, as pathIn gives it, exists.
			there := func(written string) bool {
				rel := strings.TrimPrefix(written, "./")
				return exists[path.Clean(rel)] || exists[path.Join(path.Dir(code.page), rel)]
			}
			for _, word := range words(withoutQuotedPaths(code.text, there)) {
				written, ok := pathIn(word)
				if !ok || slices.Contains(passOver, written) {
					continue
				}
				looked := strings.ReplaceAll(written, escapedSpace, " ")
				first, _, slash := strings.Cut(strings.TrimPrefix(looked, "./"), "/")
				if !slash || !top[first] || there(looked) {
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

// escapedSpace is how a page writes a space that is part of a word.
const escapedSpace = `\ `

// words splits a text of code at its spaces, but not at an escaped one, which
// stays in its word with its backslash.
func words(text string) []string {
	const held = "\x00" // stands for an escaped space while the text is split
	found := strings.Fields(strings.ReplaceAll(text, escapedSpace, held))
	for i := range found {
		found[i] = strings.ReplaceAll(found[i], held, escapedSpace)
	}
	return found
}

// withoutQuotedPaths blanks, with its quotes, each quoted text that is as a
// whole a path that exists, by there. Such a quote opens a word and is closed
// later in the text. A text with a space after its "#" is more than a path and
// its anchor, so it stays.
func withoutQuotedPaths(text string, there func(string) bool) string {
	var kept strings.Builder
	from := 0 // where the text not yet kept starts
	for i := 0; i < len(text); i++ {
		if !strings.ContainsRune(quotes, rune(text[i])) || i > 0 && text[i-1] != ' ' && text[i-1] != '\t' {
			continue
		}
		length := strings.IndexByte(text[i+1:], text[i])
		if length < 0 {
			continue
		}
		quoted := text[i+1 : i+1+length]
		_, anchor, _ := strings.Cut(quoted, "#")
		written, ok := pathIn(quoted)
		// An empty path would be taken for the page's own folder.
		if !ok || written == "" || strings.ContainsAny(anchor, " \t") || !there(written) {
			continue
		}
		kept.WriteString(text[from:i] + " ")
		i += 1 + length
		from = i + 1
	}
	kept.WriteString(text[from:])
	return kept.String()
}

// pathIn is the path a word of code, or a quoted text, writes, without the
// quotes, the punctuation, the line number and the anchor round it. The anchor
// is all from the first "#". ok is false for a word with a placeholder or a
// pattern.
func pathIn(word string) (written string, ok bool) {
	// Looked for first, since the trimming below would take some of them off.
	if strings.ContainsAny(word, "<>*{}[$…") || strings.Contains(word, "...") {
		return "", false
	}
	written, _, _ = strings.Cut(strings.TrimLeft(word, quotes), "#")
	written = strings.TrimRight(written, closing)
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
