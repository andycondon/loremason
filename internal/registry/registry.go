// Package registry loads the type registry and the record schemas.
package registry

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	"github.com/andycondon/loremason/internal/id"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/suggest"
	"github.com/andycondon/loremason/internal/words"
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
	Spec        *Spec            `yaml:"spec"`         // nil when types.yaml has none
	Types       map[string]*Type `yaml:"types"`

	byPrefix       map[string]*Type // every type's prefix, and its former ones
	byFolder       map[string]*Type
	byFormerFolder map[string]*Type // the folders types were once kept in (Type.Formerly)
	compiler       *jsonschema.Compiler

	owners    map[string]Owner // every type and sub-record kind name
	byAddress map[string]Owner // the address of each pack schema
	hasher    hash.Hash        // takes every file Parse reads
	hash      string
	loose     *Type // the one type that declares taken_in_by; nil for none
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
	// StatusField is the field that holds the kind's status, when it isn't
	// status (a part's lifecycle); "" means status.
	StatusField string `yaml:"status_field"`
	// Shown lists the header fields (of a record type), or the entry fields (of
	// a sub-record kind), that show prints as name and value, in this order.
	Shown []string `yaml:"shown"`

	// schema is the JSON Schema of the object the kind's fields are in: the
	// record's schema for a type, the list's items schema for a sub-record
	// kind. Parse sets it; it is nil for a kind built by hand.
	schema *jsonschema.Schema
}

// SubKind is a kind of sub-record, which a record type lists in one of its
// header fields.
type SubKind struct {
	Kind `yaml:",inline"`
	// AtMostOne lists statuses of which at most one entry of a record's list
	// has any, as one shared count: at most one entry has any of these
	// statuses. A bill-of-materials line allows one selected candidate. Only
	// a sub-record kind declares it.
	AtMostOne []string `yaml:"at_most_one"`
}

// ProgressSpec says where a type keeps how far its work has got.
type ProgressSpec struct {
	Field string   `yaml:"field"` // the header field holding the progress
	Done  []string `yaml:"done"`  // the values of Field that mean the work is finished
}

// HeldFileSpec names the fields of a type whose records describe a file kept
// in the workspace or in a product's checkout: the field holding its path
// (workspace-relative, or "<product>:<path>" inside a product's checkout), and
// the one holding its SHA-256. mason validate and mason rehash read the file.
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
	Prefix           string              `yaml:"prefix"`            // the ID prefix: bel for bel_7k3m9q
	Layer            string              `yaml:"layer"`             // Knowing, Committing or Scope
	RevisionsInline  bool                `yaml:"revisions_inline"`  // old wording is kept in the file, not left to git
	Meaning          []string            `yaml:"meaning"`           // fields a fingerprint covers; "body" for the body
	Fixed            bool                `yaml:"fixed"`             // the record never changes once written; it keeps its own fp (evidence)
	StatusFrom       *StatusFrom         `yaml:"status_from"`       // where a record whose own status is empty or in force takes its status from (a step from its plan); nil for none
	Sealed           Sealed              `yaml:"sealed"`            // when the current revision is sealed by state, not only by a pin
	Closed           []string            `yaml:"closed"`            // statuses meaning the record is no longer in force; each is one of the schema's statuses
	Fallen           []string            `yaml:"fallen"`            // statuses meaning the record no longer holds; each is one of the schema's statuses
	Subrecords       map[string]*SubKind `yaml:"subrecords"`        // by the field that lists them
	TemplateText     string              `yaml:"template"`          // the template as types.yaml writes it; Parse parses it into Template, and nothing else reads it
	Body             string              `yaml:"body"`              // the body `mason new` writes
	Sections         []string            `yaml:"sections"`          // the level-2 headings a record's body must have, such as Intent for a task
	ReadySections    []string            `yaml:"ready_sections"`    // the level-2 headings that must hold written text before the record's content can leave the graph; each is one of Sections
	OptionalSections []string            `yaml:"optional_sections"` // the level-2 headings the template says to delete when empty
	Progress         *ProgressSpec       `yaml:"progress"`          // the header field holding how far the work has got, and the values meaning it is finished
	TrackedBy        string              `yaml:"tracked_by"`        // the edge that, when a record has a link by it, means the record's content and state live elsewhere
	AckField         string              `yaml:"ack_field"`         // the header field holding the acknowledged fingerprint of the content tracked at the record's url (an issue's artifact: acked_fp); outside the meaning, so writing it opens no revision; mason writes it on first fetch, with rehash -m, and in sync's one-time move
	AckViaField      string              `yaml:"ack_via_field"`     // the header field holding the evidence for the current acknowledgement (acked_via); outside the meaning; rehash -m writes it in the same plan as the acknowledgement; needs held_file or ack_field
	OldAckField      string              `yaml:"old_ack_field"`     // the header field, outside the meaning, where older workspaces held the acknowledgement on the tracked record (a task's issue_fp); needs tracked_by, and every type that edge leads to declares ack_field; only sync's move and validate read it
	StatusSetField   string              `yaml:"status_set_field"`  // the header field where mason status writes what it set: the status, and the session and actor
	Locked           *Reopen             `yaml:"-"`                 // on a type whose status another type's status_from reopens (a PRD, by its requirements): the statuses at which its records are locked, and the one reopening sets; nil: never locked
	DropField        string              `yaml:"drop_field"`        // the header field whose presence means the record was given up on
	SessionAttached  bool                `yaml:"session_attached"`  // mason new attaches records of this type to the session's activity
	OutdatedLinks    *LinkRule           `yaml:"outdated_links"`    // a record in force whose links by Edge to To all lead to one of Status has drifted; validate warns
	RequiresLink     *RequiresLink       `yaml:"requires_link"`     // a record should have a link that counts by Edge once its scope has a ScopeHas in force; validate warns (see RequiresLink)
	HeldFile         *HeldFileSpec       `yaml:"held_file"`         // the header fields holding the path (workspace-relative or <product>:<path>) and SHA-256 of the file the record describes
	Where            string              `yaml:"where"`             // the heading mason where lists the type's records under, with their status; "" for none
	List             *ListSpec           `yaml:"list"`              // the list of member records mason sync writes into the body (a PRD's requirements); nil for none
	TakenInBy        *InboundEdge        `yaml:"taken_in_by"`       // the type whose records in force take a record of this type in by a link (an idea, by a PRD's draws_on); nil for none
	CodeModel        *InboundEdge        `yaml:"code_model"`        // the type whose records, linking to a record of this type, are its code model (a task's plan, by derived_from); nil for none, and mason gate passes the record on its status alone
	Formerly         *Former             `yaml:"formerly"`          // the folder and ID prefixes the type's records had under a name it no longer has; nil for none

	// Origin is who declared the type; Parse sets it.
	Origin   Origin             `yaml:"-"`
	Template []TemplateField    `yaml:"-"` // the header fields mason new writes after id and title, in order
	Schema   *jsonschema.Schema `yaml:"-"`
	// Settleable is set when a link can settle the type's records: some edge
	// that settles names it as a target (a question).
	Settleable bool `yaml:"-"`
}

// Former is where a type's records were kept, and the ID prefixes they had,
// under a name the type no longer has. Records still under those prefixes
// keep their IDs; a record still in Folder loads as the type's, and mason
// sync moves it to the type's own folder. Folder is never a type's folder, so
// Find doesn't know it.
type Former struct {
	Folder   string   `yaml:"folder"`
	Prefixes []string `yaml:"prefixes"`
}

// Sealed says when a record's current revision is sealed by state. Status
// lists the statuses that seal it, those of the record that holds its status
// (its own, or the one its type's StatusFrom leads to). Settled seals a record
// once a link settles it (a question). The zero value seals nothing.
type Sealed struct {
	Status  []string `yaml:"status"`
	Settled bool     `yaml:"settled"`
}

// StatusFrom says where a record of the type gets its status when its own
// is empty or in force: from the record its Edge leads to (a step from its
// plan, a requirement from its PRD). A closed or fallen own status stands.
// graph.Node.HeldStatus holds the rule.
type StatusFrom struct {
	Edge      string   `yaml:"edge"`      // an edge of the type
	To        []string `yaml:"to"`        // the edge's target types that hold the status; empty: every target
	Otherwise string   `yaml:"otherwise"` // the status read when no target of To resolves; "" keeps the own status
	Reopens   *Reopen  `yaml:"reopens"`   // what changing the record does to its holder's status; nil: nothing
}

// Holds reports whether a record of type name can hold the status: To is
// empty, or lists it.
func (s *StatusFrom) Holds(name string) bool { return len(s.To) == 0 || slices.Contains(s.To, name) }

// Reopen says what changing a record (mason new, mason revise) does to the
// record it takes its status from: a holder in one of At is set to To.
type Reopen struct {
	At []string `yaml:"at"` // holder statuses that get reopened (accepted)
	To string   `yaml:"to"` // the status the holder is set to (proposed)
}

// LinkRule names links of one edge to records of one type, and the
// statuses those records may be in.
type LinkRule struct {
	Edge   string   `yaml:"edge"`   // an edge of the type
	To     string   `yaml:"to"`     // a record type the edge allows
	Status []string `yaml:"status"` // statuses of To, at least one, none twice
}

// RequiresLink says a record should have a link by Edge that counts once a
// record it is part of has a member in force of type ScopeHas. A link counts
// only when it leads to a record in force that is part_of, directly, a record
// in force of type ScopeHas (a requirement in force under a PRD in force);
// graph.Node.RequiredLinkMet holds that definition, and validate's warning
// and mason where's stage both read it. Every type Edge leads to can
// therefore be part_of a ScopeHas; checkRequiresLink refuses one that can't.
type RequiresLink struct {
	Edge     string `yaml:"edge"`      // an edge of the type
	ScopeHas string `yaml:"scope_has"` // a record type with a part_of edge
}

// ListSpec declares the list a record's body carries, written by mason sync
// between two marker comments: one line per record of Type in force with an
// Edge link to the record, giving its Field. Heading is the level-2 heading the
// list sits under. graph's list.go holds the markers and the list's shape.
type ListSpec struct {
	Type    string `yaml:"type"`    // the member type (requirement)
	Edge    string `yaml:"edge"`    // the member's edge to the record (part_of)
	Field   string `yaml:"field"`   // the member's text field each line gives (statement)
	Heading string `yaml:"heading"` // the heading above the list (Requirements)
}

// InboundEdge names the records of Type that link to a record of the
// declaring type by Edge. Two per-type keys use it:
//
//   - taken_in_by: a record of Type in force that links to it takes it in (a
//     PRD's draws_on takes an idea in). A record of the declaring type in
//     force that none takes in is loose, and mason where lists it. At most one
//     type declares it; see Registry.Loose.
//   - code_model: the records that link to it are its code model, in any
//     status (a plan derived from a task). mason gate passes a record that has
//     had one only when one is accepted and its link to the record is pinned
//     and needs no re-check.
type InboundEdge struct {
	Type string `yaml:"type"` // a record type (prd, plan)
	Edge string `yaml:"edge"` // an edge of Type that can lead to the declaring type (draws_on, derived_from)
}

// Spec names the types mason where reads an initiative's stage from.
type Spec struct {
	Work        string `yaml:"work"` // a type with a RequiresLink
	PRD         string `yaml:"-"`    // Types[Work].RequiresLink.ScopeHas; set by checkSpec
	Requirement string `yaml:"-"`    // the single `to` type of Work's RequiresLink.Edge; set by checkSpec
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
	// Watches makes a link record its target's acknowledgement and need a
	// re-check when a newer one is recorded. Every type in To holds a file or
	// declares AckField; the source type isn't fixed.
	Watches bool `yaml:"watches"`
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

// TemplateValue is what the type's template gives a header field, or nil when
// the template leaves it out.
func (t *Type) TemplateValue(field string) *TemplateField {
	for i := range t.Template {
		if t.Template[i].Name == field {
			return &t.Template[i]
		}
	}
	return nil
}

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

// field returns the kind's schema for one of its fields, following
// references, or nil when the kind has no such field.
func (k *Kind) field(name string) *jsonschema.Schema {
	if k.schema == nil {
		return nil
	}
	s := k.schema.Properties[name]
	for s != nil && s.Enum == nil && s.Default == nil && s.Ref != nil {
		s = s.Ref
	}
	return s
}

// itemsSchema returns the schema of the entries of the list field of a record
// schema, following references, or nil when it has none.
func itemsSchema(record *jsonschema.Schema, list string) *jsonschema.Schema {
	s := record.Properties[list]
	for s != nil && s.Items2020 == nil && s.Ref != nil {
		s = s.Ref
	}
	if s == nil {
		return nil
	}
	items := s.Items2020
	for items != nil && items.Properties == nil && items.Ref != nil {
		items = items.Ref
	}
	return items
}

// StatusName is the field that holds the kind's status: StatusField, or
// status.
func (k *Kind) StatusName() string {
	if k.StatusField != "" {
		return k.StatusField
	}
	return "status"
}

// StatusHolders returns the types a record of the type can take its status
// from: StatusFrom.To, or every target of the StatusFrom edge when To is
// empty; nil when the type has no StatusFrom.
func (t *Type) StatusHolders() []string {
	from := t.StatusFrom
	switch {
	case from == nil:
		return nil
	case len(from.To) > 0:
		return from.To
	}
	return t.Edges[from.Edge].To
}

// NoStatusHolder says that a record of the type has no record to take its
// status from, in the words of its edge, such as "part of no prd".
func (t *Type) NoStatusHolder() string {
	if t.StatusFrom == nil {
		return ""
	}
	return fmt.Sprintf("%s no %s", strings.ReplaceAll(t.StatusFrom.Edge, "_", " "), words.OrList(t.StatusHolders()))
}

// SingleLink reports whether name is an edge of the type whose field takes one
// link, not a list of them, such as generated_by.
func (t *Type) SingleLink(name string) bool {
	s := t.Kind.field(name)
	_, isEdge := t.Edges[name]
	return isEdge && s != nil && s.Types != nil && !slices.Contains(s.Types.ToStrings(), "array")
}

// MaxLinks returns the most links the edge name's field takes: 1 for a single
// link, the schema's maxItems for a list that declares one, such as an idea's
// part_of, and 0 for no limit or when name is no edge of the type.
func (t *Type) MaxLinks(name string) int {
	if _, isEdge := t.Edges[name]; !isEdge || t.Kind.schema == nil {
		return 0
	}
	if t.SingleLink(name) {
		return 1
	}
	for s := t.Kind.schema.Properties[name]; s != nil; s = s.Ref {
		if s.MaxItems != nil {
			return *s.MaxItems
		}
	}
	return 0
}

// Default returns the default the schema declares for a header field, such
// as todo for a task's progress, or "" when it declares none.
func (t *Type) Default(field string) string {
	s := t.Kind.field(field)
	if s == nil || s.Default == nil {
		return ""
	}
	str, _ := (*s.Default).(string)
	return str
}

// statuses lists the values the kind's schema allows for its status field, or
// nil when it has no status or doesn't list them.
func (k *Kind) statuses() []string {
	s := k.field(k.StatusName())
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
// field of the kind's schema, has no enum there, or sits beside a status
// field. label names the kind in the message.
func (k *Kind) checkStatusField(label string) error {
	f := k.StatusField
	if f == "" {
		return nil
	}
	if f == "status" {
		return fmt.Errorf("types.yaml: %s has status_field `status`; leave it out, since status is the default", label)
	}
	s := k.field(f)
	if s == nil {
		return fmt.Errorf("types.yaml: %s has status_field `%s`, but its schema has no such field", label, f)
	}
	if s.Enum == nil {
		return fmt.Errorf("types.yaml: %s has status_field `%s`, but its schema lists no values for it", label, f)
	}
	if k.schema.Properties["status"] != nil {
		return fmt.Errorf("types.yaml: %s has status_field `%s`, but its schema also has a status field; a kind keeps its status in one field", label, f)
	}
	return nil
}

// checkShown reports a shown field of the kind that show prints already (the
// id, title and status), that its schema lacks, that is a link, or that isn't
// a single value (a sub-record list is an array). label names the kind in the
// message.
func (k *Kind) checkShown(label string) error {
	for _, name := range k.Shown {
		if name == "id" || name == "title" || name == "status" || name == k.StatusName() {
			return fmt.Errorf("types.yaml: %s shows `%s`, but show prints it already", label, name)
		}
		s := k.field(name)
		if s == nil {
			return fmt.Errorf("types.yaml: %s shows `%s`, but its schema has no such field", label, name)
		}
		if _, isEdge := k.Edges[name]; isEdge {
			return fmt.Errorf("types.yaml: %s shows `%s`, but it is a link", label, name)
		}
		if !singleValue(s) {
			return fmt.Errorf("types.yaml: %s shows `%s`, but it isn't a single value", label, name)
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

// checkAtMostOne reports an at_most_one status the entries' schema doesn't
// list for the kind's status field.
func (k *SubKind) checkAtMostOne(label string) error {
	for _, v := range k.AtMostOne {
		if !slices.Contains(k.statuses(), v) {
			return fmt.Errorf("types.yaml: %s has at_most_one `%s`, but its schema has no such status", label, v)
		}
	}
	return nil
}

// checkSubrecords applies the kind rules to each of the type's sub-record
// kinds against its list's entries schema.
func (t *Type) checkSubrecords() error {
	for _, list := range slices.Sorted(maps.Keys(t.Subrecords)) {
		k := t.Subrecords[list]
		label := fmt.Sprintf("the %s list of %s", list, t.Name)
		if err := k.checkStatusField(label); err != nil {
			return err
		}
		if err := k.checkShown(label); err != nil {
			return err
		}
		if err := k.checkAtMostOne(label); err != nil {
			return err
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

// checkStatusSet reports a status_set_field the type's schema lacks, one that
// isn't an object, one that is extra or a meaning field, and one on a type
// whose schema lists no statuses.
func (t *Type) checkStatusSet() error {
	name := t.StatusSetField
	if name == "" {
		return nil
	}
	f := t.Kind.field(name)
	if f == nil {
		return fmt.Errorf("types.yaml: %s has status_set_field `%s`, but its schema has no such field", t.Name, name)
	}
	if f.Types == nil || !slices.Equal(f.Types.ToStrings(), []string{"object"}) {
		return fmt.Errorf("types.yaml: %s has status_set_field `%s`, but it isn't an object in its schema", t.Name, name)
	}
	if name == "extra" {
		return fmt.Errorf("types.yaml: %s has status_set_field `extra`, which holds unchecked fields", t.Name)
	}
	if slices.Contains(t.Meaning, name) {
		return fmt.Errorf("types.yaml: %s has status_set_field `%s`, but it is one of its meaning fields", t.Name, name)
	}
	if t.statuses() == nil {
		return fmt.Errorf("types.yaml: %s has status_set_field `%s`, but its schema lists no statuses", t.Name, name)
	}
	return nil
}

// checkSessionAttached reports a session_attached type that can't hold the
// link mason new writes: one generated_by link to the session's activity
// (graph.CreateOptions.GeneratedBy). It needs that edge, to activity, and a
// schema field for it that takes one link.
func (t *Type) checkSessionAttached() error {
	if !t.SessionAttached {
		return nil
	}
	if !t.edgeTo("generated_by", "activity") {
		return fmt.Errorf("types.yaml: %s is session_attached, so it must have a generated_by edge to activity", t.Name)
	}
	if !t.SingleLink("generated_by") {
		return fmt.Errorf("types.yaml: %s is session_attached, so its schema must have a generated_by field that takes one link", t.Name)
	}
	return nil
}

// checkBehaviour reports a progress field or drop field the type's schema
// lacks, a progress field with no enum, a done value outside it, an empty or
// repeated done list, a tracked_by that isn't one of the type's edges, and a
// ack_field, ack_via_field or old_ack_field with no schema field or a place in
// the meaning, an old_ack_field with no tracked_by, and an ack_via_field with
// neither held_file nor ack_field.
func (t *Type) checkBehaviour() error {
	if t.DropField != "" && t.Kind.field(t.DropField) == nil {
		return fmt.Errorf("types.yaml: %s has drop_field `%s`, but its schema has no such field", t.Name, t.DropField)
	}
	if t.TrackedBy != "" {
		if _, ok := t.Edges[t.TrackedBy]; !ok {
			return fmt.Errorf("types.yaml: %s has tracked_by `%s`, but it isn't one of its edges", t.Name, t.TrackedBy)
		}
	}
	for _, k := range []struct{ key, field string }{{"ack_field", t.AckField}, {"ack_via_field", t.AckViaField}, {"old_ack_field", t.OldAckField}} {
		if k.field == "" {
			continue
		}
		if k.key == "old_ack_field" && t.TrackedBy == "" {
			return fmt.Errorf("types.yaml: %s has old_ack_field `%s`, but no tracked_by", t.Name, k.field)
		}
		if t.Kind.field(k.field) == nil {
			return fmt.Errorf("types.yaml: %s has %s `%s`, but its schema has no such field", t.Name, k.key, k.field)
		}
		if slices.Contains(t.Meaning, k.field) {
			return fmt.Errorf("types.yaml: %s has %s `%s`, but it is one of its meaning fields", t.Name, k.key, k.field)
		}
	}
	if _, ok := t.Edges[t.AckViaField]; t.AckViaField != "" && ok {
		return fmt.Errorf("types.yaml: %s has ack_via_field `%s`, but it is one of its edges", t.Name, t.AckViaField)
	}
	if t.AckViaField != "" && t.HeldFile == nil && t.AckField == "" {
		return fmt.Errorf("types.yaml: %s has ack_via_field `%s`, but neither held_file nor ack_field", t.Name, t.AckViaField)
	}
	p := t.Progress
	if p == nil {
		return nil
	}
	f := t.Kind.field(p.Field)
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
	if t.Kind.field(h.Path) == nil {
		return fmt.Errorf("types.yaml: %s has held_file path `%s`, but its schema has no such field", t.Name, h.Path)
	}
	if t.Kind.field(h.SHA256) == nil {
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

// setLocked gives each type whose status t reopens (StatusFrom.Reopens) the
// same rule as its Locked, so a PRD is reopened alike by its own change and
// by a requirement's. Two types that reopen one holder differently are an
// error.
func (r *Registry) setLocked(t *Type) error {
	if t.StatusFrom == nil || t.StatusFrom.Reopens == nil {
		return nil
	}
	ro := t.StatusFrom.Reopens
	for _, to := range t.StatusHolders() {
		h := r.Types[to]
		if h == nil {
			continue
		}
		if h.Locked != nil && (h.Locked.To != ro.To || !slices.Equal(h.Locked.At, ro.At)) {
			return fmt.Errorf("types.yaml: %s reopens its %s at %s to `%s`, but another type reopens it differently", t.Name, to, words.OrList(ro.At), ro.To)
		}
		h.Locked = ro
	}
	return nil
}

// checkSealed reports a status_from whose edge isn't one of the type's,
// whose To isn't among that edge's targets, whose edge holds a list while To
// is empty, whose Otherwise isn't one of the type's statuses, or whose Reopens
// names a status a holder type lacks or leads to a holder type with no
// status_set_field; and a sealed status that neither the type's schema nor,
// with status_from, a holder type allows.
func (r *Registry) checkSealed(t *Type) error {
	s := t.Sealed
	statuses := t.statuses()
	if from := t.StatusFrom; from != nil {
		e, ok := t.Edges[from.Edge]
		if !ok {
			return fmt.Errorf("types.yaml: %s takes its status from `%s`, but it has no such edge", t.Name, from.Edge)
		}
		if len(from.To) == 0 && !t.SingleLink(from.Edge) {
			return fmt.Errorf("types.yaml: %s takes its status from `%s`, but that field is a list; a record takes its status from one record, so name the holder types in `to`", t.Name, from.Edge)
		}
		for _, to := range from.To {
			if !slices.Contains(e.To, to) {
				return fmt.Errorf("types.yaml: %s takes its status from `%s` to `%s`, but that edge doesn't lead to %s", t.Name, from.Edge, to, to)
			}
		}
		if from.Otherwise != "" && !slices.Contains(t.statuses(), from.Otherwise) {
			return fmt.Errorf("types.yaml: %s reads `%s` otherwise, but its schema has no such status", t.Name, from.Otherwise)
		}
		if ro := from.Reopens; ro != nil && (len(ro.At) == 0 || ro.To == "") {
			return fmt.Errorf("types.yaml: %s reopens its holder, but names no `at` or no `to` status", t.Name)
		}
		for _, to := range t.StatusHolders() {
			target := r.Types[to]
			if target == nil {
				continue
			}
			statuses = append(statuses, target.statuses()...)
			if ro := from.Reopens; ro != nil {
				for _, st := range append(slices.Clone(ro.At), ro.To) {
					if !slices.Contains(target.statuses(), st) {
						return fmt.Errorf("types.yaml: %s reopens its %s at or to `%s`, but that type's schema has no such status", t.Name, to, st)
					}
				}
				if target.StatusSetField == "" {
					return fmt.Errorf("types.yaml: %s reopens its %s, but %s has no status_set_field to hold the trail", t.Name, to, to)
				}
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

// checkOldAck reports an old_ack_field whose tracked_by edge leads to a type
// that declares no ack_field: the move has nowhere to put the acknowledgement.
func (r *Registry) checkOldAck(t *Type) error {
	if t.OldAckField == "" || t.TrackedBy == "" {
		return nil
	}
	for _, to := range t.Edges[t.TrackedBy].To {
		if target := r.Types[to]; target == nil || target.AckField == "" {
			return fmt.Errorf("types.yaml: %s has old_ack_field `%s`, but its tracked_by edge leads to `%s`, which declares no ack_field", t.Name, t.OldAckField, to)
		}
	}
	return nil
}

// checkWatches reports a watches edge that leads to any, document, or a type
// holding no file and declaring no ack_field, a watches edge on a fixed type,
// and a watches edge whose field, or the sub-record list holding it, is in the
// meaning.
func (r *Registry) checkWatches(t *Type) error {
	kinds := []struct {
		list string // the sub-record list holding the edges; "" for the type's own
		kind *Kind
	}{{"", &t.Kind}}
	for _, list := range slices.Sorted(maps.Keys(t.Subrecords)) {
		kinds = append(kinds, struct {
			list string
			kind *Kind
		}{list, &t.Subrecords[list].Kind})
	}
	for _, k := range kinds {
		for _, name := range slices.Sorted(maps.Keys(k.kind.Edges)) {
			e := k.kind.Edges[name]
			if !e.Watches {
				continue
			}
			for _, to := range e.To {
				target := r.Types[to]
				if target == nil || (target.HeldFile == nil && target.AckField == "") {
					return fmt.Errorf("types.yaml: the %s edge of %s watches `%s`, but it isn't a type that holds a file or declares ack_field", name, t.Name, to)
				}
			}
			if t.Fixed {
				return fmt.Errorf("types.yaml: the %s edge of %s watches, but %s is fixed", name, t.Name, t.Name)
			}
			if slices.Contains(t.Meaning, name) || (k.list != "" && slices.Contains(t.Meaning, k.list)) {
				return fmt.Errorf("types.yaml: the %s edge of %s watches, but its field is one of the meaning fields", name, t.Name)
			}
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

// checkOutdatedLinks reports an outdated_links rule whose edge isn't one of
// the type's, whose `to` isn't a record type the edge allows, or whose
// statuses are empty, repeated or not To's.
func (r *Registry) checkOutdatedLinks(t *Type) error {
	rule := t.OutdatedLinks
	if rule == nil {
		return nil
	}
	if _, ok := t.Edges[rule.Edge]; !ok {
		return fmt.Errorf("types.yaml: %s's outdated_links names `%s`, but %s has no such edge", t.Name, rule.Edge, t.Name)
	}
	target := r.Types[rule.To]
	if target == nil {
		return fmt.Errorf("types.yaml: %s's outdated_links points at `%s`, which isn't a record type", t.Name, rule.To)
	}
	if !t.edgeTo(rule.Edge, rule.To) {
		return fmt.Errorf("types.yaml: %s's outdated_links points at `%s`, which its %s edge doesn't allow", t.Name, rule.To, rule.Edge)
	}
	if len(rule.Status) == 0 {
		return fmt.Errorf("types.yaml: %s's outdated_links lists no status", t.Name)
	}
	for i, st := range rule.Status {
		if !slices.Contains(target.statuses(), st) {
			return fmt.Errorf("types.yaml: %s's outdated_links lists `%s`, but %s has no such status", t.Name, st, rule.To)
		}
		if slices.Contains(rule.Status[:i], st) {
			return fmt.Errorf("types.yaml: %s's outdated_links lists `%s` twice", t.Name, st)
		}
	}
	return nil
}

// checkRequiresLink reports a requires_link whose edge isn't one of the
// type's, whose scope_has isn't a record type or has no part_of edge, on a
// type with no part_of edge to scope by, or whose edge leads to any type or
// to a type that can't be part_of a scope_has record: a link counts only when
// its target is part_of one (graph.Node.RequiredLinkMet), so such a link
// could never clear the warning.
func (r *Registry) checkRequiresLink(t *Type) error {
	rule := t.RequiresLink
	if rule == nil {
		return nil
	}
	if _, ok := t.Edges[rule.Edge]; !ok {
		return fmt.Errorf("types.yaml: %s's requires_link names `%s`, but %s has no such edge", t.Name, rule.Edge, t.Name)
	}
	if _, ok := t.Edges["part_of"]; !ok {
		return fmt.Errorf("types.yaml: %s has a requires_link, so it needs a part_of edge", t.Name)
	}
	scope := r.Types[rule.ScopeHas]
	if scope == nil {
		return fmt.Errorf("types.yaml: %s's requires_link names `%s` as scope_has, which isn't a record type", t.Name, rule.ScopeHas)
	}
	if _, ok := scope.Edges["part_of"]; !ok {
		return fmt.Errorf("types.yaml: %s's requires_link names `%s` as scope_has, but %s has no part_of edge, so none is ever a member", t.Name, rule.ScopeHas, rule.ScopeHas)
	}
	for _, to := range t.Edges[rule.Edge].To {
		if to == "any" {
			return fmt.Errorf("types.yaml: %s's requires_link edge `%s` leads to any type, but only types that can be part_of a `%s` can count, so name them", t.Name, rule.Edge, rule.ScopeHas)
		}
		if target := r.Types[to]; target == nil || !target.edgeTo("part_of", rule.ScopeHas) {
			return fmt.Errorf("types.yaml: %s's requires_link edge `%s` leads to `%s`, which can't be part_of a `%s`, so no link by it can ever count", t.Name, rule.Edge, to, rule.ScopeHas)
		}
	}
	return nil
}

// checkList reports a list whose type isn't a record type, whose edge that
// type doesn't have or whose `to` leaves out the declaring type, whose field
// isn't a single text value in that type's schema, or whose heading is empty.
func (r *Registry) checkList(t *Type) error {
	l := t.List
	if l == nil {
		return nil
	}
	member := r.Types[l.Type]
	if member == nil {
		return fmt.Errorf("types.yaml: %s's list names `%s`, which isn't a record type", t.Name, l.Type)
	}
	e, ok := member.Edges[l.Edge]
	if !ok {
		return fmt.Errorf("types.yaml: %s's list names the edge `%s`, but %s has no such edge", t.Name, l.Edge, l.Type)
	}
	if !e.Allows(&t.Kind) {
		return fmt.Errorf("types.yaml: %s's list names the edge `%s`, but %s's %s edge can't lead to %s", t.Name, l.Edge, l.Type, l.Edge, t.Name)
	}
	s := member.field(l.Field)
	_, isEdge := member.Edges[l.Field]
	if s == nil || isEdge || s.Types == nil || !slices.Equal(s.Types.ToStrings(), []string{"string"}) {
		return fmt.Errorf("types.yaml: %s's list names the field `%s`, but it isn't a single text value in %s's schema", t.Name, l.Field, l.Type)
	}
	if strings.TrimSpace(l.Heading) == "" {
		return fmt.Errorf("types.yaml: %s's list has no heading", t.Name)
	}
	return nil
}

// checkInbound reports an InboundEdge, declared under key, whose type
// isn't a record type, or whose edge that type doesn't have or can't lead to
// the declaring type t.
func (r *Registry) checkInbound(t *Type, key string, ie *InboundEdge) error {
	if ie == nil {
		return nil
	}
	by := r.Types[ie.Type]
	if by == nil {
		return fmt.Errorf("types.yaml: %s's %s names `%s`, which isn't a record type", t.Name, key, ie.Type)
	}
	e, ok := by.Edges[ie.Edge]
	if !ok {
		return fmt.Errorf("types.yaml: %s's %s names the edge `%s`, but %s has no such edge", t.Name, key, ie.Edge, ie.Type)
	}
	if !e.Allows(&t.Kind) {
		return fmt.Errorf("types.yaml: %s's %s names the edge `%s`, but %s's %s edge can't lead to %s", t.Name, key, ie.Edge, ie.Type, ie.Edge, t.Name)
	}
	return nil
}

// setLoose sets r.loose to the one type that declares taken_in_by, and
// refuses a second. It walks the types in load order, the core's by name
// then each pack's in packs' order, so the type refused is the one loaded
// later: the core's error when both are the core's, a *SchemaError on the
// later pack's type otherwise.
func (r *Registry) setLoose(packs []string) error {
	r.loose = nil
	for _, origin := range append([]string{""}, packs...) {
		for _, name := range r.Names() {
			t := r.Types[name]
			if t.Origin.Pack != origin || t.TakenInBy == nil {
				continue
			}
			if r.loose == nil {
				r.loose = t
				continue
			}
			if t.Origin.Core() {
				return fmt.Errorf("types.yaml: %s and %s both declare taken_in_by; only one type can", r.loose.Name, t.Name)
			}
			return &SchemaError{Origin: t.Origin, File: "types.yaml", Type: t.Name, Rule: RuleTakenInBy, Err: fmt.Errorf("it declares taken_in_by, but %s already does; only one type can", r.loose.Name)}
		}
	}
	return nil
}

// Loose returns the one type that declares taken_in_by: its records in force
// that no record takes in are loose (Type.TakenInBy). ok is false when no
// type declares it.
func (r *Registry) Loose() (t *Type, ok bool) { return r.loose, r.loose != nil }

// checkSpec checks r.Spec, when set, and sets Spec.PRD and Spec.Requirement.
func (r *Registry) checkSpec() error {
	s := r.Spec
	if s == nil {
		return nil
	}
	w := r.Types[s.Work]
	if w == nil {
		return fmt.Errorf("types.yaml: spec names `%s` as work, which isn't a record type", s.Work)
	}
	if w.RequiresLink == nil {
		return fmt.Errorf("types.yaml: spec's work `%s` has no requires_link", s.Work)
	}
	e := w.Edges[w.RequiresLink.Edge]
	if len(e.To) != 1 || r.Types[e.To[0]] == nil {
		return fmt.Errorf("types.yaml: %s's requires_link edge `%s` leads to more than one type, or to any, so spec can't name the requirement type", s.Work, w.RequiresLink.Edge)
	}
	s.PRD = w.RequiresLink.ScopeHas
	s.Requirement = e.To[0]
	if w.Progress == nil {
		return fmt.Errorf("types.yaml: %s is spec's work, so it needs progress", s.Work)
	}
	for _, name := range r.Names() {
		t := r.Types[name]
		if name == s.Work || t.RequiresLink == nil || t.RequiresLink.ScopeHas != s.PRD {
			continue
		}
		if t.Origin.Core() {
			return fmt.Errorf("types.yaml: %s also has a requires_link with scope_has `%s`, but spec's work is `%s`", name, s.PRD, s.Work)
		}
		return &SchemaError{Origin: t.Origin, File: "types.yaml", Type: name, Rule: RuleSpec, Err: fmt.Errorf("it also has a requires_link with scope_has `%s`, but spec's work is `%s`", s.PRD, s.Work)}
	}
	return nil
}

// checkPropagation reports a propagating edge on a type outside the committing
// layer, or on one of its sub-records. The graph's concerns assume that every
// source of a propagating edge is committing. Reacknowledged is the one
// concern a knowing record can have, since a watching link raises it from any
// in-force record.
func (t *Type) checkPropagation() error {
	if t.Layer == Committing {
		return nil
	}
	kinds := []*Kind{&t.Kind}
	for _, field := range slices.Sorted(maps.Keys(t.Subrecords)) {
		kinds = append(kinds, &t.Subrecords[field].Kind)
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

// edgeTo reports whether the type has the edge and it may point at the type
// named to: it lists to or any, as Edge.Allows reads `to`. Neither caller
// names a document type, so Allows' document case doesn't arise.
func (t *Type) edgeTo(edge, to string) bool {
	e, ok := t.Edges[edge]
	return ok && (slices.Contains(e.To, to) || slices.Contains(e.To, "any"))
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
		if !t.edgeTo(l.edge, l.to) {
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

// Find returns a type by its name or its folder's name, so tech_spec and
// tech-spec both work. A former folder (Type.Formerly) isn't one. When
// there's none, the error suggests what was meant.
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

// WhereHeadings are the headings of the fixed sections of mason where. A
// type's where heading may not be one of them.
type WhereHeadings struct {
	Stage, Loose, InProgress, Next, Blocked, Tracked, Open, Recheck, Notes string
}

// All lists the headings.
func (h WhereHeadings) All() []string {
	return []string{h.Stage, h.Loose, h.InProgress, h.Next, h.Blocked, h.Tracked, h.Open, h.Recheck, h.Notes}
}

// FixedWhereHeadings are the headings mason where prints for its own sections.
var FixedWhereHeadings = WhereHeadings{"stage", "loose ideas", "in progress", "next up", "blocked", "promoted", "open questions", "needs a re-check", "notes"}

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

// ByFolder returns the type a folder holds, or nil. A former folder isn't
// one; see FormerFolder.
func (r *Registry) ByFolder(f string) *Type { return r.byFolder[f] }

// FormerFolder returns the type whose records a former folder (Type.Formerly)
// held, or nil.
func (r *Registry) FormerFolder(f string) *Type { return r.byFormerFolder[f] }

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

// StatusSetTypes lists the names of the types mason status sets
// (Type.StatusSetField), in order.
func (r *Registry) StatusSetTypes() []string {
	var names []string
	for n, t := range r.Types {
		if t.StatusSetField != "" {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names
}

// ProgressTypes lists the names of the types that declare progress
// (Type.Progress), in order.
func (r *Registry) ProgressTypes() []string {
	var names []string
	for n, t := range r.Types {
		if t.Progress != nil {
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

// Parse builds the registry from the core's schema files in core and then each
// pack's, in order. Each command builds its registry with it; tests use
// it for edited schemas (testws.SchemaWith). A pack that breaks a rule is refused with a
// *SchemaError, or a *Clash when it shares a name, prefix, folder, where
// heading or schema address with a type that came first.
func Parse(core fs.FS, packs ...Pack) (*Registry, error) {
	data, err := fs.ReadFile(core, "types.yaml")
	if err != nil {
		return nil, err
	}
	r := &Registry{byPrefix: map[string]*Type{}, byFolder: map[string]*Type{}, byFormerFolder: map[string]*Type{}, compiler: jsonschema.NewCompiler(),
		owners: map[string]Owner{}, byAddress: map[string]Owner{}, hasher: sha256.New()}
	if err := hashFS(r.hasher, core); err != nil {
		return nil, err
	}
	fsys := core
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
		if err := t.checkDeclared(); err != nil {
			return nil, fmt.Errorf("types.yaml: %s: %w", name, err)
		}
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
		if err := t.checkAll(); err != nil {
			return nil, err
		}
	}
	for _, name := range r.Names() {
		if err := r.addFormer(r.Types[name]); err != nil {
			return nil, fmt.Errorf("types.yaml: %s: %w", name, err)
		}
	}
	for _, name := range r.Names() {
		t := r.Types[name]
		r.owners[name] = Owner{Type: name}
		for _, list := range slices.Sorted(maps.Keys(t.Subrecords)) {
			if _, ok := r.owners[t.Subrecords[list].Name]; !ok {
				r.owners[t.Subrecords[list].Name] = Owner{Type: name}
			}
		}
	}
	var added []string
	for _, p := range packs {
		if err := r.addPack(p, added); err != nil {
			return nil, err
		}
		added = append(added, p.Name)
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
	if err := r.checkWhere(added); err != nil {
		return nil, err
	}
	for _, name := range r.Names() {
		if err := r.setLocked(r.Types[name]); err != nil {
			return nil, err
		}
	}
	for _, name := range r.Names() {
		t := r.Types[name]
		for _, check := range []func() error{
			func() error { return r.checkSealed(t) },
			func() error { return r.checkOldAck(t) },
			func() error { return r.checkWatches(t) },
			func() error { return r.checkConstraints(t) },
			func() error { return r.checkOutdatedLinks(t) },
			func() error { return r.checkRequiresLink(t) },
			func() error { return r.checkList(t) },
			func() error { return r.checkInbound(t, "taken_in_by", t.TakenInBy) },
			func() error { return r.checkInbound(t, "code_model", t.CodeModel) },
			t.checkPropagation,
		} {
			if err := check(); err != nil {
				if t.Origin.Core() {
					return nil, err
				}
				return nil, &SchemaError{Origin: t.Origin, File: "types.yaml", Type: name, Rule: RuleTypeCheck, Err: err}
			}
		}
	}
	if err := r.checkSpec(); err != nil {
		return nil, err
	}
	if err := r.setLoose(added); err != nil {
		return nil, err
	}
	r.hash = hex.EncodeToString(r.hasher.Sum(nil))
	return r, nil
}

var (
	formerFolder = regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	formerPrefix = regexp.MustCompile(`^[a-z]+$`)
)

// addFormer adds the former folder and prefixes of t (Type.Formerly) to the
// registry: each prefix so that IDs under it name t, and the folder so that
// FormerFolder finds t. It refuses one that another type, or t itself,
// already has as a prefix or folder, its own or former, with a *Clash, and a
// folder or prefix that isn't one, with an error. t's own prefix and folder
// are already added.
func (r *Registry) addFormer(t *Type) error {
	f := t.Formerly
	if f == nil {
		return nil
	}
	self := Owner{t.Origin, t.Name}
	if f.Folder == "" && len(f.Prefixes) == 0 {
		return errors.New("formerly names no folder and no prefix")
	}
	if f.Folder != "" {
		if !formerFolder.MatchString(f.Folder) {
			return fmt.Errorf("formerly's folder `%s` isn't a folder name: lowercase words joined by -", f.Folder)
		}
		if other := r.byFolder[f.Folder]; other != nil {
			return &Clash{ClashFolder, f.Folder, Owner{other.Origin, other.Name}, self}
		}
		if other := r.byFormerFolder[f.Folder]; other != nil {
			return &Clash{ClashFolder, f.Folder, Owner{other.Origin, other.Name}, self}
		}
	}
	for _, p := range f.Prefixes {
		if !formerPrefix.MatchString(p) {
			return fmt.Errorf("formerly's prefix `%s` isn't an ID prefix: lowercase letters", p)
		}
		if other := r.byPrefix[p]; other != nil {
			return &Clash{ClashPrefix, p, Owner{other.Origin, other.Name}, self}
		}
		r.byPrefix[p] = t
	}
	if f.Folder != "" {
		r.byFormerFolder[f.Folder] = t
	}
	return nil
}

// checkAll runs the checks every type passes, once its schema is set.
func (t *Type) checkAll() error {
	t.Kind.schema = t.Schema
	for list, sub := range t.Subrecords {
		sub.schema = itemsSchema(t.Schema, list)
	}
	for _, check := range []func() error{
		func() error { return t.Kind.checkStatusField(t.Name) },
		t.checkStatuses,
		t.checkSections,
		t.checkBehaviour,
		t.checkStatusSet,
		t.checkSessionAttached,
		func() error { return t.Kind.checkShown(t.Name) },
		t.checkSubrecords,
		t.checkHeldFile,
		t.checkDocument,
		t.checkFixed,
		t.loadTemplate,
	} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

// checkWhere refuses a where heading that is one of mason where's own or that
// two types share, ignoring case. The core's types come first, then each pack's in order.
func (r *Registry) checkWhere(packs []string) error {
	headings := map[string]*Type{}
	var order []*Type
	for _, origin := range append([]string{""}, packs...) {
		for _, t := range r.WhereTypes() {
			if t.Origin.Pack == origin {
				order = append(order, t)
			}
		}
	}
	for _, t := range order {
		if slices.ContainsFunc(FixedWhereHeadings.All(), func(h string) bool { return strings.EqualFold(h, t.Where) }) {
			err := fmt.Errorf("types.yaml: %s has the where heading `%s`, which is one of mason where's fixed headings (%s)", t.Name, t.Where, strings.Join(FixedWhereHeadings.All(), ", "))
			if t.Origin.Core() {
				return err
			}
			return &SchemaError{Origin: t.Origin, Type: t.Name, Rule: RuleFixedHeading, Err: fmt.Errorf("where heading `%s` is one of mason where's own", t.Where)}
		}
		if other, ok := headings[strings.ToLower(t.Where)]; ok {
			if other.Origin.Core() && t.Origin.Core() {
				return fmt.Errorf("types.yaml: %s and %s both use the where heading `%s`", other.Name, t.Name, t.Where)
			}
			return &Clash{ClashWhere, t.Where, Owner{other.Origin, other.Name}, Owner{t.Origin, t.Name}}
		}
		headings[strings.ToLower(t.Where)] = t
	}
	return nil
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
