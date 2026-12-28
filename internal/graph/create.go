package graph

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/andycondon/loremason/internal/id"
	"github.com/andycondon/loremason/internal/publish"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/suggest"
)

// ErrTitle is returned by Create when a title isn't one line of text.
var ErrTitle = errors.New("a title must be one line of text")

// Created is a record Create wrote.
type Created struct {
	ID   string
	Path string // relative to the root, slash-separated
}

// CreateOptions are extras for a new record: header links, values for header
// fields, and a body. The zero value adds none.
type CreateOptions struct {
	GeneratedBy string // the ID of the activity that produced the record; it is Links["generated_by"]
	// Links are IDs by the edge, and so the header field, they go under, in
	// the order given. A field that takes several is written as a block
	// list, and one that takes one (see registry.Type.SingleLink) as a
	// value. A field the template has is written in its place; one it lacks
	// follows the template's fields, mixed with Values, in name order. A
	// field given no IDs is left out, its template field included.
	Links map[string][]string
	// Values are header fields by name. One the template gives a fixed value,
	// such as a part's lifecycle, replaces that value in its place; one the
	// template lacks, such as an activity's session, is placed like a link,
	// after the template's fields in name order. A template field with a
	// placeholder, and a key that is also in Links (generated_by counts when
	// GeneratedBy is set), can't be given here (see Render). A link's field
	// given only here is written just as given, not shaped into a list or a
	// single value as Links shapes it; internal/session relies on that to keep
	// part_of a single ID.
	Values map[string]record.Out
	Body   string // replaces the type's body when set
}

// Create writes a new record of type t with a fresh ID, filled in from the
// type's template, and returns its ID and its path relative to root. Spaces
// around the title are dropped.
func Create(root string, t *registry.Type, title string, now time.Time, opts CreateOptions) (Created, error) {
	title, err := CleanTitle(title)
	if err != nil {
		return Created{}, err
	}
	for {
		rid := id.New(t.Prefix)
		rel := RecordPath(t, rid)
		p := filepath.Join(root, filepath.FromSlash(rel))
		err := publish.File(p, Render(t, rid, title, now, opts))
		if errors.Is(err, fs.ErrExist) {
			continue // another record has this ID; draw again
		}
		if err != nil {
			return Created{}, err
		}
		return Created{ID: rid, Path: rel}, nil
	}
}

// CleanTitle applies the schemas' rule for a title, one line of text, and
// trims it. Commands call it before writing anything, so a bad title leaves
// no files behind.
func CleanTitle(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", fmt.Errorf("%w, and this one isn't valid UTF-8", ErrTitle)
	}
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsFunc(s, unicode.IsControl) {
		return "", ErrTitle
	}
	return s, nil
}

// Render returns the text of a new record of type t with ID rid. Create
// writes it under a fresh ID, and a session's activity is written with it
// under its derived ID. The header is id, title, the template's fields in order,
// the remaining links and opts.Values together in name order, then created.
// An opts.Values entry for a template field with a fixed value is written
// there instead of the fixed value.
// A link sits in its template field's place; a link given no IDs is left out,
// its template field included. opts.GeneratedBy counts as the generated_by
// link, so the field is written once. opts.Body replaces the type's body when
// set. A type that declares a list gets it, empty, at the end of the body
// (see withEmptyList). Render panics when a Values key is also in opts.Links
// (opts.GeneratedBy counts as generated_by there), or is a template field
// with a placeholder.
func Render(t *registry.Type, rid, title string, now time.Time, opts CreateOptions) string {
	links := maps.Clone(opts.Links)
	if opts.GeneratedBy != "" {
		if links == nil {
			links = map[string][]string{}
		}
		links["generated_by"] = []string{opts.GeneratedBy}
	}
	link := func(name string) string {
		ids := links[name]
		switch {
		case len(ids) == 0:
			return ""
		case t.SingleLink(name):
			return record.Render(name, record.Str(ids[0]))
		}
		items := make([]record.Out, len(ids))
		for i, id := range ids {
			items[i] = record.Str(id)
		}
		return record.Render(name, record.List(items...))
	}

	var header strings.Builder
	header.WriteString(record.Render("id", record.Str(rid)))
	header.WriteString(record.Render("title", record.Str(title)))
	inTemplate := map[string]registry.Placeholder{}
	for _, f := range t.Template {
		inTemplate[f.Name] = f.Placeholder
		if _, ok := links[f.Name]; ok {
			header.WriteString(link(f.Name))
			continue
		}
		value := f.Value
		switch f.Placeholder {
		case "": // a fixed value, unless opts.Values gives one
			if v, ok := opts.Values[f.Name]; ok {
				value = v
			}
		case registry.PlaceholderTitle:
			value = record.Str(title)
		case registry.PlaceholderSlug:
			value = record.Str(slug(title, rid))
		case registry.PlaceholderToday:
			value = record.Date(now.Format(time.DateOnly))
		case registry.PlaceholderNow:
			value = record.Date(now.Format(time.RFC3339))
		default:
			panic(fmt.Sprintf("graph: no value for placeholder {%s}", f.Placeholder))
		}
		header.WriteString(record.Render(f.Name, value))
	}
	var rest []string
	for name := range links {
		if _, ok := inTemplate[name]; !ok {
			rest = append(rest, name)
		}
	}
	for name := range opts.Values {
		placeholder, ok := inTemplate[name]
		if _, isLink := links[name]; isLink || placeholder != "" {
			panic(fmt.Sprintf("graph: Values has `%s`, which a placeholder or a link already writes", name))
		}
		if !ok { // a fixed template field is already written
			rest = append(rest, name)
		}
	}
	slices.Sort(rest)
	for _, name := range rest {
		if v, ok := opts.Values[name]; ok {
			header.WriteString(record.Render(name, v))
		} else {
			header.WriteString(link(name))
		}
	}
	header.WriteString(record.Render("created", record.Date(now.Format(time.DateOnly))))

	body := t.Body
	if opts.Body != "" {
		body = strings.TrimRight(opts.Body, "\n") + "\n"
	}
	body = withEmptyList(t, body)
	var b strings.Builder
	b.WriteString("---\n" + header.String() + "---\n")
	if body != "" {
		b.WriteString("\n" + body)
	}
	return b.String()
}

// slug turns a title into a kebab-case name for a template's {slug}. A
// title with no ASCII letters or digits uses the ID instead.
func slug(title, rid string) string {
	words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	if len(words) == 0 {
		return strings.ReplaceAll(rid, "_", "-")
	}
	return strings.Join(words, "-")
}

// LinkTarget returns the record that text names, for a link along the edge
// called name: text must name a record of a type the edge allows. An ID or
// alias is tried first; failing that, when the edge allows initiatives, text
// may be an initiative's slug. The error says which of those it got wrong.
func (g *Graph) LinkTarget(name string, e registry.Edge, text string) (*Node, error) {
	n, err := g.Lookup(text)
	if err != nil {
		if s := g.initiativeBySlug(e, text); s != nil {
			return s, nil
		}
		// The slugs are names too, so a near miss can offer one.
		if hint := suggest.Near(text, g.slugs(e)); hint != "" {
			return nil, fmt.Errorf("no record is called `%s`%s", text, suggest.Hint(hint))
		}
		return nil, err
	}
	if !e.Allows(n.Kind) {
		if len(e.To) == 0 {
			return nil, fmt.Errorf("`%s` is of type %s, but %s takes no links", text, n.Kind.Name, name)
		}
		return nil, fmt.Errorf("`%s` is of type %s, but %s takes %s", text, n.Kind.Name, name, strings.Join(e.To, " or "))
	}
	return n, nil
}

// initiativeBySlug returns the initiative with the slug, when e allows
// initiatives.
func (g *Graph) initiativeBySlug(e registry.Edge, slug string) *Node {
	for _, n := range g.nodes {
		if n.Kind.Name == "initiative" && e.Allows(n.Kind) && n.Fields.Text("slug") == slug {
			return n
		}
	}
	return nil
}

// slugs lists the slugs of the initiatives e allows, with the other names,
// for a suggestion.
func (g *Graph) slugs(e registry.Edge) []string {
	names := g.Names()
	for _, n := range g.nodes {
		if s := n.Fields.Text("slug"); s != "" && n.Kind.Name == "initiative" && e.Allows(n.Kind) {
			names = append(names, s)
		}
	}
	return names
}
