// Package ctags lists the named places of files by running Universal Ctags,
// which has to be on the PATH as ctags. It is an adapter: the commands use it,
// and domain code takes what it returns.
package ctags

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/andycondon/loremason/internal/symbols"
)

// Place is a named place of a file: in a Markdown page a heading with the
// section below it, in JavaScript a function, class, constant or variable at the
// top level.
type Place struct {
	symbols.Span        // a heading's name is as in "## Title"
	Kind         string // heading, or what ctags calls it: function, class, constant, ...
	Text         string // its lines
}

// tag is what is read of one line of ctags' JSON output.
type tag struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Line int    `json:"line"`
	End  int    `json:"end"`
	Kind string `json:"kind"`

	Language string `json:"language"`
	Scope    string `json:"scope"` // what the name is inside, "" at the top level
}

// levels are ctags' kinds of Markdown heading, from # to ######.
var levels = []string{"chapter", "section", "subsection", "subsubsection", "l4subsection", "l5subsection"}

// Read returns the places of each of the files, named relative to the folder
// dir, in file order. ctags doesn't say where a JavaScript name ends, so it
// takes up the lines before the next one, blank and comment lines at the end
// left off.
func Read(ctx context.Context, dir string, names []string) (map[string][]Place, error) {
	places := map[string][]Place{}
	if len(names) == 0 {
		return places, nil
	}
	cmd := exec.CommandContext(ctx, "ctags", "--options=NONE", "--quiet", "--languages=Markdown,JavaScript",
		"--output-format=json", "--fields=+neKls", "--sort=no", "-f", "-", "-L", "-")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(strings.Join(names, "\n"))
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errors.New("ctags isn't installed: install Universal Ctags, with `brew install universal-ctags` or `apt-get install universal-ctags`")
		}
		return nil, fmt.Errorf("ctags, which has to be Universal Ctags: %w: %s", err, strings.TrimSpace(said.String()))
	}
	texts := map[string][]string{}
	for line := range bytes.Lines(out) {
		var t tag
		if err := json.Unmarshal(line, &t); err != nil {
			return nil, fmt.Errorf("read ctags' output: %w", err)
		}
		lines, read := texts[t.Path]
		if !read {
			data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(t.Path)))
			if err != nil {
				return nil, err
			}
			lines = strings.SplitAfter(string(data), "\n")
			texts[t.Path] = lines
		}
		p := Place{Span: symbols.Span{Name: t.Name, First: t.Line, Last: t.End}, Kind: t.Kind}
		switch {
		case t.Language == "Markdown":
			level := slices.Index(levels, t.Kind) + 1
			if level == 0 {
				continue
			}
			p.Name = strings.Repeat("#", level) + " " + t.Name
			p.Kind = "heading"
		case t.Scope != "" || strings.HasPrefix(lines[t.Line-1], " ") || strings.HasPrefix(lines[t.Line-1], "\t"):
			// ctags gives some names inside a function no scope.
			continue
		default:
			p.Last = 0
		}
		places[t.Path] = append(places[t.Path], p)
	}
	for name, found := range places {
		lines := texts[name]
		for i := range found {
			p := &found[i]
			if p.Last == 0 {
				p.Last = lastLine(lines, found, *p)
			}
			p.Text = strings.Join(lines[p.First-1:min(p.Last, len(lines))], "")
		}
	}
	return places, nil
}

// lastLine is the last line of p, a top-level name of a JavaScript file.
func lastLine(lines []string, all []Place, p Place) int {
	last := len(lines)
	for _, next := range all {
		if next.First > p.First {
			last = min(last, next.First-1)
		}
	}
	for last > p.First {
		line := strings.TrimSpace(lines[last-1])
		if line != "" && !strings.HasPrefix(line, "//") && !strings.HasPrefix(line, "/*") && !strings.HasPrefix(line, "*") {
			break
		}
		last--
	}
	return last
}

// Spans returns the names and lines of the places of each of the files, as Read
// finds them.
func Spans(ctx context.Context, dir string, names []string) (map[string][]symbols.Span, error) {
	places, err := Read(ctx, dir, names)
	if err != nil {
		return nil, err
	}
	spans := map[string][]symbols.Span{}
	for name, found := range places {
		for _, p := range found {
			spans[name] = append(spans[name], p.Span)
		}
	}
	return spans, nil
}

// Table is the symbol table of the files' places, in the order of names. A
// heading is named <page>#<anchor>, with the anchor GitHub gives it, and a
// JavaScript name <file>#<name>. ctags doesn't say what uses a place, so no symbol has callers.
func Table(language string, names []string, places map[string][]Place) *symbols.Table {
	t := &symbols.Table{Language: language}
	for _, name := range names {
		used := map[string]bool{}
		for _, p := range places[name] {
			base, signature := p.Name, p.Name
			if p.Kind == "heading" {
				base = anchor(p.Name)
			} else {
				signature, _, _ = strings.Cut(p.Text, "\n")
			}
			free := base
			for n := 1; used[free]; n++ {
				free = base + "-" + strconv.Itoa(n)
			}
			used[free] = true
			sum := sha256.Sum256([]byte(p.Text))
			t.Symbols = append(t.Symbols, symbols.Symbol{
				Name: name + "#" + free, Kind: p.Kind, Signature: symbols.OneLine(signature),
				SourceHash: hex.EncodeToString(sum[:])[:16],
			})
		}
	}
	return t
}

var link = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// anchor is the anchor GitHub gives a heading, but for rare markup.
func anchor(heading string) string {
	text := link.ReplaceAllString(strings.TrimLeft(heading, "# "), "$1")
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r):
			return unicode.ToLower(r)
		}
		return -1
	}, text)
}
