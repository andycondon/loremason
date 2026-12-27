// Package extraction holds the extraction file: the YAML that says what was
// read from one datasheet, and all that a part record is written from.
// format.yaml is the one home of its format; the types here mirror it field by
// field. The package checks a file, and writes the body of a new part record from
// it.
package extraction

import (
	"bytes"
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/andycondon/loremason/internal/suggest"
)

//go:embed format.yaml
var format string

// Format returns the format as people and agents read it: a complete example
// for a made-up part, with comments that say what each field means.
func Format() string { return format }

// File is one extraction file. Every value is the text in the file, and empty
// for null.
type File struct {
	Part      Part        `yaml:"part"`       // the part
	Datasheet Datasheet   `yaml:"datasheet"`  // the datasheet that was read
	Summary   string      `yaml:"summary"`    // what the part is and its main ratings
	Judged    []Judged    `yaml:"judged"`     // judged numbers only in the summary or title words
	Unsettled []Unsettled `yaml:"unsettled"`  // held numbers only in the summary or title words
	Ratings   []Rating    `yaml:"ratings"`    // the ratings
	Package   []Package   `yaml:"package"`    // the package
	Pinout    []Pin       `yaml:"pinout"`     // the pinout
	Errata    []Erratum   `yaml:"errata"`     // the errata
	NotStated []string    `yaml:"not_stated"` // what the sheet doesn't say
	NotRead   []string    `yaml:"not_read"`   // what of the sheet wasn't read
	PagesRead string      `yaml:"pages_read"` // the pages read
	Method    string      `yaml:"method"`     // how they were read
}

// Part is the part the sheet was read for.
type Part struct {
	Manufacturer string `yaml:"manufacturer"` // the maker
	PartNumber   string `yaml:"part_number"`  // the part number
	Lifecycle    string `yaml:"lifecycle"`    // the lifecycle
	TitleWords   string `yaml:"title_words"`  // the title's words after the maker and part number
}

// Datasheet is the sheet that was read.
type Datasheet struct {
	Artifact          string `yaml:"artifact"`            // the artifact's ID
	Title             string `yaml:"title"`               // the sheet's title
	Version           string `yaml:"version"`             // its version, as printed
	DecimalMarker     string `yaml:"decimal_marker"`      // the decimal marker, empty when it isn't settled
	DepartsFromMarker string `yaml:"departs_from_marker"` // where the sheet departs from the marker
}

// Source is what every entry says of where and how it was read.
type Source struct {
	Page      int         `yaml:"page"`      // the PDF page
	ReadFrom  string      `yaml:"read_from"` // how it was read
	Judged    []Judged    `yaml:"judged"`    // the entry's judged numbers
	Unsettled []Unsettled `yaml:"unsettled"` // the entry's held numbers
}

// Rating is one rating, or a fact with no value.
type Rating struct {
	Item       string `yaml:"item"`       // what is rated
	Min        string `yaml:"min"`        // the min value
	Typ        string `yaml:"typ"`        // the typ value
	Nom        string `yaml:"nom"`        // the nom value
	Max        string `yaml:"max"`        // the max value
	Unlabelled string `yaml:"unlabelled"` // the unlabelled value
	Unit       string `yaml:"unit"`       // the unit
	Statement  string `yaml:"statement"`  // the statement of a fact with no value
	Condition  string `yaml:"condition"`  // the condition
	Note       string `yaml:"note"`       // the note
	Source     `yaml:",inline"`
}

// Package is one fact about the package.
type Package struct {
	Item   string `yaml:"item"`  // what the fact is about
	Value  string `yaml:"value"` // its value
	Source `yaml:",inline"`
}

// Pin is one pin of the pinout.
type Pin struct {
	Pin      string `yaml:"pin"`      // the pin
	Name     string `yaml:"name"`     // its name
	Function string `yaml:"function"` // its function
	Source   `yaml:",inline"`
}

// Erratum is one erratum.
type Erratum struct {
	ID         string `yaml:"id"`         // the sheet's ID for it
	Summary    string `yaml:"summary"`    // what it is
	AppliesTo  string `yaml:"applies_to"` // the chip versions it applies to
	Workaround string `yaml:"workaround"` // the workaround
	Source     `yaml:",inline"`
}

// Judged says why a number was read as it was.
type Judged struct {
	In      string `yaml:"in"`      // the field the number is in
	Reading string `yaml:"reading"` // the number as read
	Reason  string `yaml:"reason"`  // the evidence, in words
}

// Unsettled says why a number is held.
type Unsettled struct {
	In       string   `yaml:"in"`        // the field the number is in
	Readings []string `yaml:"readings"`  // both ways it can be read
	LookedAt string   `yaml:"looked_at"` // the evidence looked at
}

// Parse reads one extraction file. It refuses a field the format lacks, as a
// dropped field is a lost fact, and so a second document too. It doesn't check
// that the entries are complete or right: Check does. Its error gives each
// fault it finds on its own line, with the line of the file, the entry it is in
// and the field. It doesn't name the file.
func Parse(data []byte) (*File, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f *File
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, explain(data, err)
	}
	if f == nil {
		return nil, errors.New("the file is empty")
	}
	var next yaml.Node
	switch err := dec.Decode(&next); {
	case errors.Is(err, io.EOF):
		return f, nil
	case err != nil:
		return nil, explain(data, err)
	default:
		return nil, fmt.Errorf("line %d: a second YAML document starts here; an extraction file is one", next.Line)
	}
}

// explain says a decoder's error in the file's own words: the library names Go
// types, and not the entry a fault is in.
func explain(data []byte, err error) error {
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		return syntaxFault(data, err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return syntaxFault(data, err)
	}
	places := placesIn(&doc, "", "")
	faults := make([]error, len(te.Errors))
	for i, msg := range te.Errors {
		faults[i] = errors.New(typeFault(msg, places))
	}
	return errors.Join(faults...)
}

var libraryLine = regexp.MustCompile(`^line (\d+): `)

// syntaxFault names the line of a fault in the YAML itself. The library's own
// number won't do: for some faults it counts from 0 and is where the enclosing
// block starts, and for others it gives none. So the line named is the first at
// which the text up to and including it gives the same fault as the whole file,
// and none is named when no such text does.
func syntaxFault(data []byte, err error) error {
	msg := err.Error()
	problem := strings.TrimPrefix(msg, "yaml: ")
	problem = strings.TrimPrefix(problem, libraryLine.FindString(problem))
	for line, end := 1, 0; end < len(data); line++ {
		if i := bytes.IndexByte(data[end:], '\n'); i >= 0 {
			end += i + 1
		} else {
			end = len(data)
		}
		if parseFault(data[:end]) == msg {
			return fmt.Errorf("line %d: not valid YAML: %s", line, problem)
		}
	}
	return fmt.Errorf("not valid YAML: %s", problem)
}

// parseFault is the library's message for the first fault in data's YAML, in
// any of its documents, and "" when it has none.
func parseFault(data []byte) string {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc yaml.Node
		switch err := dec.Decode(&doc); {
		case errors.Is(err, io.EOF):
			return ""
		case err != nil:
			return err.Error()
		}
	}
}

// place is one key or value of the file: where it is, and what it holds.
type place struct {
	line       int
	tag, value string
	key        bool
	entry      string // the entry it is in, as entryName gives it; "" for none
	field      string // its field, from the entry or else the top of the file
}

func placesIn(n *yaml.Node, entry, field string) []place {
	here := place{line: n.Line, tag: n.ShortTag(), value: n.Value, entry: entry, field: field}
	var out []place
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			out = append(out, placesIn(c, entry, field)...)
		}
		return out
	case yaml.MappingNode:
		out = append(out, here)
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, value := n.Content[i], n.Content[i+1]
			name := key.Value
			if field != "" {
				name = field + "." + name
			}
			out = append(out, place{line: key.Line, value: key.Value, key: true, entry: entry, field: name})
			kind, listsEntries := entryKinds[key.Value]
			if entry != "" || field != "" || !listsEntries || value.Kind != yaml.SequenceNode {
				out = append(out, placesIn(value, entry, name)...)
				continue
			}
			out = append(out, place{line: value.Line, tag: value.ShortTag(), field: name})
			for at, item := range value.Content {
				out = append(out, placesIn(item, entryName(kind.called, at, valueOf(item, kind.namedBy)), "")...)
			}
		}
		return out
	case yaml.SequenceNode:
		out = append(out, here)
		for _, c := range n.Content {
			out = append(out, placesIn(c, entry, field)...)
		}
		return out
	default:
		return []place{here}
	}
}

// valueOf gives the text of a mapping's scalar field, "" when it has none.
func valueOf(n *yaml.Node, field string) string {
	if n.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if v := n.Content[i+1]; n.Content[i].Value == field && v.Kind == yaml.ScalarNode && v.ShortTag() != "!!null" {
			return v.Value
		}
	}
	return ""
}

var (
	unknownField = regexp.MustCompile(`^field (.*) not found in type (\S+)$`)
	repeatedKey  = regexp.MustCompile(`^mapping key "(.*)" already defined at line (\d+)$`)
	wrongKind    = regexp.MustCompile("(?s)^cannot unmarshal (!!\\w+)(?: `(.*)`)? into (.+)$")
)

// typeFault rewrites one of the library's faults: "line N: ...".
func typeFault(msg string, places []place) string {
	at := libraryLine.FindStringSubmatch(msg)
	if at == nil {
		return msg
	}
	line, _ := strconv.Atoi(at[1])
	rest := strings.TrimPrefix(msg, at[0])
	find := func(match func(place) bool) place {
		for _, p := range places {
			if p.line == line && match(p) {
				return p
			}
		}
		return place{}
	}
	say := func(p place, text string) string {
		if p.entry != "" {
			return at[0] + p.entry + ": " + text
		}
		return at[0] + text
	}
	if m := unknownField.FindStringSubmatch(rest); m != nil {
		p := find(func(p place) bool { return p.key && p.value == m[1] })
		return say(p, fmt.Sprintf("the format has no field `%s`%s", cmp.Or(p.field, m[1]),
			suggest.Hint(suggest.Near(m[1], fieldsOf(reflect.TypeFor[File](), m[2])))))
	}
	if m := repeatedKey.FindStringSubmatch(rest); m != nil {
		p := find(func(p place) bool { return p.key && p.value == m[1] })
		return say(p, fmt.Sprintf("`%s` is given twice, first on line %s", cmp.Or(p.field, m[1]), m[2]))
	}
	if m := wrongKind.FindStringSubmatch(rest); m != nil {
		// The library cuts a long value short.
		start := strings.TrimSuffix(m[2], "...")
		// A page is the one whole number, and a text value beside it on the
		// line can be the same.
		p := find(func(p place) bool {
			return !p.key && p.tag == m[1] && strings.HasPrefix(p.value, start) && (m[3] != "int" || p.field == "page")
		})
		got := "`" + m[2] + "`"
		switch m[1] {
		case "!!seq":
			got = "a list"
		case "!!map":
			got = "a set of fields"
		}
		want := "a set of fields"
		switch {
		case m[3] == "int":
			want = "a whole number"
		case m[3] == "string":
			want = "text"
		case strings.HasPrefix(m[3], "[]"):
			want = "a list"
		}
		subject := "the file"
		switch {
		case p.field != "":
			subject = "`" + p.field + "`"
		case p.entry != "":
			subject = "the entry"
		}
		if _, err := strconv.Atoi(p.value); err == nil && m[1] == "!!str" && m[3] == "int" {
			return say(p, fmt.Sprintf("%s is `%s` in quotes, which makes it text: write it without them", subject, p.value))
		}
		return say(p, fmt.Sprintf("%s is %s, not %s", subject, got, want))
	}
	return msg
}

// fieldsOf lists the fields the format gives the Go type the library calls
// name, looking for it in t and the types under it.
func fieldsOf(t reflect.Type, name string) []string {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	var here []string
	for i := range t.NumField() {
		f := t.Field(i)
		key, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		if t.String() != name {
			if found := fieldsOf(f.Type, name); found != nil {
				return found
			}
			continue
		}
		if f.Anonymous {
			here = append(here, fieldsOf(f.Type, f.Type.String())...)
			continue
		}
		here = append(here, cmp.Or(key, strings.ToLower(f.Name)))
	}
	return here
}

// Title gives the part record's title.
func (f *File) Title() string {
	return fmt.Sprintf("%s %s: %s", f.Part.Manufacturer, f.Part.PartNumber, f.Part.TitleWords)
}
