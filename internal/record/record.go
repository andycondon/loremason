// Package record reads record files: a YAML header between --- lines, then a
// markdown body.
package record

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Record is one parsed file.
type Record struct {
	Header   Map            // the header's fields; line numbers are the file's own
	Data     map[string]any // the same fields as plain values, for the JSON Schema check
	Body     string
	BodyLine int // the file's line the body starts on: the line after the closing ---
}

// Error is a problem at a line of the file.
type Error struct {
	Line int
	Msg  string
}

func (e *Error) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

var yamlLine = regexp.MustCompile(`^yaml: (?:line (\d+): )?(.*)`)

// Parse reads a record file.
func Parse(data []byte) (*Record, []*Error) {
	fail := func(line int, format string, args ...any) (*Record, []*Error) {
		return nil, []*Error{{line, fmt.Sprintf(format, args...)}}
	}
	if !utf8.Valid(data) {
		line := 1
		for rest := data; ; {
			r, n := utf8.DecodeRune(rest)
			if r == utf8.RuneError && n <= 1 {
				break
			}
			if r == '\n' {
				line++
			}
			rest = rest[n:]
		}
		return fail(line, "the file isn't valid UTF-8")
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff")) // a byte order mark, as some editors write
	header, body, ok := split(data)
	if !ok {
		return fail(1, "the file must start with a YAML header between two `---` lines")
	}
	// A blank line stands in for the opening ---, so YAML lines match the file.
	root, e := parseMapping(append([]byte("\n"), header...), "the header ")
	if e != nil {
		return nil, []*Error{e}
	}
	if root == nil {
		return fail(1, "the header must be a list of `field: value` lines")
	}
	r := &Record{Header: Map{node: root, start: 1}, Body: string(body), BodyLine: bytes.Count(data[:len(data)-len(body)], []byte("\n")) + 1}
	var c converter
	r.Data, _ = c.value(root).(map[string]any)
	return r, c.errs
}

// Split separates a file's YAML header, the lines between its first two ---
// lines, from the Markdown body after it, without reading the YAML, for a file
// whose header may not be YAML Parse accepts. A leading byte order mark is
// dropped, as Parse drops it. bodyLine is the file's line the body starts on:
// the line after the closing ---. ok is false when the file doesn't start with
// a --- line or has no closing one; header is then nil, and body is the whole
// file, from line 1.
func Split(data []byte) (header, body []byte, bodyLine int, ok bool) {
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	header, body, ok = split(data)
	if !ok {
		return nil, data, 1, false
	}
	return header, body, bytes.Count(data[:len(data)-len(body)], []byte("\n")) + 1, true
}

// ParseFields reads text that is a YAML mapping, such as a type's template,
// into its fields in order. Empty text has none. Text that isn't a mapping,
// repeats a field or uses YAML a record can't hold gives an *Error.
func ParseFields(text string) ([]KV, error) {
	n, e := parseMapping([]byte(text), "")
	if e != nil {
		return nil, e
	}
	if n == nil {
		return nil, nil
	}
	var c converter
	c.value(n)
	if len(c.errs) > 0 {
		return nil, c.errs[0]
	}
	var fields []KV
	for i := 0; i+1 < len(n.Content); i += 2 {
		fields = append(fields, KV{Key: n.Content[i].Value, Val: Out{node: n.Content[i+1]}})
	}
	return fields, nil
}

// ParseDocument reads text that is one YAML mapping, such as a config file,
// into its fields, with lines counted from the text's first line, and the
// same fields as plain values for a JSON Schema check, as Record.Data holds a
// header. Empty text, or text holding only comments, gives the zero Map and a
// nil map. Text that isn't valid YAML or isn't a mapping gives one *Error;
// YAML a record can't hold (anchors and aliases, merge keys, tags, a field
// written twice, a field name that isn't plain text) gives an *Error for
// each, and the fields are still returned.
func ParseDocument(text []byte) (Map, map[string]any, []*Error) {
	n, e := parseMapping(text, "")
	if e != nil {
		return Map{}, nil, []*Error{e}
	}
	if n == nil {
		return Map{}, nil, nil
	}
	var c converter
	data, _ := c.value(n).(map[string]any)
	return Map{node: n}, data, c.errs
}

// parseMapping parses YAML text into its top-level mapping. subject begins the
// messages ("the header "). Text with no content gives nil, nil; a YAML error
// or a document that isn't a mapping gives an *Error.
func parseMapping(text []byte, subject string) (*yaml.Node, *Error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(text, &doc); err != nil {
		m := yamlLine.FindStringSubmatch(err.Error())
		if m == nil {
			return nil, &Error{1, fmt.Sprintf("%sisn't valid YAML: %v", subject, err)}
		}
		line, _ := strconv.Atoi(m[1])
		return nil, &Error{max(line, 1), fmt.Sprintf("%sisn't valid YAML: %s", subject, m[2])}
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	if doc.Content[0].Kind != yaml.MappingNode {
		return nil, &Error{1, subject + "must be a list of `field: value` lines"}
	}
	return doc.Content[0], nil
}

// split separates the header from the body.
func split(data []byte) (header, body []byte, ok bool) {
	first, rest, found := bytes.Cut(data, []byte("\n"))
	if !found || !isFence(first) {
		return nil, nil, false
	}
	for i := 0; i < len(rest); {
		line, _, more := bytes.Cut(rest[i:], []byte("\n"))
		end := i + len(line)
		if more {
			end++
		}
		if isFence(line) {
			return rest[:i], rest[end:], true
		}
		i = end
	}
	return nil, nil, false
}

func isFence(line []byte) bool { return strings.TrimRight(string(line), " \t\r") == "---" }

type converter struct{ errs []*Error }

func (c *converter) errorf(n *yaml.Node, format string, args ...any) {
	c.errs = append(c.errs, &Error{n.Line, fmt.Sprintf(format, args...)})
}

// value turns a node into the values JSON has. Dates stay as written.
func (c *converter) value(n *yaml.Node) any {
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		c.errorf(n, "YAML anchors and aliases (& and *) aren't supported; quote the value if it's text")
		return nil
	}
	switch n.Kind {
	case yaml.MappingNode:
		m := map[string]any{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i]
			if key.Kind != yaml.ScalarNode {
				c.errorf(key, "a field name must be plain text")
				continue
			}
			if key.Value == "<<" && key.Tag == "!!merge" {
				c.errorf(key, "YAML merge keys (<<) aren't supported; write the fields out")
				continue
			}
			if _, dup := m[key.Value]; dup {
				c.errorf(key, "`%s` appears twice", key.Value)
				continue
			}
			m[key.Value] = c.value(n.Content[i+1])
		}
		return m
	case yaml.SequenceNode:
		s := make([]any, 0, len(n.Content))
		for _, item := range n.Content {
			s = append(s, c.value(item))
		}
		return s
	}
	switch n.Tag {
	case "!!str", "!!timestamp":
		return n.Value
	case "!!int", "!!float", "!!bool", "!!null":
		var v any
		if err := n.Decode(&v); err != nil {
			c.errorf(n, "%v", err)
		}
		if f, ok := v.(float64); ok && (math.IsInf(f, 0) || math.IsNaN(f)) {
			c.errorf(n, "`%s` isn't a number a record can hold; put it in quotes if it's meant as text", n.Value)
			return nil
		}
		return v
	}
	c.errorf(n, "YAML tags such as %s aren't supported", n.Tag)
	return nil
}
