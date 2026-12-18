package pluginlint

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/andycondon/loremason/internal/record"
)

// profileFile is a lint profile as written, once it is read and matches the
// schema: names, not yet resolved against what the repo ships.
type profileFile struct {
	scan       []ScanEntry // as written; nil when absent
	notPlugins []string    // as written; nil when absent
	groups     []groupFile // in the file's order
	rules      []ruleFile  // in the file's order
	tables     []Table     // in the file's order
}

// nameAt is a name as the profile writes it, and its line.
type nameAt struct {
	name string
	line int
}

// groupFile is one group as written.
type groupFile struct {
	nameAt          // the group's name, at the line of its key
	rest   bool     // defined as rest
	listed []nameAt // the plugins it lists, in order; nil when rest or empty
}

// ruleFile is one naming rule as written.
type ruleFile struct {
	number     int    // its place among the rules, from 1
	line       int    // the line its entry starts on
	source     nameAt // a group's name, or <plugin>:<name>
	target     nameAt // a group's name
	mayNotName ItemKinds
}

// readProfile reads the lint profile at ProfilePath, the root of fsys, named
// in its exact case, never one in a subfolder. It returns ErrNoProfile when
// there is none, a *ProfileError when the file isn't YAML a profile can hold,
// doesn't start with version: 1, or doesn't match the profile format's
// schema, and another error when it can't be read or is there but isn't a
// file, such as a folder of that name or a symlink that can't be followed.
func readProfile(fsys fs.FS) (*profileFile, error) {
	fi, err := statExact(fsys, ".", ProfilePath)
	if errors.Is(err, fs.ErrNotExist) {
		if es, rerr := fs.ReadDir(fsys, "."); rerr == nil && slices.ContainsFunc(es, func(e fs.DirEntry) bool { return e.Name() == ProfilePath }) {
			return nil, fmt.Errorf("%s is a symlink that leads to no file", ProfilePath)
		}
		return nil, ErrNoProfile
	}
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		return nil, fmt.Errorf("%s is a folder, not a file", ProfilePath)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s isn't a regular file", ProfilePath)
	}
	raw, err := fs.ReadFile(fsys, ProfilePath)
	if err != nil {
		return nil, err
	}
	m, data, errs := record.ParseDocument(raw)
	if len(errs) > 0 {
		rs := make([]Refusal, len(errs))
		for i, e := range errs {
			rs[i] = refusalAt(RefusedYAML, e.Line, "%s", e.Msg)
		}
		sortRefusals(rs)
		return nil, &ProfileError{Refusals: rs}
	}
	if r, bad := versionRefusal(m); bad {
		return nil, &ProfileError{Refusals: []Refusal{r}}
	}
	rs, err := schemaRefusals(m, data)
	if err != nil {
		return nil, err
	}
	if len(rs) > 0 {
		sortRefusals(rs)
		return nil, &ProfileError{Refusals: rs}
	}
	return decodeProfile(m), nil
}

// versionRefusal refuses a profile whose first key isn't version, or whose
// version isn't the integer 1.
func versionRefusal(m record.Map) (Refusal, bool) {
	fields := m.Fields()
	if len(fields) == 0 {
		return refusalAt(RefusedVersion, 1, "the profile must start with `version: 1`; it is empty"), true
	}
	if fields[0] != "version" {
		return refusalAt(RefusedVersion, m.KeyLine(fields[0]), "the profile must start with `version: 1`; its first key is `%s`", fields[0]), true
	}
	v, _ := m.Get("version")
	if n, ok := v.Plain().(int); !ok || n != 1 {
		return refusalAt(RefusedVersion, v.Line(), "the profile must start with `version: 1`, the only format version this mason reads"), true
	}
	return Refusal{}, false
}

// decodeProfile reads a profile that matches the schema into its written
// form. The schema has already guaranteed each value's shape, so nothing here
// fails.
func decodeProfile(m record.Map) *profileFile {
	p := &profileFile{
		scan:       scanEntries(m),
		notPlugins: texts(m, "not_plugins"),
	}
	if gv, ok := m.Get("groups"); ok {
		gm, _ := gv.Map()
		for _, name := range gm.Fields() {
			val, _ := gm.Get(name)
			g := groupFile{nameAt: nameAt{name, gm.KeyLine(name)}}
			if s, ok := val.Text(); ok && s == "rest" {
				g.rest = true
			} else {
				for _, item := range val.Items() {
					s, _ := item.Text()
					g.listed = append(g.listed, nameAt{s, item.Line()})
				}
			}
			p.groups = append(p.groups, g)
		}
	}
	for i, e := range m.Entries("rules") {
		r := ruleFile{number: i + 1, line: e.Line(), source: at(e, "source"), target: at(e, "target")}
		list, _ := e.Get("may_not_name")
		for _, item := range list.Items() {
			switch s, _ := item.Text(); s {
			case "skills":
				r.mayNotName.Skills = true
			case "agents":
				r.mayNotName.Agents = true
			}
		}
		p.rules = append(p.rules, r)
	}
	for _, e := range m.Entries("tables") {
		t := Table{File: e.Text("file"), Header: e.Text("header"), Line: e.Line()}
		switch e.Text("lists") {
		case "plugins":
			t.Lists = TableOfPlugins
		case "skills":
			t.Lists = TableOfSkills
		case "agents":
			t.Lists = TableOfAgents
		}
		p.tables = append(p.tables, t)
	}
	return p
}

// scanEntries is each item of the scan list as written, with its line, nil when the field is absent.
func scanEntries(m record.Map) []ScanEntry {
	v, ok := m.Get("scan")
	if !ok {
		return nil
	}
	var out []ScanEntry
	for _, item := range v.Items() {
		s, _ := item.Text()
		out = append(out, ScanEntry{Path: s, Line: item.Line()})
	}
	return out
}

// texts is the text of each item of a list field, nil when the field is absent.
func texts(m record.Map, key string) []string {
	v, ok := m.Get(key)
	if !ok {
		return nil
	}
	var out []string
	for _, item := range v.Items() {
		s, _ := item.Text()
		out = append(out, s)
	}
	return out
}

// at is an entry's text field and the line of its value.
func at(e record.Map, key string) nameAt {
	v, _ := e.Get(key)
	s, _ := v.Text()
	return nameAt{s, v.Line()}
}
