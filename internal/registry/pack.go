package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	"github.com/andycondon/loremason/schema"
)

// Pack is one type pack's schema: a types.yaml that declares only `types:`, and
// one JSON Schema per type named for its folder (chain.json) at
// PackBaseURL(Name). Name is lowercase letters, such as sparky.
type Pack struct {
	Name string
	FS   fs.FS
}

// PackBaseURL is the prefix of the $id of every schema the pack called name
// holds.
func PackBaseURL(name string) string {
	return "https://github.com/andycondon/loremason/packs/" + name + "/schema/"
}

// Origin says who declared a type. The zero value is the core.
type Origin struct{ Pack string }

// Core reports whether the core declared the type.
func (o Origin) Core() bool { return o.Pack == "" }

func (o Origin) String() string {
	if o.Core() {
		return "the core"
	}
	return "pack " + o.Pack
}

// Rule is the rule a pack broke.
type Rule int

const (
	RuleName         Rule = iota // the pack's name
	RuleFormat                   // types.yaml isn't one a pack may write
	RuleCoreType                 // a type of the pack is, or changes, a core type
	RuleDocument                 // a type of the pack is a document
	RuleCommonEdge               // a type of the pack declares an edge every type has
	RuleSettlesCore              // an edge that settles, or is pending on, a core type, any or document
	RuleUndeclared               // a type leaves out what every type declares
	RuleNoSchema                 // a type has no JSON Schema file
	RuleAddress                  // a schema's $id isn't its own address
	RuleCompile                  // a JSON Schema doesn't compile
	RuleStray                    // a JSON file no type is named for
	RuleFixedHeading             // a where heading is one of mason where's own
	RuleTypeCheck                // a check every type passes failed
	RuleLint                     // a lint rule failed
	RuleSpec                     // a type of the pack has a requires_link whose scope_has is spec's PRD type, but isn't spec's work
	RuleTakenInBy                // a type of the pack declares taken_in_by, and another type already does
)

// SchemaError is a refusal of a pack: which pack, which file or type, and what
// is wrong.
type SchemaError struct {
	// Origin is the zero (core) value only for RuleName on a pack with no name.
	Origin Origin
	File   string // the file the error is in, or ""
	Type   string // the type it is about, or ""
	Rule   Rule
	Err    error
}

func (e *SchemaError) Error() string {
	var b strings.Builder
	if e.Rule == RuleName && e.Origin.Core() {
		b.WriteString(`pack ""`) // a pack with no name: not the core
	} else {
		b.WriteString(e.Origin.String())
	}
	if e.File != "" {
		b.WriteString(", " + e.File)
	}
	if e.Type != "" {
		b.WriteString(", type " + e.Type)
	}
	msg := e.Err.Error()
	if e.Rule == RuleTypeCheck {
		msg = strings.TrimPrefix(msg, "types.yaml: ")
	}
	return b.String() + ": " + msg
}

func (e *SchemaError) Unwrap() error { return e.Err }

// ClashKind is what two types share.
type ClashKind int

const (
	ClashName ClashKind = iota
	ClashPrefix
	ClashFolder
	ClashWhere
	ClashAddress
)

func (k ClashKind) String() string {
	switch k {
	case ClashName:
		return "name"
	case ClashPrefix:
		return "id prefix"
	case ClashFolder:
		return "folder"
	case ClashWhere:
		return "where heading"
	case ClashAddress:
		return "JSON Schema address"
	}
	return fmt.Sprintf("clash %d", int(k))
}

// Owner is a type and who declared it. For a sub-record kind it is the type
// that holds the kind, so a clash over a kind's name names that type.
type Owner struct {
	Origin Origin
	Type   string
}

func (o Owner) String() string {
	if o.Origin.Core() {
		return "the core's type " + o.Type
	}
	return o.Origin.String() + "'s type " + o.Type
}

// Clash is two types that share a name, prefix, folder, where heading or
// schema address. First is the one that came first.
type Clash struct {
	Kind          ClashKind
	Value         string
	First, Second Owner
}

func (e *Clash) Error() string {
	return fmt.Sprintf("%s and %s share the %s `%s`", e.First, e.Second, e.Kind, e.Value)
}

var (
	packName  = regexp.MustCompile(`^[a-z]+$`)
	typeName  = regexp.MustCompile(`^[a-z_]+$`)
	nameTaken = map[string]bool{"any": true, "document": true}
)

// checkDeclared reports what a type leaves out of what every type declares.
// The type's Name is set.
func (t *Type) checkDeclared() error {
	switch {
	case t.Prefix == "":
		return errors.New("no prefix")
	case t.Layer != Knowing && t.Layer != Committing && t.Layer != Scope:
		return fmt.Errorf("layer %q isn't knowing, committing or scope", t.Layer)
	case len(t.Meaning) == 0:
		return errors.New("no meaning")
	case !typeName.MatchString(t.Name):
		return errors.New("a type's name is lowercase letters and _")
	}
	return nil
}

// Hash returns a hash of every schema file Parse read, the core's and the
// packs'. It changes when any of them does.
func (r *Registry) Hash() string { return r.hash }

// hashFS writes the name and bytes of every file in fsys, in name order.
func hashFS(w io.Writer, fsys fs.FS) error {
	return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%s\t%d\n", p, len(data))
		w.Write(data)
		return nil
	})
}

// packFile is what a pack's types.yaml may hold.
type packFile struct {
	Types map[string]*Type `yaml:"types"`
}

// addPack adds the pack's types to the registry, or says why it can't. earlier
// is the names of the packs already added.
func (r *Registry) addPack(p Pack, earlier []string) error {
	fail := func(file, typ string, rule Rule, err error) error {
		return &SchemaError{Origin: Origin{Pack: p.Name}, File: file, Type: typ, Rule: rule, Err: err}
	}
	if !packName.MatchString(p.Name) {
		return fail("", "", RuleName, fmt.Errorf("a pack's name is lowercase letters"))
	}
	if slices.Contains(earlier, p.Name) {
		return fail("", "", RuleName, fmt.Errorf("pack %s is given twice", p.Name))
	}
	fmt.Fprintf(r.hasher, "pack\t%s\n", p.Name)
	if err := hashFS(r.hasher, p.FS); err != nil {
		return fail("", "", RuleFormat, err)
	}
	data, err := fs.ReadFile(p.FS, "types.yaml")
	if err != nil {
		return fail("types.yaml", "", RuleFormat, err)
	}
	var pf packFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&pf); err != nil && !errors.Is(err, io.EOF) {
		return fail("types.yaml", "", RuleFormat, err)
	}
	if len(pf.Types) == 0 {
		return fail("types.yaml", "", RuleFormat, errors.New("types.yaml declares no types"))
	}
	base := PackBaseURL(p.Name)
	origin := Origin{Pack: p.Name}
	names := slices.Sorted(maps.Keys(pf.Types))
	own := map[string]bool{} // the schema files the pack's types are named for
	// Pass 1: what each type declares, and its schema added to the compiler.
	for _, name := range names {
		t := pf.Types[name]
		if t == nil {
			t = &Type{}
		}
		t.Name = name
		file := t.Folder() + ".json"
		bad := func(rule Rule, err error) error { return fail("", name, rule, err) }
		if core := r.Types[name]; (core != nil && core.Origin.Core()) || nameTaken[name] {
			return bad(RuleCoreType, fmt.Errorf("%s is the core's: a pack never changes a core type", name))
		}
		self := Owner{origin, name}
		if first, ok := r.owners[name]; ok {
			return &Clash{ClashName, name, first, self}
		}
		if other := r.byPrefix[t.Prefix]; other != nil {
			return &Clash{ClashPrefix, t.Prefix, Owner{other.Origin, other.Name}, self}
		}
		if other := r.byFolder[t.Folder()]; other != nil {
			return &Clash{ClashFolder, t.Folder(), Owner{other.Origin, other.Name}, self}
		}
		if other := r.byFormerFolder[t.Folder()]; other != nil {
			return &Clash{ClashFolder, t.Folder(), Owner{other.Origin, other.Name}, self}
		}
		for _, list := range slices.Sorted(maps.Keys(t.Subrecords)) {
			if t.Subrecords[list] == nil {
				return bad(RuleUndeclared, fmt.Errorf("sub-record list %s declares nothing", list))
			}
		}
		for _, list := range slices.Sorted(maps.Keys(t.Subrecords)) {
			sub := t.Subrecords[list]
			if first, ok := r.owners[sub.Name]; ok {
				return &Clash{ClashName, sub.Name, first, self}
			}
		}
		if t.Document {
			return bad(RuleDocument, errors.New("a pack's type can't be a document"))
		}
		for _, e := range slices.Sorted(maps.Keys(t.Edges)) {
			if _, ok := r.CommonEdges[e]; ok {
				return bad(RuleCommonEdge, fmt.Errorf("edge %s is one every type has", e))
			}
		}
		if err := r.checkSettlesCore(t); err != nil {
			return bad(RuleSettlesCore, err)
		}
		if err := t.checkDeclared(); err != nil {
			return bad(RuleUndeclared, err)
		}
		doc, err := fs.ReadFile(p.FS, file)
		if err != nil {
			return bad(RuleNoSchema, fmt.Errorf("no %s", file))
		}
		own[file] = true
		top, nested, err := schemaIDs(doc)
		if err != nil {
			return fail(file, name, RuleCompile, err)
		}
		if len(nested) > 0 {
			return fail(file, name, RuleAddress, errors.New("a nested $id isn't allowed"))
		}
		addr := base + file
		if top != "" {
			ref, err := url.Parse(top)
			if err != nil {
				return fail(file, name, RuleCompile, err)
			}
			ab, _ := url.Parse(addr)
			got := ab.ResolveReference(ref).String()
			switch first, taken := r.byAddress[got]; {
			case got == addr:
			case strings.HasPrefix(got, schema.BaseURL):
				return fail(file, name, RuleAddress, errors.New("its $id is a core schema's address"))
			case taken:
				return &Clash{ClashAddress, got, first, self}
			default:
				return fail(file, name, RuleAddress, fmt.Errorf("its $id is %s, not its own address", got))
			}
		}
		parsed, err := jsonschema.UnmarshalJSON(bytes.NewReader(doc))
		if err != nil {
			return fail(file, name, RuleCompile, err)
		}
		if err := r.compiler.AddResource(addr, parsed); err != nil {
			return fail(file, name, RuleCompile, err)
		}
		r.byAddress[addr] = self
		r.owners[name] = self
		for _, sub := range t.Subrecords {
			r.owners[sub.Name] = self
		}
		r.byPrefix[t.Prefix], r.byFolder[t.Folder()] = t, t
		t.Origin = origin
		if err := r.addFormer(t); err != nil {
			var clash *Clash
			if errors.As(err, &clash) {
				return err
			}
			return bad(RuleTypeCheck, err)
		}
		if t.Edges == nil {
			t.Edges = map[string]Edge{}
		}
		for e, edge := range r.CommonEdges {
			t.Edges[e] = edge
		}
		r.Types[name] = t
	}
	// Pass 2: each type's schema compiled and the checks every type passes.
	for _, name := range names {
		t := r.Types[name]
		file := t.Folder() + ".json"
		if t.Schema, err = r.compiler.Compile(base + file); err != nil {
			return fail(file, name, RuleCompile, err)
		}
		if err := t.checkAll(); err != nil {
			return fail("types.yaml", name, RuleTypeCheck, err)
		}
	}
	if errs := r.lint(names); len(errs) > 0 {
		return errors.Join(errs...)
	}
	files, err := fs.Glob(p.FS, "*.json")
	if err != nil {
		return fail("", "", RuleStray, err)
	}
	for _, f := range files {
		if !own[path.Base(f)] {
			return fail(f, "", RuleStray, errors.New("no type of the pack is named for it"))
		}
	}
	return nil
}

// checkSettlesCore refuses an edge of the type, or of one of its sub-record
// kinds, that settles or is pending on a core type.
func (r *Registry) checkSettlesCore(t *Type) error {
	check := func(edges map[string]Edge) error {
		for _, e := range slices.Sorted(maps.Keys(edges)) {
			edge := edges[e]
			if len(edge.Settles) == 0 && len(edge.Pending) == 0 {
				continue
			}
			for _, to := range edge.To {
				if core := r.Types[to]; to == "any" || to == "document" || (core != nil && core.Origin.Core()) {
					return fmt.Errorf("edge %s settles or is pending on %s, which is the core's", e, to)
				}
			}
		}
		return nil
	}
	if err := check(t.Edges); err != nil {
		return err
	}
	for _, list := range slices.Sorted(maps.Keys(t.Subrecords)) {
		if err := check(t.Subrecords[list].Edges); err != nil {
			return err
		}
	}
	return nil
}

// schemaIDs returns the $id at the top of a JSON Schema document and those
// nested in it. Values of data keywords (enum, const, examples, default) and
// the keys of name maps are not read as $ids.
func schemaIDs(data []byte) (top string, nested []string, err error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	// mode: 0 a schema, 1 a map whose keys are names, 2 data to skip, 3 a map
	// whose keys are names and whose values are data.
	var value func(depth, mode int) error
	value = func(depth, mode int) error {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		switch tok {
		case json.Delim('{'):
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return err
				}
				if k != "$id" || mode != 0 {
					child := 0
					switch {
					case mode == 2 || mode == 3 || mode == 0 && (k == "enum" || k == "const" || k == "examples" || k == "default"):
						child = 2
					case mode == 0 && (k == "properties" || k == "patternProperties" || k == "$defs" || k == "definitions" || k == "dependentSchemas"):
						child = 1
					case mode == 0 && (k == "dependentRequired" || k == "dependencies"):
						child = 3
					}
					if err := value(depth+1, child); err != nil {
						return err
					}
					continue
				}
				v, err := dec.Token()
				if err != nil {
					return err
				}
				s, ok := v.(string)
				if !ok {
					return errors.New("a $id isn't a string")
				}
				if depth == 1 {
					top = s
				} else {
					nested = append(nested, s)
				}
			}
			_, err = dec.Token()
			return err
		case json.Delim('['):
			child := 0
			if mode == 2 {
				child = 2
			}
			for dec.More() {
				if err := value(depth+1, child); err != nil {
					return err
				}
			}
			_, err = dec.Token()
			return err
		}
		return nil
	}
	if err := value(1, 0); err != nil {
		return "", nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return "", nil, errors.New("unexpected data after the JSON value")
	}
	return top, nested, nil
}
