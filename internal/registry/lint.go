package registry

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/andycondon/loremason/schema"
)

// linkDefs returns the compiled common.json definitions a link field's schema
// refers to: r.SubschemaAt(schema.BaseURL+"common.json#/$defs/links") and
// ".../ref". lint tells a link field by comparing a property's Ref with them by
// pointer, not by its URL's suffix.
func (r *Registry) linkDefs() (links, ref *jsonschema.Schema) {
	return r.SubschemaAt(schema.BaseURL + "common.json#/$defs/links"),
		r.SubschemaAt(schema.BaseURL + "common.json#/$defs/ref")
}

// lint returns every way the named types and their schemas disagree: edges
// and schema link fields, meaning fields, revisions and revisions_inline,
// edge targets that name no type, common edges, sub-record edges that would
// pin, template edge fields, sections in the template body, body tables. It
// is what the whole-registry tests checked, made code. Parse runs it over each
// pack's types, returning each problem as a *SchemaError with RuleLint; the
// core's types are linted by the core's own test, so core refusal tests built
// on edited schemas are unaffected. The layer check isn't in it: checkDeclared
// refuses that already. It follows a property's $ref as itemsSchema does
// before reading its items; a revisable type or sub-record list whose items it
// can't find is a problem, never a panic. Every assertion in it is input
// validation: a pack's schema is untrusted input, so lint returns errors where
// a test would call t.Errorf and never indexes a map or dereferences a schema
// it hasn't checked.
func (r *Registry) lint(names []string) []error {
	links, ref := r.linkDefs()
	isLink := func(s *jsonschema.Schema) bool {
		return s != nil && s.Ref != nil && (s.Ref == links || s.Ref == ref)
	}
	known := []string{"any", "document"}
	for _, n := range r.Names() {
		known = append(known, n)
		for _, field := range slices.Sorted(maps.Keys(r.Types[n].Subrecords)) {
			if sub := r.Types[n].Subrecords[field]; sub != nil {
				known = append(known, sub.Name)
			}
		}
	}
	var errs []error
	for _, name := range names {
		t := r.Types[name]
		if t == nil {
			errs = append(errs, &SchemaError{Type: name, Rule: RuleLint, Err: errors.New("no such type")})
			continue
		}
		bad := func(format string, args ...any) {
			errs = append(errs, &SchemaError{Origin: t.Origin, Type: t.Name, Rule: RuleLint, Err: fmt.Errorf(format, args...)})
		}
		// 1. common edges
		for _, e := range slices.Sorted(maps.Keys(r.CommonEdges)) {
			if got, ok := t.Edges[e]; !ok || !slices.Equal(got.To, r.CommonEdges[e].To) {
				bad("no %s edge, which every type has", e)
			}
		}
		checkTargets := func(prefix string, edges map[string]Edge) {
			for _, e := range slices.Sorted(maps.Keys(edges)) {
				for _, to := range edges[e].To {
					if !slices.Contains(known, to) {
						bad("%sedge %s points at unknown type %q", prefix, e, to)
					}
				}
			}
		}
		var props map[string]*jsonschema.Schema
		if t.Schema == nil {
			bad("no compiled schema")
		} else {
			props = t.Schema.Properties
		}
		if t.Schema != nil {
			// 2. type edges
			checkTargets("", t.Edges)
			for _, e := range slices.Sorted(maps.Keys(t.Edges)) {
				if props[e] == nil {
					bad("edge %s isn't in the schema", e)
				}
			}
			// 3. link fields
			for _, p := range slices.Sorted(maps.Keys(props)) {
				if _, ok := t.Edges[p]; isLink(props[p]) && !ok && p != t.AckViaField {
					bad("link field %s isn't in the registry", p)
				}
			}
			// 4. meaning and identity fields
			for _, f := range slices.Concat(t.Meaning, t.Identity) {
				if f != "body" && props[f] == nil {
					bad("meaning or identity field %s isn't in the schema", f)
				}
			}
			// 5. revisions
			if (props["revisions"] != nil) != t.Revisable {
				bad("revisable and the schema's revisions field disagree")
			} else if t.Revisable {
				if items := itemsSchema(t.Schema, "revisions"); items == nil {
					bad("the schema's revisions field has no entries")
				} else {
					entry := items.Properties
					if (entry["commit"] == nil) != t.RevisionsInline {
						bad("revisions_inline and the schema's commit field disagree")
					}
					for _, f := range t.Meaning {
						if t.RevisionsInline && entry[f] == nil {
							bad("revisions can't keep old %s", f)
						}
					}
				}
			}
			// 6. sub-records
			for _, field := range slices.Sorted(maps.Keys(t.Subrecords)) {
				sub := t.Subrecords[field]
				items := itemsSchema(t.Schema, field)
				if sub == nil || items == nil {
					bad("sub-record %s has no entries in the schema", field)
					continue
				}
				entry := items.Properties
				prefix := "sub-record " + field + ", "
				checkTargets(prefix, sub.Edges)
				for _, e := range slices.Sorted(maps.Keys(sub.Edges)) {
					if entry[e] == nil {
						bad("%sedge %s isn't in the schema", prefix, e)
					}
				}
				for _, p := range slices.Sorted(maps.Keys(entry)) {
					if _, ok := sub.Edges[p]; isLink(entry[p]) && !ok {
						bad("%slink field %s isn't in the registry", prefix, p)
					}
				}
				for _, e := range slices.Sorted(maps.Keys(sub.Edges)) {
					edge := sub.Edges[e]
					for _, n := range r.Names() {
						if to := r.Types[n]; edge.Allows(&to.Kind) && edge.ShouldPin(&to.Kind) {
							bad("%sedge %s would pin %s", prefix, e, to.Name)
						}
					}
				}
			}
		}
		// 7. template edge fields
		for _, f := range t.Template {
			if _, ok := t.Edges[f.Name]; !ok {
				continue
			}
			if f.Placeholder != "" {
				bad("edge field %s is a placeholder", f.Name)
				continue
			}
			if l, ok := f.Value.Plain().([]any); !ok || len(l) != 0 {
				bad("edge field %s is %v, want []", f.Name, f.Value.Plain())
			}
		}
		// 8. sections
		lines := strings.Split(t.Body, "\n")
		for _, section := range t.Sections {
			if !slices.Contains(lines, "## "+section) {
				bad("section %q is not a heading in its body", section)
			}
		}
		// 9. body tables
		cells := func(row string) int {
			return len(strings.Split(strings.Trim(strings.TrimSpace(row), "|"), "|"))
		}
		for i := 0; i+1 < len(lines); i++ {
			head, delim := strings.TrimSpace(lines[i]), strings.TrimSpace(lines[i+1])
			if !strings.HasPrefix(head, "|") || !strings.HasPrefix(strings.ReplaceAll(delim, " ", ""), "|---") {
				continue
			}
			if h, d := cells(head), cells(delim); h != d {
				bad("table %q has %d header cells but %d delimiter cells", head, h, d)
			}
		}
	}
	return errs
}
