// Package registry loads the type registry and the record schemas.
package registry

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"

	"github.com/andycondon/loremason/internal/id"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/suggest"
	"github.com/andycondon/loremason/schema"
)

// FixedFPField is the field a fixed record keeps its fingerprint in.
const FixedFPField = "fp"

// The layers a type can belong to.
const (
	Knowing    = "knowing"
	Committing = "committing"
	Scope      = "scope"
)

// Registry describes every record type.
type Registry struct {
	CommonEdges map[string]Edge  `yaml:"common_edges"` // edges every record type has, such as mentions
	Types       map[string]*Type `yaml:"types"`

	byPrefix map[string]*Type
	byFolder map[string]*Type
	compiler *jsonschema.Compiler
}

// Kind is what a node in the graph can be: a record type, or a kind of
// sub-record such as support_link.
type Kind struct {
	Name     string          `yaml:"type"`     // a record type's name comes from its key in types.yaml
	Edges    map[string]Edge `yaml:"edges"`    // the links its fields may hold; a record type's include the common ones
	Identity []string        `yaml:"identity"` // fields that suggest two records are the same thing
	// Revisable kinds keep a revisions list; links can pin their revisions.
	// Sub-record kinds never are.
	Revisable bool `yaml:"revisable"`
	// Document marks a type whose records are prose we wrote, so evidence can
	// quote them. An edge's To may name `document` for all such types at once.
	Document bool `yaml:"document"`
	// AtMostOne lists statuses at most one entry of a record may have, such as
	// selected. Only a sub-record kind declares it.
	AtMostOne []string `yaml:"at_most_one"`
	// Shown lists the header fields (of a record type), or the entry fields (of
	// a sub-record kind), that show prints as name and value, in this order.
	Shown []string `yaml:"shown"`
}

// ProgressSpec says where a type keeps how far its work has got.
type ProgressSpec struct {
	Field string   `yaml:"field"` // the header field holding the progress
	Done  []string `yaml:"done"`  // the values of Field that mean the work is finished
}

// HeldFileSpec names the fields of a type whose records describe a file kept
// in the workspace: the field holding its workspace-relative path, and the one
// holding its SHA-256.
type HeldFileSpec struct {
	Path   string `yaml:"path"`
	SHA256 string `yaml:"sha256"`
}

// Placeholder is a name in braces that mason new fills in.
type Placeholder string

const (
	PlaceholderTitle Placeholder = "title"
	PlaceholderSlug  Placeholder = "slug"
	PlaceholderToday Placeholder = "today"
	PlaceholderNow   Placeholder = "now"
)

var placeholders = []Placeholder{PlaceholderTitle, PlaceholderSlug, PlaceholderToday, PlaceholderNow}

// TemplateField is one header field of a type's template.
type TemplateField struct {
	Name        string
	Value       record.Out  // the fixed value; zero when Placeholder is set
	Placeholder Placeholder // "" for a fixed value
}

// Type is one record type.
type Type struct {
	Kind             `yaml:",inline"`
	Prefix           string           `yaml:"prefix"`            // the ID prefix: bel for bel_7k3m9q
	Layer            string           `yaml:"layer"`             // Knowing, Committing or Scope
	RevisionsInline  bool             `yaml:"revisions_inline"`  // old wording is kept in the file, not left to git
	Meaning          []string         `yaml:"meaning"`           // fields a fingerprint covers; "body" for the body
	Fixed            bool             `yaml:"fixed"`             // the record never changes once written; it keeps its own fp (evidence)
	StatusFrom       string           `yaml:"status_from"`       // an edge of the type: a record with no status of its own takes its status from that edge's target (a step from its plan)
	Sealed           Sealed           `yaml:"sealed"`            // when the current revision is sealed by state, not only by a pin
	Closed           []string         `yaml:"closed"`            // statuses meaning the record is no longer in force; each is one of the schema's statuses
	Fallen           []string         `yaml:"fallen"`            // statuses meaning the record no longer holds; each is one of the schema's statuses
	Subrecords       map[string]*Kind `yaml:"subrecords"`        // by the field that lists them
	TemplateText     string           `yaml:"template"`          // the template as types.yaml writes it; Load parses it into Template, and nothing else reads it
	Body             string           `yaml:"body"`              // the body `mason new` writes
	Sections         []string         `yaml:"sections"`          // the level-2 headings a record's body must have, such as Intent for a task
	ReadySections    []string         `yaml:"ready_sections"`    // the level-2 headings that must hold written text before the record's content can leave the graph; each is one of Sections
	OptionalSections []string         `yaml:"optional_sections"` // the level-2 headings the template says to delete when empty
	Progress         *ProgressSpec    `yaml:"progress"`          // the header field holding how far the work has got, and the values meaning it is finished
	TrackedBy        string           `yaml:"tracked_by"`        // the edge that, when a record has a link by it, means the record's content and state live elsewhere
	TrackedFP        string           `yaml:"tracked_fp"`        // the header field holding the fingerprint of the tracked issue's content as last acknowledged; outside the meaning, so writing it opens no revision
	DropField        string           `yaml:"drop_field"`        // the header field whose presence means the record was given up on
	SessionAttached  bool             `yaml:"session_attached"`  // mason new attaches records of this type to the session's activity
	HeldFile         *HeldFileSpec    `yaml:"held_file"`         // the header fields holding the workspace-relative path and SHA-256 of the file the record describes
	StatusField      string           `yaml:"status_field"`      // the header field holding the type's status; "" means status
	Where            string           `yaml:"where"`             // the heading mason where lists the type's records under, with their status; "" for none

	Template []TemplateField    `yaml:"-"` // the header fields mason new writes after id and title, in order
	Schema   *jsonschema.Schema `yaml:"-"`
	// Settleable is set when a link can settle the type's records: some edge
	// that settles names it as a target (a question).
	Settleable bool `yaml:"-"`
}

// Sealed says when a record's current revision is sealed by state. Status
// lists the statuses that seal it, those of the record that holds its status
// (its own, or the one its type's StatusFrom leads to). Settled seals a record
// once a link settles it (a question). The zero value seals nothing.
type Sealed struct {
	Status  []string `yaml:"status"`
	Settled bool     `yaml:"settled"`
}

// Edge is a kind of link.
type Edge struct {
	To         []string `yaml:"to"`         // the types it may point at, or any
	Propagates bool     `yaml:"propagates"` // a change in the target means the record needs a re-check
	Pinned     *bool    `yaml:"pinned"`     // whether the link pins its target; nil means as Propagates
	Settles    []string `yaml:"settles"`    // the source's statuses at which the link settles its target; each is one of the source type's statuses
	Pending    []string `yaml:"pending"`    // the source's statuses at which the link is an answer still waiting; each is one of the source type's statuses
	// Constraints the check reports as warnings.
	Within       string   `yaml:"within"`        // another edge of the same type: the target's parent record must be a target of the source's link by that edge
	TargetStatus []string `yaml:"target_status"` // the statuses the target should be in; each is one of every target type's statuses
	OneInForce   bool     `yaml:"one_in_force"`  // at most one source in force (and, for an edge that settles, settling) per target
	// WarnOtherTypes makes a link to a type outside To a warning, not an error.
	WarnOtherTypes bool `yaml:"warn_other_types"`
}

// ShouldPin reports whether a link of this edge to a node of kind target
// records the target's revision and fingerprint: the edge is pinned, and the
// target keeps revisions.
func (e Edge) ShouldPin(target *Kind) bool {
	pinned := e.Propagates
	if e.Pinned != nil {
		pinned = *e.Pinned
	}
	return pinned && target.Revisable
}

// Allows reports whether the edge may point at a node of kind k.
func (e Edge) Allows(k *Kind) bool {
	return slices.Contains(e.To, "any") || slices.Contains(e.To, k.Name) || (k.Document && slices.Contains(e.To, "document"))
}

// Folder is the folder under graph/ that holds the type's records.
func (t *Type) Folder() string { return strings.ReplaceAll(t.Name, "_", "-") }

// MeaningFields are the header fields a fingerprint covers. Whether the body
// counts too is BodyIsMeaning.
func (t *Type) MeaningFields() []string {
	var fields []string
	for _, f := range t.Meaning {
		if f != "body" {
			fields = append(fields, f)
		}
	}
	return fields
}

// BodyIsMeaning reports whether a fingerprint covers the body, as for
// documents, rather than only header fields, as for beliefs.
func (t *Type) BodyIsMeaning() bool { return slices.Contains(t.Meaning, "body") }

// IsFallen reports whether status is one the type lists as fallen, so a
// commitment relying on a record in it needs another look.
func (t *Type) IsFallen(status string) bool { return slices.Contains(t.Fallen, status) }

// IsClosed reports whether status is one the type lists as closed, so a
// record in it is no longer in force and a fallen target doesn't reopen it.
func (t *Type) IsClosed(status string) bool { return slices.Contains(t.Closed, status) }

// field returns the type's schema for a header field, following references,
// or nil when the type has no such field.
func (t *Type) field(name string) *jsonschema.Schema {
	s := t.Schema.Properties[name]
	for s != nil && s.Enum == nil && s.Default == nil && s.Ref != nil {
		s = s.Ref
	}
	return s
}

// StatusName is the header field that holds the type's status: StatusField,
// or status.
func (t *Type) StatusName() string {
	if t.StatusField != "" {
		return t.StatusField
	}
	return "status"
}

// entryField returns the schema of a field of the entries in the sub-record
// list `list`, following references, or nil when the type has no such list or
// its entries no such field.
func (t *Type) entryField(list, name string) *jsonschema.Schema {
	s := t.Schema.Properties[list]
	for s != nil && s.Items2020 == nil && s.Ref != nil {
		s = s.Ref
	}
	if s == nil {
		return nil
	}
	items := s.Items2020
	if items == nil {
		return nil
	}
	f := items.Properties[name]
	for f != nil && f.Enum == nil && f.Default == nil && f.Ref != nil {
		f = f.Ref
	}
	return f
}

// SingleLink reports whether name is an edge of the type whose field takes one
// link, not a list of them, such as generated_by.
func (t *Type) SingleLink(name string) bool {
	s := t.field(name)
	_, isEdge := t.Edges[name]
	return isEdge && s != nil && s.Types != nil && !slices.Contains(s.Types.ToStrings(), "array")
}

// Default returns the default the schema declares for a header field, such
// as todo for a task's progress, or "" when it declares none.
func (t *Type) Default(field string) string {
	s := t.field(field)
	if s == nil || s.Default == nil {
		return ""
	}
	str, _ := (*s.Default).(string)
	return str
}

// statuses lists the values the type's schema allows for status, or nil when
// it has no status or doesn't list them.
func (t *Type) statuses() []string {
	s := t.field(t.StatusName())
	if s == nil || s.Enum == nil {
		return nil
	}
	var out []string
	for _, v := range s.Enum.Values {
		if str, ok := v.(string); ok {
			out = append(out, str)
		}
	}
	return out
}

// checkStatusField reports a status_field that is status itself, isn't a
// field of the type's schema, has no enum there, or sits beside a status field.
func (t *Type) checkStatusField() error {
	f := t.StatusField
	if f == "" {
		return nil
	}
	if f == "status" {
		return fmt.Errorf("types.yaml: %s has status_field `status`; leave it out, since status is the default", t.Name)
	}
	s := t.field(f)
	if s == nil {
		return fmt.Errorf("types.yaml: %s has status_field `%s`, but its schema has no such field", t.Name, f)
	}
	if s.Enum == nil {
		return fmt.Errorf("types.yaml: %s has status_field `%s`, but its schema lists no values for it", t.Name, f)
	}
	if t.Schema.Properties["status"] != nil {
		return fmt.Errorf("types.yaml: %s has status_field `%s`, but its schema also has a status field; a type keeps its status in one field", t.Name, f)
	}
	return nil
}

// checkShown reports a shown field of the type that its schema lacks, that is
// a link or a sub-record list, or that isn't a single value.
func (t *Type) checkShown() error {
	for _, name := range t.Shown {
		s := t.field(name)
		if s == nil {
			return fmt.Errorf("types.yaml: %s shows `%s`, but its schema has no such field", t.Name, name)
		}
		_, isEdge := t.Edges[name]
		if _, isList := t.Subrecords[name]; isEdge || isList {
			return fmt.Errorf("types.yaml: %s shows `%s`, but it is a link or a sub-record list", t.Name, name)
		}
		if !singleValue(s) {
			return fmt.Errorf("types.yaml: %s shows `%s`, but it isn't a single value", t.Name, name)
		}
	}
	return nil
}

// singleValue reports whether a schema is neither an array nor an object.
func singleValue(s *jsonschema.Schema) bool {
	if s.Types == nil {
		return true
	}
	types := s.Types.ToStrings()
	return !slices.Contains(types, "array") && !slices.Contains(types, "object")
}

// checkSubrecords reports an at_most_one on the type itself, and, for each
// sub-record list, an at_most_one status or a shown field that the entries'
// schema lacks, or a shown field that is a link or isn't a single value.
func (t *Type) checkSubrecords() error {
	if len(t.AtMostOne) > 0 {
		return fmt.Errorf("types.yaml: %s has at_most_one, but only a sub-record list can declare it", t.Name)
	}
	for _, list := range slices.Sorted(maps.Keys(t.Subrecords)) {
		k := t.Subrecords[list]
		if len(k.AtMostOne) > 0 {
			st := t.entryField(list, "status")
			for _, v := range k.AtMostOne {
				if st == nil || st.Enum == nil || !slices.Contains(st.Enum.Values, any(v)) {
					return fmt.Errorf("types.yaml: the %s list of %s has at_most_one `%s`, but its entries' schema has no such status", list, t.Name, v)
				}
			}
		}
		for _, name := range k.Shown {
			s := t.entryField(list, name)
			if s == nil {
				return fmt.Errorf("types.yaml: the %s list of %s shows `%s`, but its entries' schema has no such field", list, t.Name, name)
			}
			if _, isEdge := k.Edges[name]; isEdge {
				return fmt.Errorf("types.yaml: the %s list of %s shows `%s`, but it is a link or a sub-record list", list, t.Name, name)
			}
			if !singleValue(s) {
				return fmt.Errorf("types.yaml: the %s list of %s shows `%s`, but it isn't a single value", list, t.Name, name)
			}
		}
	}
	return nil
}

// checkSections reports a ready section the type's Sections lacks, a name
// repeated within ReadySections or OptionalSections, and a name in both.
// Names are compared without case, as headings are matched.
func (t *Type) checkSections() error {
	for _, k := range []struct {
		key  string
		list []string
	}{{"ready_sections", t.ReadySections}, {"optional_sections", t.OptionalSections}} {
		for i, name := range k.list {
			if slices.ContainsFunc(k.list[:i], func(o string) bool { return strings.EqualFold(o, name) }) {
				return fmt.Errorf("types.yaml: %s lists `%s` twice in %s", t.Name, name, k.key)
			}
		}
	}
	for _, name := range t.ReadySections {
		if !slices.ContainsFunc(t.Sections, func(o string) bool { return strings.EqualFold(o, name) }) {
			return fmt.Errorf("types.yaml: %s lists `%s` as a ready section, but it isn't one of its sections", t.Name, name)
		}
		if slices.ContainsFunc(t.OptionalSections, func(o string) bool { return strings.EqualFold(o, name) }) {
			return fmt.Errorf("types.yaml: %s lists `%s` as both ready and optional; a section is one or the other", t.Name, name)
		}
	}
	return nil
}

// checkBehaviour reports a progress field or drop field the type's schema
// lacks, a progress field with no enum, a done value outside it, an empty or
// repeated done list, a tracked_by that isn't one of the type's edges, and a
// tracked_fp with no tracked_by, no schema field, or a place in the meaning.
func (t *Type) checkBehaviour() error {
	if t.DropField != "" && t.field(t.DropField) == nil {
		return fmt.Errorf("types.yaml: %s has drop_field `%s`, but its schema has no such field", t.Name, t.DropField)
	}
	if t.TrackedBy != "" {
		if _, ok := t.Edges[t.TrackedBy]; !ok {
			return fmt.Errorf("types.yaml: %s has tracked_by `%s`, but it isn't one of its edges", t.Name, t.TrackedBy)
		}
	}
	if t.TrackedFP != "" {
		if t.TrackedBy == "" {
			return fmt.Errorf("types.yaml: %s has tracked_fp `%s`, but no tracked_by", t.Name, t.TrackedFP)
		}
		if t.field(t.TrackedFP) == nil {
			return fmt.Errorf("types.yaml: %s has tracked_fp `%s`, but its schema has no such field", t.Name, t.TrackedFP)
		}
		if slices.Contains(t.Meaning, t.TrackedFP) {
			return fmt.Errorf("types.yaml: %s has tracked_fp `%s`, but it is one of its meaning fields", t.Name, t.TrackedFP)
		}
	}
	p := t.Progress
	if p == nil {
		return nil
	}
	f := t.field(p.Field)
	if f == nil {
		return fmt.Errorf("types.yaml: %s has progress field `%s`, but its schema has no such field", t.Name, p.Field)
	}
	if f.Enum == nil {
		return fmt.Errorf("types.yaml: %s has progress field `%s`, but its schema lists no values for it", t.Name, p.Field)
	}
	if len(p.Done) == 0 {
		return fmt.Errorf("types.yaml: %s has progress with no done values", t.Name)
	}
	for i, v := range p.Done {
		if slices.Contains(p.Done[:i], v) {
			return fmt.Errorf("types.yaml: %s lists `%s` twice in progress done", t.Name, v)
		}
		if !slices.Contains(f.Enum.Values, any(v)) {
			return fmt.Errorf("types.yaml: %s lists `%s` as a done progress, but its schema doesn't allow it for `%s`", t.Name, v, p.Field)
		}
	}
	return nil
}

// checkHeldFile reports a held_file that names no path field or no sha256
// field, names one field for both, or names a field the type's schema lacks.
func (t *Type) checkHeldFile() error {
	h := t.HeldFile
	if h == nil {
		return nil
	}
	if h.Path == "" {
		return fmt.Errorf("types.yaml: %s has held_file with no path field", t.Name)
	}
	if h.SHA256 == "" {
		return fmt.Errorf("types.yaml: %s has held_file with no sha256 field", t.Name)
	}
	if h.Path == h.SHA256 {
		return fmt.Errorf("types.yaml: %s has held_file naming `%s` for both path and sha256", t.Name, h.Path)
	}
	if t.field(h.Path) == nil {
		return fmt.Errorf("types.yaml: %s has held_file path `%s`, but its schema has no such field", t.Name, h.Path)
	}
	if t.field(h.SHA256) == nil {
		return fmt.Errorf("types.yaml: %s has held_file sha256 `%s`, but its schema has no such field", t.Name, h.SHA256)
	}
	return nil
}

// checkStatuses reports a fallen or closed status the type's schema doesn't
// allow, and a settles or pending status on one of the type's edges that it
// doesn't allow either.
func (t *Type) checkStatuses() error {
	for _, k := range []struct {
		key  string
		list []string
	}{{"fallen", t.Fallen}, {"closed", t.Closed}} {
		for _, st := range k.list {
			if !slices.Contains(t.statuses(), st) {
				return fmt.Errorf("types.yaml: %s lists `%s` as %s, but its schema has no such status", t.Name, st, k.key)
			}
		}
	}
	for _, st := range t.Fallen {
		if slices.Contains(t.Closed, st) {
			return fmt.Errorf("types.yaml: %s lists `%s` as both fallen and closed; a status is one or the other", t.Name, st)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(t.Edges)) {
		e := t.Edges[name]
		for _, k := range []struct {
			key  string
			list []string
		}{{"settles", e.Settles}, {"pending", e.Pending}} {
			for _, st := range k.list {
				if !slices.Contains(t.statuses(), st) {
					return fmt.Errorf("types.yaml: the %s edge of %s lists `%s` as %s, but its schema has no such status", name, t.Name, st, k.key)
				}
			}
		}
	}
	return nil
}

// checkSealed reports a status_from that isn't an edge of the type, and a
// sealed status that neither the type's schema nor, with status_from, a target
// of that edge allows.
func (r *Registry) checkSealed(t *Type) error {
	s := t.Sealed
	statuses := t.statuses()
	if t.StatusFrom != "" {
		e, ok := t.Edges[t.StatusFrom]
		if !ok {
			return fmt.Errorf("types.yaml: %s takes its status from `%s`, but it has no such edge", t.Name, t.StatusFrom)
		}
		if !t.SingleLink(t.StatusFrom) {
			return fmt.Errorf("types.yaml: %s takes its status from `%s`, but that field is a list; a record takes its status from one record", t.Name, t.StatusFrom)
		}
		for _, to := range e.To {
			if target := r.Types[to]; target != nil {
				statuses = append(statuses, target.statuses()...)
			}
		}
	}
	for _, st := range s.Status {
		if !slices.Contains(statuses, st) {
			return fmt.Errorf("types.yaml: %s is sealed at `%s`, but its schema has no such status", t.Name, st)
		}
	}
	return nil
}

// checkConstraints reports a within that isn't another edge of the type, and
// a target_status that a target type's schema doesn't allow.
func (r *Registry) checkConstraints(t *Type) error {
	for _, name := range slices.Sorted(maps.Keys(t.Edges)) {
		e := t.Edges[name]
		if e.Within != "" {
			if _, ok := t.Edges[e.Within]; !ok || e.Within == name {
				return fmt.Errorf("types.yaml: the %s edge of %s is within `%s`, but %s has no such other edge", name, t.Name, e.Within, t.Name)
			}
			for _, to := range e.To {
				if !r.isSubrecordKind(to) {
					return fmt.Errorf("types.yaml: the %s edge of %s is within `%s`, so each target must be a sub-record type, not `%s`", name, t.Name, e.Within, to)
				}
			}
		}
		for _, st := range e.TargetStatus {
			for _, to := range e.To {
				target := r.Types[to]
				if target == nil {
					return fmt.Errorf("types.yaml: the %s edge of %s has a target_status, so each target must be a record type, not `%s`", name, t.Name, to)
				}
				if !slices.Contains(target.statuses(), st) {
					return fmt.Errorf("types.yaml: the %s edge of %s lists `%s` as target_status, but %s has no such status", name, t.Name, st, to)
				}
			}
		}
	}
	return nil
}

// checkPropagation reports a propagating edge on a type outside the committing
// layer, or on one of its sub-records. The graph's concerns assume that every
// source of a propagating edge is committing.
func (t *Type) checkPropagation() error {
	if t.Layer == Committing {
		return nil
	}
	kinds := []*Kind{&t.Kind}
	for _, field := range slices.Sorted(maps.Keys(t.Subrecords)) {
		kinds = append(kinds, t.Subrecords[field])
	}
	for _, k := range kinds {
		for _, name := range slices.Sorted(maps.Keys(k.Edges)) {
			if k.Edges[name].Propagates {
				return fmt.Errorf("types.yaml: the %s edge of %s propagates, but %s is in the %s layer; only a committing record can rest on another", name, k.Name, t.Name, t.Layer)
			}
		}
	}
	return nil
}

// isSubrecordKind reports whether a name is a kind of sub-record, such as
// option, of some record type.
func (r *Registry) isSubrecordKind(name string) bool {
	for _, t := range r.Types {
		for _, k := range t.Subrecords {
			if k.Name == name {
				return true
			}
		}
	}
	return false
}

// checkDocument reports the first rule a document type breaks. Documents all
// have the same shape, so any of them can be quoted or attributed the same way.
func (t *Type) checkDocument() error {
	if !t.Document {
		return nil
	}
	bad := func(rule string) error {
		return fmt.Errorf("types.yaml: %s is a document, so %s", t.Name, rule)
	}
	if !t.Revisable || t.RevisionsInline {
		return bad("it must be revisable, with its revisions left to git (revisions_inline: false)")
	}
	if !slices.Contains(t.Meaning, "title") || !t.BodyIsMeaning() {
		return bad("its meaning must cover title and body")
	}
	for _, l := range []struct{ edge, to string }{{"generated_by", "activity"}, {"attributed_to", "actor"}} {
		if !slices.Contains(t.Edges[l.edge].To, l.to) {
			return bad(fmt.Sprintf("it must have a %s edge to %s", l.edge, l.to))
		}
		if t.Schema.Properties[l.edge] == nil {
			return bad(fmt.Sprintf("its schema must have a %s field", l.edge))
		}
	}
	return nil
}

// loadTemplate parses TemplateText into Template. A placeholder is a whole,
// unquoted top-level value; any other {name}, or a placeholder anywhere
// deeper or inside text, is refused, as are the fields mason new writes itself.
func (t *Type) loadTemplate() error {
	fields, err := record.ParseFields(t.TemplateText)
	if err != nil {
		return fmt.Errorf("types.yaml: the template of %s: %v", t.Name, err)
	}
	t.Template = nil
	for _, f := range fields {
		if slices.Contains([]string{"id", "title", "created"}, f.Key) {
			return fmt.Errorf("types.yaml: the template of %s has `%s`, which mason new writes itself", t.Name, f.Key)
		}
		plain := f.Val.Plain()
		if m, ok := plain.(map[string]any); ok {
			if key := onlyNullKey(m); key != "" {
				if !slices.Contains(placeholders, Placeholder(key)) {
					return fmt.Errorf("types.yaml: the template of %s has {%s} in `%s`, which isn't a placeholder; the placeholders are {title}, {slug}, {today} and {now}", t.Name, key, f.Key)
				}
				t.Template = append(t.Template, TemplateField{Name: f.Key, Placeholder: Placeholder(key)})
				continue
			}
		}
		if p := nestedPlaceholder(plain); p != "" {
			return fmt.Errorf("types.yaml: the template of %s puts {%s} inside `%s`; a placeholder must be the whole value, unquoted", t.Name, p, f.Key)
		}
		t.Template = append(t.Template, TemplateField{Name: f.Key, Value: f.Val})
	}
	return nil
}

// onlyNullKey returns the key of a one-key map whose value is nil, or "".
func onlyNullKey(m map[string]any) string {
	for key, v := range m {
		if len(m) == 1 && v == nil {
			return key
		}
	}
	return ""
}

// nestedPlaceholder returns the first placeholder-like thing inside v, or "":
// text holding {name}, a one-key map with a nil value (a {name} that isn't a
// whole top-level value), or a map with a placeholder key and a nil value.
func nestedPlaceholder(v any) string {
	switch v := v.(type) {
	case string:
		for _, p := range placeholders {
			if strings.Contains(v, "{"+string(p)+"}") {
				return string(p)
			}
		}
	case []any:
		for _, item := range v {
			if p := nestedPlaceholder(item); p != "" {
				return p
			}
		}
	case map[string]any:
		if key := onlyNullKey(v); key != "" {
			return key
		}
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if v[key] == nil && slices.Contains(placeholders, Placeholder(key)) {
				return key
			}
		}
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if p := nestedPlaceholder(v[key]); p != "" {
				return p
			}
		}
	}
	return ""
}

// checkFixed reports a fixed type that is also revisable, since a record is
// one or the other, and one whose schema has no fp field to keep the
// fingerprint in.
func (t *Type) checkFixed() error {
	switch {
	case !t.Fixed:
		return nil
	case t.Revisable:
		return fmt.Errorf("types.yaml: %s is fixed, so it can't also be revisable; a record is either revisable or fixed", t.Name)
	case t.Schema.Properties[FixedFPField] == nil:
		return fmt.Errorf("types.yaml: %s is fixed, so its schema must have an fp field", t.Name)
	}
	return nil
}

// Validate checks a record's fields, as plain values, against the type's schema.
func (t *Type) Validate(fields map[string]any) error { return t.Schema.Validate(fields) }

// Find returns a type by its name or its folder's name, so design_doc and
// design-doc both work. When there's none, the error suggests what was meant.
func (r *Registry) Find(name string) (*Type, error) {
	if t := r.Types[name]; t != nil {
		return t, nil
	}
	if t := r.byFolder[name]; t != nil {
		return t, nil
	}
	if s := suggest.Near(name, r.Names()); s != "" {
		return nil, fmt.Errorf("unknown record type `%s`; did you mean `%s`?", name, s)
	}
	return nil, fmt.Errorf("unknown record type `%s`; the types are %s", name, strings.Join(r.Names(), ", "))
}

// TypeOfID returns the type an ID's prefix names, or nil when the text isn't
// an ID or no type has its prefix.
func (r *Registry) TypeOfID(s string) *Type {
	prefix, ok := id.Prefix(s)
	if !ok {
		return nil
	}
	return r.byPrefix[prefix]
}

// WhereTypes lists the types that declare a where heading, by name.
func (r *Registry) WhereTypes() []*Type {
	var out []*Type
	for _, n := range r.Names() {
		if t := r.Types[n]; t.Where != "" {
			out = append(out, t)
		}
	}
	return out
}

// ByPrefix returns the type with an ID prefix, or nil.
func (r *Registry) ByPrefix(p string) *Type { return r.byPrefix[p] }

// ByFolder returns the type a folder holds, or nil.
func (r *Registry) ByFolder(f string) *Type { return r.byFolder[f] }

// Folders lists the type folders in order.
func (r *Registry) Folders() []string {
	var folders []string
	for _, t := range r.Types {
		folders = append(folders, t.Folder())
	}
	slices.Sort(folders)
	return folders
}

// Names lists the type names in order.
func (r *Registry) Names() []string {
	var names []string
	for n := range r.Types {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// SessionAttached lists the names of the types that attach to the session's
// activity (Type.SessionAttached), in order.
func (r *Registry) SessionAttached() []string {
	var names []string
	for n, t := range r.Types {
		if t.SessionAttached {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names
}

// SubschemaAt returns the compiled schema at a location a validation error
// names, or nil.
func (r *Registry) SubschemaAt(url string) *jsonschema.Schema {
	s, err := r.compiler.Compile(url)
	if err != nil {
		return nil
	}
	return s
}

// Load returns the registry built into the program. It panics if the
// embedded schemas don't compile, which the tests rule out.
func Load() *Registry { return load() }

var load = sync.OnceValue(func() *Registry {
	r, err := Parse(schema.FS)
	if err != nil {
		panic("the embedded schemas are broken: " + err.Error())
	}
	return r
})

// Parse builds the registry from the schema files in fsys.
func Parse(fsys fs.FS) (*Registry, error) {
	data, err := fs.ReadFile(fsys, "types.yaml")
	if err != nil {
		return nil, err
	}
	r := &Registry{byPrefix: map[string]*Type{}, byFolder: map[string]*Type{}, compiler: jsonschema.NewCompiler()}
	r.compiler.RegisterFormat(&jsonschema.Format{Name: "calendar-date", Validate: calendarDate})
	r.compiler.AssertFormat()
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(r); err != nil {
		return nil, fmt.Errorf("types.yaml: %w", err)
	}
	files, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if err := r.compiler.AddResource(schema.BaseURL+f, doc); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
	}
	for name, t := range r.Types {
		t.Name = name
		if t.Edges == nil {
			t.Edges = map[string]Edge{}
		}
		for e, edge := range r.CommonEdges {
			t.Edges[e] = edge
		}
		if other := r.byPrefix[t.Prefix]; other != nil {
			return nil, fmt.Errorf("%s and %s share the prefix %s", name, other.Name, t.Prefix)
		}
		r.byPrefix[t.Prefix], r.byFolder[t.Folder()] = t, t
		if t.Schema, err = r.compiler.Compile(schema.BaseURL + t.Folder() + ".json"); err != nil {
			return nil, err
		}
		if err := t.checkStatusField(); err != nil {
			return nil, err
		}
		if err := t.checkStatuses(); err != nil {
			return nil, err
		}
		if err := t.checkSections(); err != nil {
			return nil, err
		}
		if err := t.checkBehaviour(); err != nil {
			return nil, err
		}
		if err := t.checkShown(); err != nil {
			return nil, err
		}
		if err := t.checkSubrecords(); err != nil {
			return nil, err
		}
		if err := t.checkHeldFile(); err != nil {
			return nil, err
		}
		if err := t.checkDocument(); err != nil {
			return nil, err
		}
		if err := t.checkFixed(); err != nil {
			return nil, err
		}
		if err := t.loadTemplate(); err != nil {
			return nil, err
		}
	}
	for _, t := range r.Types {
		for _, e := range t.Edges {
			if len(e.Settles) == 0 {
				continue
			}
			for _, to := range e.To {
				if target := r.Types[to]; target != nil {
					target.Settleable = true
				}
			}
		}
	}
	headings := map[string]string{}
	for _, t := range r.WhereTypes() {
		if other, ok := headings[t.Where]; ok {
			return nil, fmt.Errorf("types.yaml: %s and %s both use the where heading `%s`", other, t.Name, t.Where)
		}
		headings[t.Where] = t.Name
	}
	for _, name := range r.Names() {
		if err := r.checkSealed(r.Types[name]); err != nil {
			return nil, err
		}
		if err := r.checkConstraints(r.Types[name]); err != nil {
			return nil, err
		}
		if err := r.Types[name].checkPropagation(); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// ParseTime parses a date or a time as common.json's time allows: a date
// alone is midnight UTC, and a time with no offset is UTC. ok is false when
// the text isn't one. The schema's format check and the graph's reading of
// observed_at both use it, so what validates is what can be compared.
func ParseTime(s string) (t time.Time, ok bool) {
	v := strings.TrimSpace(s)
	if len(v) > 10 {
		v = v[:10] + "T" + strings.Join(strings.Fields(v[11:]), "") // the separator may be a t or a space
	}
	v = strings.Replace(v, "z", "Z", 1)
	for _, layout := range []string{
		time.DateOnly,
		"2006-01-02T15:04:05.999999999Z07:00", "2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04Z07:00", "2006-01-02T15:04",
	} {
		if t, err := time.Parse(layout, v); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

var looksLikeDate = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}`)

// calendarDate checks that text starting with a date names a real day, such
// as no 30 February, and a time of day that exists, such as no 24:00. The
// schema's pattern checks the rest of the shape.
func calendarDate(v any) error {
	s, ok := v.(string)
	if !ok || !looksLikeDate.MatchString(s) {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, s[:len(time.DateOnly)]); err != nil {
		return fmt.Errorf("there's no such day")
	}
	if _, ok := ParseTime(s); !ok {
		return fmt.Errorf("there's no such time")
	}
	return nil
}
