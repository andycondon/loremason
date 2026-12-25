// Package symbols holds the shared symbol table format, its writer (Table.Write),
// its check (Parse) and the diff of two tables (Compare, DiffFiles).
//
// A table is one JSON object. It has three top-level fields: format, language and symbols. Each
// symbol has five fields: name, kind, signature, source_hash and callers.
// The package holds no language's code, so a table written for any language
// is checked the same way. `mason symbols --help` states the format for the
// programs that produce tables.
//
// A table has no line numbers. Span gives the lines a named place of one file
// takes up, and Around the name of the place round some lines.
package symbols

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/suggest"
)

// Format is the value of a table's format field.
const Format = "loremason-symbols/1"

// Symbol is one symbol in a table.
//
// Name is the symbol's key in its table, qualified by the producer so it is
// unique, such as example.com/p.T.M for go. Kind and Signature are any
// non-empty text. Callers names the symbols that call it, and may be empty.
type Symbol struct {
	Name       string
	Kind       string
	Signature  string
	SourceHash string
	Callers    []string
}

// Table is a well formed symbol table, its symbols in file order.
type Table struct {
	Language string
	Symbols  []Symbol
}

var (
	tableFields  = []string{"format", "language", "symbols"}
	symbolFields = []string{"name", "kind", "signature", "source_hash", "callers"}
)

// Parse checks that data is a well formed symbol table. It returns a nil
// Table whenever the list isn't empty. path names the file in diagnostics.
//
// Text that isn't a table at all (not exactly one JSON object, or without the
// format field or with another format) comes back as exactly one diagnostic beginning "isn't a symbol table:", so
// a caller can tell it from a table with problems. The text goes through the
// YAML reader the records use, so its limits apply: no `\/` escape, no
// `\u` escape of a character outside the Basic Multilingual Plane, and no raw
// control character such as U+007F (write it as `\u007f`).
func Parse(path string, data []byte) (*Table, diag.List) {
	var ds diag.List
	at := func(line int) diag.Pos { return diag.Pos{Path: path, Line: line} }

	if msg := checkJSON(data); msg != "" {
		ds.Errorf(at(1), "%s", msg)
		return nil, ds
	}
	m, plain, errs := record.ParseDocument(data)
	if plain == nil && len(errs) > 0 {
		ds.Errorf(at(errs[0].Line), "%s", notATable(errs[0]))
		return nil, ds
	}

	fv, ok := m.Get("format")
	if !ok {
		ds.Errorf(at(1), "isn't a symbol table: it has no format field")
		return nil, ds
	}
	if f, isText := fv.Text(); !isText || f != Format {
		ds.Errorf(at(m.KeyLine("format")), "isn't a symbol table: its format isn't %q", Format)
		return nil, ds
	}

	for _, e := range errs {
		ds.Errorf(at(e.Line), "%s", e.Msg)
	}

	for _, name := range m.Fields() {
		if !contains(tableFields, name) {
			ds.Errorf(at(m.KeyLine(name)), "the table has a field the format doesn't have: %s%s",
				name, suggest.Hint(suggest.Near(name, tableFields)))
		}
	}

	var table Table
	if lv, ok := m.Get("language"); !ok {
		ds.Errorf(at(1), "the table has no language")
	} else if s, isText := lv.Text(); !isText {
		ds.Errorf(at(m.KeyLine("language")), "language must be text")
	} else if s == "" {
		ds.Errorf(at(m.KeyLine("language")), "the table has no language")
	} else {
		table.Language = s
	}

	sv, ok := m.Get("symbols")
	switch {
	case !ok:
		ds.Errorf(at(1), "the table has no symbols list")
	case !sv.IsList():
		ds.Errorf(at(sv.Line()), "symbols must be a list")
	default:
		table.Symbols = parseSymbols(m, sv, at, &ds)
	}

	ds.Sort()
	if len(ds) > 0 {
		return nil, ds
	}
	return &table, nil
}

// Write writes the table in the one form the format takes, the symbols in
// t.Symbols' order. A producer builds a Table and calls Write, and never
// writes the JSON itself. Characters are written as themselves, so the text
// passes Parse's reader. It returns the first write error.
func (t *Table) Write(w io.Writer) error {
	var b strings.Builder
	b.WriteString("{\n  \"format\": " + quote(Format) + ",\n")
	b.WriteString("  \"language\": " + quote(t.Language) + ",\n")
	if len(t.Symbols) == 0 {
		b.WriteString("  \"symbols\": []\n}\n")
	} else {
		b.WriteString("  \"symbols\": [\n")
		lines := make([]string, len(t.Symbols))
		for i, s := range t.Symbols {
			callers := make([]string, len(s.Callers))
			for j, c := range s.Callers {
				callers[j] = quote(c)
			}
			lines[i] = "    {\"name\": " + quote(s.Name) + ", \"kind\": " + quote(s.Kind) +
				", \"signature\": " + quote(s.Signature) + ", \"source_hash\": " + quote(s.SourceHash) +
				", \"callers\": [" + strings.Join(callers, ", ") + "]}"
		}
		b.WriteString(strings.Join(lines, ",\n"))
		b.WriteString("\n  ]\n}\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// OneLine joins the lines of s with spaces, trimming each and dropping the
// empty ones. A control character, U+FFFE or U+FFFF becomes a space, since a
// table's reader refuses them or some of them.
func OneLine(s string) string {
	var lines []string
	for line := range strings.SplitSeq(s, "\n") {
		line = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || r == '\uFFFE' || r == '\uFFFF' {
				return ' '
			}
			return r
		}, line)
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, " ")
}

// quote writes s as a JSON string, leaving <, & and / and characters outside
// the Basic Multilingual Plane as themselves.
func quote(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return strings.TrimSuffix(buf.String(), "\n")
}

// notATable words the one diagnostic for a JSON object the YAML reader
// refused, from the reader's own message.
func notATable(e *record.Error) string {
	return "isn't a symbol table: the reader refused it (" + e.Msg + "); see `mason symbols --help` for what a table may hold"
}

// checkJSON reports why data isn't exactly one JSON object, or "" when it is.
func checkJSON(data []byte) string {
	dec := json.NewDecoder(bytes.NewReader(data))
	var v any
	if err := dec.Decode(&v); err != nil {
		return "isn't a symbol table: it isn't a JSON object (" + err.Error() + ")"
	}
	if _, isObject := v.(map[string]any); !isObject {
		return "isn't a symbol table: it isn't a JSON object"
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		return "isn't a symbol table: it holds more than one JSON value"
	}
	return ""
}

// parseSymbols checks each symbol in the list and returns those it could read.
func parseSymbols(m record.Map, list record.Value, at func(int) diag.Pos, ds *diag.List) []Symbol {
	var out []Symbol
	firstLine := map[string]int{}
	for i, item := range list.Items() {
		p := record.Path{}.Field("symbols").Index(i)
		em, ok := item.Map()
		if !ok {
			ds.Errorf(at(m.LineOf(p)), "%s isn't a mapping of fields", p)
			continue
		}
		var sym Symbol
		name, _ := textOf(em, "name")
		label := p.String()
		if name != "" {
			label = fmt.Sprintf("symbol %q", name)
		}
		field := func(f string) string {
			v, present := em.Get(f)
			if !present {
				ds.Errorf(at(m.LineOf(p.Field(f))), "%s has no %s", label, f)
				return ""
			}
			s, isText := v.Text()
			switch {
			case !isText:
				ds.Errorf(at(m.LineOf(p.Field(f))), "%s has a %s that isn't text", label, f)
			case s == "":
				ds.Errorf(at(m.LineOf(p.Field(f))), "%s has no %s", label, f)
			}
			return s
		}
		sym.Name = field("name")
		sym.Kind, sym.Signature, sym.SourceHash = field("kind"), field("signature"), field("source_hash")

		cv, present := em.Get("callers")
		switch {
		case !present:
			ds.Errorf(at(m.LineOf(p.Field("callers"))), "%s has no callers list", label)
		case !cv.IsList():
			ds.Errorf(at(cv.Line()), "%s has callers that aren't a list", label)
		default:
			for j, c := range cv.Items() {
				s, isText := c.Text()
				if !isText || s == "" {
					ds.Errorf(at(c.Line()), "%s has a caller that isn't a name: callers[%d]", label, j)
					continue
				}
				sym.Callers = append(sym.Callers, s)
			}
		}

		for _, f := range em.Fields() {
			if !contains(symbolFields, f) {
				ds.Errorf(at(em.KeyLine(f)), "%s has a field the format doesn't have: %s%s",
					label, f, suggest.Hint(suggest.Near(f, symbolFields)))
			}
		}

		if name != "" {
			if first, seen := firstLine[name]; seen {
				ds.Errorf(at(m.LineOf(p)), "%s is in the table twice (also at line %d)", label, first)
			} else {
				firstLine[name] = m.LineOf(p)
			}
		}
		out = append(out, sym)
	}
	return out
}

// textOf returns the text of field f of m, and whether it is text.
func textOf(m record.Map, f string) (string, bool) {
	v, ok := m.Get(f)
	if !ok {
		return "", false
	}
	return v.Text()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
