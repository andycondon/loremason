// Package repoprofile reads a repo's own profile, .loremason.yaml at its top
// level, which says how the repo is checked. It needs no loremason workspace.
// Departs from the testing method's disk-row adapter rule: it reads the disk
// directly, without a port, because finding and reading the profile is all the
// package does.
package repoprofile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// fileName is the profile's name at a repo's top level.
const fileName = ".loremason.yaml"

// Profile is a repo's .loremason.yaml.
type Profile struct {
	Docs Docs `yaml:"docs"` // how the repo's docs are checked
}

// Docs is the profile's docs section.
type Docs struct {
	Linters  []Linter  `yaml:"linters"`   // the repo's own linters, in the order they run
	Programs []Program `yaml:"programs"`  // the programs whose commands and flags the pages name
	PassOver []string  `yaml:"pass_over"` // texts the check of paths, commands and flags doesn't report, as it prints them
	Areas    []Area    `yaml:"areas"`     // the kind of each folder's or page's pages and, when set, their word limit
}

// Kind is what kind of page a page is.
type Kind string

// Runbook is the kind of a page that someone follows to do something on a real
// system.
const Runbook Kind = "runbook"

// kinds are the kinds of page a profile can list.
var kinds = []Kind{"readme", "guide", "internals", Runbook, "reference"}

// Area gives the kind of the pages some folders and pages hold and, when set,
// their word limit.
type Area struct {
	Kind     Kind     `yaml:"kind"`
	Paths    []string `yaml:"paths"`     // folders or single pages, relative to the repo's top level, with slashes
	MaxWords *int     `yaml:"max_words"` // the word limit of each page it holds; nil when none is given
}

// kindWordLimits are the word limits of the kinds that have one of their own,
// for a page whose area sets none.
var kindWordLimits = map[Kind]int{"readme": 1000, "guide": 600, "internals": 1000, "reference": 1500}

// defaultWordLimit is the word limit of any other page: a runbook, which must
// give every step, or a page no area holds.
const defaultWordLimit = 2500

// KindOf is the kind of page, a path relative to the top level: that of the
// area whose path is the page or a folder above it, the longest such path
// deciding. It is "" when no area holds the page.
func (d Docs) KindOf(page string) Kind {
	return d.areaOf(page).Kind
}

// WordLimit is the most words page, a path relative to the top level, may
// have: the limit of the area that decides its kind or, when that area sets
// none, its kind's own. A wider area's limit isn't taken.
func (d Docs) WordLimit(page string) int {
	area := d.areaOf(page)
	if area.MaxWords != nil {
		return *area.MaxWords
	}
	if limit, ok := kindWordLimits[area.Kind]; ok {
		return limit
	}
	return defaultWordLimit
}

// areaOf is the area whose path is page or a folder above it, the longest such
// path deciding, or the zero Area when no area holds the page.
func (d Docs) areaOf(page string) Area {
	var area Area
	longest := -1
	for _, a := range d.Areas {
		for _, p := range a.Paths {
			length := len(p)
			if p == "." {
				length = 0 // the whole repo, which any other path is inside
			} else if page != p && !strings.HasPrefix(page, p+"/") {
				continue
			}
			if length > longest {
				area, longest = a, length
			}
		}
	}
	return area
}

// Linter is one of the repo's own linters.
type Linter struct {
	Name     string `yaml:"name"`      // what the linter's findings are reported under
	Run      string `yaml:"run"`       // the shell command line that runs it
	WarnOnly bool   `yaml:"warn_only"` // what it finds is only a warning
}

// Program is one of the programs the repo's pages name.
type Program struct {
	Name string `yaml:"name"` // the word a page types to run the program
	Run  string `yaml:"run"`  // the shell command line that runs it from the repo's top level
}

type wire struct {
	// Docs is a pointer so that a missing or blank section differs from an
	// empty one.
	Docs *Docs `yaml:"docs"`
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

// Parse reads a profile, refusing what is missing, unknown or repeated.
func Parse(data []byte) (Profile, error) {
	var w wire
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&w); err != nil && err != io.EOF {
		return Profile{}, plain(err)
	}
	if err := dec.Decode(new(wire)); err != io.EOF {
		return Profile{}, fmt.Errorf("a profile is one document; remove the second one")
	}
	if w.Docs == nil {
		return Profile{}, fmt.Errorf("`docs` is missing or blank; write `docs: {}` for a section with nothing in it")
	}
	seen := map[string]bool{}
	for i, l := range w.Docs.Linters {
		if blank(l.Name) {
			return Profile{}, fmt.Errorf("docs.linters[%d].name is missing", i)
		}
		if blank(l.Run) {
			return Profile{}, fmt.Errorf("docs.linters[%d].run is missing", i)
		}
		if seen[l.Name] {
			return Profile{}, fmt.Errorf("docs.linters[%d].name: two linters are named %s", i, l.Name)
		}
		seen[l.Name] = true
	}
	seen = map[string]bool{}
	for i, p := range w.Docs.Programs {
		if blank(p.Name) {
			return Profile{}, fmt.Errorf("docs.programs[%d].name is missing", i)
		}
		if blank(p.Run) {
			return Profile{}, fmt.Errorf("docs.programs[%d].run is missing", i)
		}
		if seen[p.Name] {
			return Profile{}, fmt.Errorf("docs.programs[%d].name: two programs are named %s", i, p.Name)
		}
		seen[p.Name] = true
	}
	for i, text := range w.Docs.PassOver {
		if blank(text) {
			return Profile{}, fmt.Errorf("docs.pass_over[%d] is blank", i)
		}
	}
	limits, err := writtenLimits(data)
	if err != nil {
		return Profile{}, err
	}
	if err := checkAreas(w.Docs.Areas, limits); err != nil {
		return Profile{}, err
	}
	return Profile{Docs: *w.Docs}, nil
}

// writtenLimits is each area's max_words as data writes it, in the order of the
// areas. The YAML library cuts a fraction down as it decodes into an int, so
// only the node still shows it.
func writtenLimits(data []byte) ([]yaml.Node, error) {
	var w struct {
		Docs struct {
			Areas []struct {
				MaxWords yaml.Node `yaml:"max_words"`
			} `yaml:"areas"`
		} `yaml:"docs"`
	}
	if err := yaml.Unmarshal(data, &w); err != nil {
		return nil, plain(err)
	}
	limits := make([]yaml.Node, len(w.Docs.Areas))
	for i, a := range w.Docs.Areas {
		limits[i] = a.MaxWords
	}
	return limits, nil
}

// fraction is the text of the number n writes, when it isn't a whole one.
func fraction(n yaml.Node) (string, bool) {
	if n.Kind == yaml.AliasNode {
		n = *n.Alias
	}
	var f float64
	if n.ShortTag() != "!!float" || n.Decode(&f) != nil || f == math.Trunc(f) {
		return "", false
	}
	return n.Value, true
}

// checkAreas refuses a faulty area, and writes each path in its shortest form.
// limits holds each area's max_words as written.
func checkAreas(areas []Area, limits []yaml.Node) error {
	seen := map[string]bool{}
	for i, a := range areas {
		if !slices.Contains(kinds, a.Kind) {
			names := make([]string, len(kinds))
			for k, kind := range kinds {
				names[k] = string(kind)
			}
			fault := "is missing"
			if !blank(string(a.Kind)) {
				fault = fmt.Sprintf("is %q", a.Kind)
			}
			return fmt.Errorf("docs.areas[%d].kind %s; give one of %s", i, fault, strings.Join(names, ", "))
		}
		if len(a.Paths) == 0 {
			return fmt.Errorf("docs.areas[%d].paths is missing", i)
		}
		for j, written := range a.Paths {
			if blank(written) {
				return fmt.Errorf("docs.areas[%d].paths[%d] is blank", i, j)
			}
			p := path.Clean(written)
			if path.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../") {
				return fmt.Errorf("docs.areas[%d].paths[%d]: %s isn't below the repo's top level", i, j, written)
			}
			if seen[p] {
				return fmt.Errorf("docs.areas[%d].paths[%d]: %s is listed twice", i, j, p)
			}
			seen[p] = true
			a.Paths[j] = p
		}
		if written, ok := fraction(limits[i]); ok {
			return fmt.Errorf("docs.areas[%d].max_words is %s; give a whole number of 1 or more", i, written)
		}
		if a.MaxWords != nil && *a.MaxWords < 1 {
			return fmt.Errorf("docs.areas[%d].max_words is %d; give a number of 1 or more", i, *a.MaxWords)
		}
	}
	return nil
}

// unknownKey is the YAML library's report of a key no field takes.
var unknownKey = regexp.MustCompile(`(?s)^(line \d+): field (.*) not found in type \S+$`)

// plain rewords the library's reports of unknown keys, which name Go types,
// for the people who edit a profile. Its other reports keep their text.
func plain(err error) error {
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		return err
	}
	faults := make([]string, len(te.Errors))
	for i, f := range te.Errors {
		faults[i] = unknownKey.ReplaceAllString(f, "$1: the profile has no key $2")
	}
	return errors.New(strings.Join(faults, "\n"))
}

// Find reads the profile of the repo that holds the folder from. top is the
// repo's top level, as an absolute path with no symlinks in it: the first
// folder that holds .git, from the folder that from really is upwards. The
// profile is read there and nowhere else. It fails when from can't be resolved,
// when no folder holds .git and when the top level has no profile.
func Find(from string) (top string, p Profile, err error) {
	top, err = TopLevel(from)
	if err != nil {
		return "", Profile{}, err
	}
	file := filepath.Join(top, fileName)
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", Profile{}, fmt.Errorf("%s doesn't exist; add the repo's profile there: %w", file, err)
	}
	if err != nil {
		return "", Profile{}, err
	}
	p, err = Parse(data)
	if err != nil {
		return "", Profile{}, fmt.Errorf("%s: %w", file, err)
	}
	return top, p, nil
}

// TopLevel returns the top level of the checkout that holds from, as an
// absolute path: the first folder that holds .git, which is a file in a linked
// worktree, walking up from from with its symlinks resolved. It fails when from
// can't be resolved and when no folder holds .git.
func TopLevel(from string) (string, error) {
	abs, err := filepath.Abs(from)
	if err != nil {
		return "", err
	}
	start, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	for d := start; ; {
		_, err := os.Stat(filepath.Join(d, ".git"))
		if err == nil {
			return d, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", fmt.Errorf("%s is in no git checkout: no folder from there up holds .git", start)
		}
		d = parent
	}
}
