// Package mdsymbols is the markdown toolset's symbol producer, over the text of
// pages. It reads no disk and runs nothing: its caller reads the pages and
// passes them in.
package mdsymbols

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/packs/foreman/docscheck"
)

// Build returns the symbol table of the pages, keeping their order: for each
// page, the agent or skill it is, if it is one, then its headings in page
// order. No symbol has callers. A page's name is its path, with / between
// folders.
//
// A heading, as CommonMark finds one after the front matter, is a symbol of
// kind heading named <page>#<anchor>. The anchor is the one GitHub gives: the
// heading's rendered text in lower case, keeping letters (with their combining
// marks), digits, - and _, each space made a -, the rest dropped; when the page
// has that anchor already, -1, -2 and so on is added until it is free. Its
// signature is its level as #s, a space and its text as written, on one line,
// or only the #s when it has no text. Its source hash is the first 16 hex
// digits of the SHA-256 of the page's text from the heading's line up to the
// next heading of any level.
//
// A page is an agent when a folder above it is named agents and its front
// matter gives a name. It is a skill when its file is SKILL.md and it has front
// matter; one that gives no name takes its folder's. The symbol is named by the
// page's path and has the kind agent or skill. Its signature is the fields the
// front matter declares, as "field: value" joined by "; ", in this order: name;
// tools, disallowedTools and allowed-tools; description, when_to_use,
// disable-model-invocation, user-invocable and paths. A field that is missing
// or empty is left out, a list is joined with ", " and a value over several
// lines becomes one line. A skill that declares nothing and has no folder has
// the signature skill. Its source hash is that of the whole page.
//
// Front matter that isn't a YAML mapping is read line by line, its values as
// plain text. Each unindented "field: value" line starts a field, and the lines
// below it, up to the next one, belong to it. Under a field whose own line gives
// a value, each indented line continues it, with a space. Under one whose line
// gives none, "- item" lines, indented or not, are a list, and an indented line
// that isn't an item continues the text or item before it. A block scalar's mark
// is left out and the indented lines below it are joined with spaces. Otherwise
// one matching pair of quotes round a whole value or item is taken off.
func Build(pages []docscheck.Page) *symbols.Table {
	t := &symbols.Table{Language: "markdown"}
	for _, p := range pages {
		header, body, _, ok := record.Split([]byte(p.Text))
		if ok {
			if s, is := declared(p, header); is {
				t.Symbols = append(t.Symbols, s)
			}
		}
		t.Symbols = append(t.Symbols, headings(p.Name, body)...)
	}
	return t
}

// headings returns a symbol for each heading of a page's body, the text after
// its front matter.
func headings(page string, body []byte) []symbols.Symbol {
	found := findHeadings(body)
	var out []symbols.Symbol
	used := map[string]bool{}
	for i, h := range found {
		end := len(body)
		if i+1 < len(found) {
			end = lineStart(body, found[i+1])
		}
		base := anchor(body, h)
		free := base
		for n := 1; used[free]; n++ {
			free = base + "-" + strconv.Itoa(n)
		}
		used[free] = true

		out = append(out, symbols.Symbol{
			Name:       page + "#" + free,
			Kind:       "heading",
			Signature:  headingSignature(body, h),
			SourceHash: hash(body[lineStart(body, h):end]),
		})
	}
	return out
}

// Spans returns the sections of a page, in page order: for each heading, as
// Build finds them, the lines from its first line to the line before the next
// heading of the same or a higher level, or to the page's end. So a section
// holds its subsections, unlike what Build hashes for a heading. A span's name
// is the heading's signature in Build's table. Lines count from the top of the
// page, its front matter included.
func Spans(text string) []symbols.Span {
	_, body, bodyLine, _ := record.Split([]byte(text))
	found := findHeadings(body)
	var out []symbols.Span
	for i, h := range found {
		end := len(body)
		for _, next := range found[i+1:] {
			if next.Level <= h.Level {
				end = lineStart(body, next)
				break
			}
		}
		section := bytes.TrimSuffix(body[:end], []byte("\n"))
		out = append(out, symbols.Span{
			Name:  headingSignature(body, h),
			First: bodyLine + bytes.Count(body[:lineStart(body, h)], []byte("\n")),
			Last:  bodyLine + bytes.Count(section, []byte("\n")),
		})
	}
	return out
}

// findHeadings returns the headings of a page's body, in page order.
func findHeadings(body []byte) []*ast.Heading {
	var found []*ast.Heading
	doc := goldmark.DefaultParser().Parse(text.NewReader(body))
	// Walk fails only when the function it calls does, and this one doesn't.
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			found = append(found, h)
		}
		return ast.WalkContinue, nil
	})
	return found
}

// lineStart returns where the first line of a heading of body starts.
func lineStart(body []byte, h *ast.Heading) int {
	return bytes.LastIndexByte(body[:h.Pos()], '\n') + 1
}

// headingSignature returns a heading's level as #s, a space and its text as
// written, on one line, or only the #s when it has no text.
func headingSignature(body []byte, h *ast.Heading) string {
	signature := strings.Repeat("#", h.Level)
	var written []string
	for j := range h.Lines().Len() {
		line := h.Lines().At(j)
		written = append(written, string(line.Value(body)))
	}
	if s := symbols.OneLine(strings.Join(written, "\n")); s != "" {
		signature += " " + s
	}
	return signature
}

var tag = regexp.MustCompile(`<[^>]*>`)

// anchor returns the anchor GitHub gives a heading, before it is made unique
// on its page. The heading's rendered text is its HTML without the tags.
func anchor(src []byte, h *ast.Heading) string {
	var rendered bytes.Buffer
	// Render fails only when its writer does, and a buffer doesn't.
	_ = goldmark.DefaultRenderer().Render(&rendered, src, h)
	plain := html.UnescapeString(tag.ReplaceAllString(rendered.String(), ""))
	plain = strings.ReplaceAll(strings.Trim(plain, "\n"), "\n", " ")
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r):
			return unicode.ToLower(r)
		}
		return -1
	}, plain)
}

// The front matter's fields a signature lists, in its order.
var signatureFields = []string{
	"name",
	"tools", "disallowedTools", "allowed-tools",
	"description", "when_to_use", "disable-model-invocation", "user-invocable", "paths",
}

// declared returns the symbol of the agent or skill the page is, and whether it
// is one. header is its front matter.
func declared(p docscheck.Page, header []byte) (symbols.Symbol, bool) {
	skill := path.Base(p.Name) == "SKILL.md"
	agent := slices.Contains(strings.Split(path.Dir(p.Name), "/"), "agents")
	if !skill && !agent {
		return symbols.Symbol{}, false
	}
	fields := frontMatter(header)
	kind := "agent"
	switch {
	case skill:
		kind = "skill"
		if dir := path.Dir(p.Name); fields["name"] == "" && dir != "." {
			fields["name"] = symbols.OneLine(path.Base(dir))
		}
	case fields["name"] == "":
		return symbols.Symbol{}, false
	}

	var parts []string
	for _, f := range signatureFields {
		if v := fields[f]; v != "" {
			parts = append(parts, f+": "+v)
		}
	}
	signature := strings.Join(parts, "; ")
	if signature == "" {
		signature = kind // a table's signatures can't be empty
	}
	return symbols.Symbol{Name: p.Name, Kind: kind, Signature: signature, SourceHash: hash([]byte(p.Text))}, true
}

// frontMatter returns the signature fields of the front matter, each value on
// one line.
func frontMatter(header []byte) map[string]string {
	out := map[string]string{}
	m, _, errs := record.ParseDocument(header)
	// Errors with fields are YAML a record can't hold; without any, the header
	// isn't a YAML mapping.
	if len(errs) > 0 && len(m.Fields()) == 0 {
		return byLine(header)
	}
	for _, f := range signatureFields {
		v, ok := m.Get(f)
		if !ok {
			continue
		}
		var items []string
		for _, item := range v.Items() {
			if s, ok := item.Scalar(); ok && symbols.OneLine(s) != "" {
				items = append(items, symbols.OneLine(s))
			}
		}
		out[f] = strings.Join(items, ", ")
	}
	return out
}

// byLine reads front matter that isn't a YAML mapping, as Build describes.
func byLine(header []byte) map[string]string {
	out := map[string]string{}
	var field, own string
	var below []string
	end := func() {
		if field != "" {
			out[field] = fieldValue(own, below)
		}
	}
	for line := range strings.SplitSeq(string(header), "\n") {
		line = strings.TrimRight(line, "\r")
		name, value, cut := strings.Cut(line, ":")
		_, item := listItem(line)
		switch {
		case indented(line) || item:
			below = append(below, line)
		case strings.HasPrefix(line, "#"):
		case cut && (value == "" || value[0] == ' ' || value[0] == '\t'):
			end()
			field, own, below = name, symbols.OneLine(value), nil
		}
	}
	end()
	return out
}

var blockMark = regexp.MustCompile(`^[|>][-+0-9]*$`)

// fieldValue returns a field's value on one line, from what its own line gives
// and the lines below it that are indented or list items.
func fieldValue(own string, below []string) string {
	if own != "" {
		block := blockMark.MatchString(own)
		var lines []string
		if !block {
			lines = append(lines, own)
		}
		for _, line := range below {
			if indented(line) {
				lines = append(lines, line)
			}
		}
		joined := symbols.OneLine(strings.Join(lines, "\n"))
		if block {
			return joined
		}
		return unquote(joined)
	}
	var items []string
	for _, line := range below {
		if item, is := listItem(line); is {
			items = append(items, item)
		} else if len(items) == 0 {
			items = append(items, line)
		} else {
			items[len(items)-1] += "\n" + line
		}
	}
	var kept []string
	for _, item := range items {
		if v := unquote(symbols.OneLine(item)); v != "" {
			kept = append(kept, v)
		}
	}
	return strings.Join(kept, ", ")
}

func indented(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
}

// listItem returns what follows the dash of a "- item" line, and whether the
// line is one.
func listItem(line string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimLeft(line, " \t"), "-")
	return rest, ok && (rest == "" || indented(rest))
}

// unquote takes one pair of quotes off s when they are round the whole of it: a
// quote of the same kind between them has to be escaped, as YAML escapes it.
func unquote(s string) string {
	if len(s) < 2 || s[0] != s[len(s)-1] || s[0] != '"' && s[0] != '\'' {
		return s
	}
	inner := s[1 : len(s)-1]
	rest := strings.ReplaceAll(inner, "''", "")
	if s[0] == '"' {
		rest = strings.ReplaceAll(strings.ReplaceAll(inner, `\\`, ""), `\"`, "")
	}
	if strings.IndexByte(rest, s[0]) >= 0 {
		return s
	}
	return strings.TrimSpace(inner)
}

// hash returns the first 16 hex digits of the SHA-256 of b.
func hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:16]
}
