// Package toolset holds what foreman knows of toolsets: the tools a build runs
// for one kind of file, such as Go code or Markdown pages, as data foreman
// ships. It resolves a product's listed toolsets and installs them through a
// port. It imports no adapter.
package toolset

import (
	"bytes"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Command is a shell command line. The gate and fixers run it with sh -c in
// the product's checkout; setup runs a toolset's install command in the
// workspace root.
type Command string

// Role says what a tool is for.
type Role string

const (
	// RoleGate is a command of the gate.
	RoleGate Role = "gate"
	// RoleFixer is a command that fixes what the gate found.
	RoleFixer Role = "fixer"
	// RoleSymbols is the symbol producer.
	RoleSymbols Role = "symbols"
	// RoleLookup is the code lookup server.
	RoleLookup Role = "lookup"
	// RoleMutate is the command that mutation-tests what changed
	// since a commit, which a build run puts in the shell variable base. What
	// it prints is given to the code review, so it prints little.
	RoleMutate Role = "mutate"
	// RoleMeasure is the slow measurement a product's config lists.
	RoleMeasure Role = "measure"
)

// Source says where a tool's command came from.
type Source string

const (
	// FromToolset is a command a toolset gives.
	FromToolset Source = "toolset"
	// FromConfig is a command a product's config overrides.
	FromConfig Source = "config"
)

// GateSteps are the gate's steps. A toolset gives a command for each step it
// has a tool for, and Tools lists them in this order.
var GateSteps = []string{"format", "build", "check", "api", "test"}

// stepNames are the names of every step a toolset may have a tool for. No
// fixer can take one, whether or not the toolset has the step.
var stepNames = append(slices.Clone(GateSteps), string(RoleSymbols), string(RoleLookup), string(RoleMutate))

// Tool is one command a build runs. A gate command is named by its step, the
// symbol producer `symbols`, the lookup server `lookup`, and a fixer by its
// own name; a config override names a tool by this name.
type Tool struct {
	Name    string
	Role    Role
	Command Command
	From    Source
	// WarnOnly says what the tool finds is a warning and never fails a brief;
	// only the check can be marked, by the toolset's check_warn_only key.
	WarnOnly bool
}

// Toolset is the tools a build runs for one kind of file, such as Go code or
// Markdown pages.
type Toolset struct {
	// Name identifies the toolset.
	Name string
	// Files are base-name patterns, as path.Match takes them, that the
	// toolset covers.
	Files []string
	// Install is rerun on every setup, so it is safe to rerun.
	Install Command
	// Tools are the gate commands in GateSteps order, the fixers as listed,
	// then symbols, lookup and mutate, each FromToolset. A step the toolset
	// leaves out has no tool.
	Tools []Tool
	// noTest and someTest match a line of a test command's output that says
	// that no test ran in a part of the code, and that some did. Both are nil
	// when the toolset gives no `no_tests`.
	noTest, someTest *regexp.Regexp
}

// RanNoTest reports whether the output of a test command that passed says
// that not one test ran, such as when the test it names doesn't exist. It is
// false when the output doesn't tell.
func (t Toolset) RanNoTest(output string) bool {
	if t.noTest == nil {
		return false
	}
	none := false
	for line := range strings.Lines(output) {
		line = strings.TrimRight(line, "\r\n")
		switch {
		case t.noTest.MatchString(line):
			none = true
		case t.someTest.MatchString(line):
			return false
		}
	}
	return none
}

// Tool returns the tool with the given name.
func (t Toolset) Tool(name string) (Tool, bool) {
	for _, tl := range t.Tools {
		if tl.Name == name {
			return tl, true
		}
	}
	return Tool{}, false
}

// matches reports whether the file's base name matches one of the toolset's
// patterns.
func (t Toolset) matches(file string) bool {
	base := path.Base(file)
	return slices.ContainsFunc(t.Files, func(pat string) bool {
		ok, _ := path.Match(pat, base)
		return ok
	})
}

type wire struct {
	Name    string            `yaml:"name"`
	Files   []string          `yaml:"files"`
	Install string            `yaml:"install"`
	Gate    map[string]string `yaml:"gate"`
	Fixers  []struct {
		Name string `yaml:"name"`
		Run  string `yaml:"run"`
	} `yaml:"fixers"`
	Symbols string `yaml:"symbols"`
	Lookup  string `yaml:"lookup"`
	Mutate  string `yaml:"mutate"`
	// CheckWarnOnly marks the check as one that only warns.
	CheckWarnOnly bool `yaml:"check_warn_only"`
	// NoTests are regular expressions for the lines a test command prints: one
	// for a part of the code where no test ran, one for a part where some did.
	// A line both match counts as none.
	NoTests *struct {
		None string `yaml:"none"`
		Some string `yaml:"some"`
	} `yaml:"no_tests"`
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

// Parse reads a toolset file. `name`, `files` and `install` are required, as
// are a listed fixer's `name` and `run`; a missing or blank step is left out.
// What is unknown or repeated is refused.
func Parse(data []byte) (Toolset, error) {
	var w wire
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&w); err != nil && err != io.EOF {
		return Toolset{}, err
	}
	if err := dec.Decode(new(wire)); err != io.EOF {
		return Toolset{}, fmt.Errorf("a toolset file holds one toolset; remove the second document")
	}
	if blank(w.Name) {
		return Toolset{}, fmt.Errorf("`name` is missing")
	}
	if len(w.Files) == 0 {
		return Toolset{}, fmt.Errorf("`files` is missing")
	}
	for i, p := range w.Files {
		if blank(p) {
			return Toolset{}, fmt.Errorf("files[%d] is empty; give a pattern such as *.ext", i)
		}
		if strings.Contains(p, "/") {
			return Toolset{}, fmt.Errorf("files[%d]: %s has a /; patterns match a file's base name", i, p)
		}
		if _, err := path.Match(p, ""); err != nil {
			return Toolset{}, fmt.Errorf("files[%d]: %s isn't a pattern path.Match takes", i, p)
		}
	}
	if blank(w.Install) {
		return Toolset{}, fmt.Errorf("`install` is missing")
	}
	for _, k := range slices.Sorted(maps.Keys(w.Gate)) {
		if !slices.Contains(GateSteps, k) {
			return Toolset{}, fmt.Errorf("gate.%s isn't a gate step; the steps are %s", k, strings.Join(GateSteps, ", "))
		}
	}
	ts := Toolset{Name: w.Name, Files: w.Files, Install: Command(w.Install)}
	if n := w.NoTests; n != nil {
		var err error
		if ts.noTest, err = linePattern("none", n.None); err != nil {
			return Toolset{}, err
		}
		if ts.someTest, err = linePattern("some", n.Some); err != nil {
			return Toolset{}, err
		}
	}
	seen := map[string]bool{} // the fixers' names
	add := func(name string, role Role, cmd string) {
		warnOnly := w.CheckWarnOnly && role == RoleGate && name == "check"
		ts.Tools = append(ts.Tools, Tool{Name: name, Role: role, Command: Command(cmd), From: FromToolset, WarnOnly: warnOnly})
	}
	for _, step := range GateSteps {
		if !blank(w.Gate[step]) {
			add(step, RoleGate, w.Gate[step])
		}
	}
	for i, f := range w.Fixers {
		if blank(f.Name) {
			return Toolset{}, fmt.Errorf("fixers[%d]: `name` is missing", i)
		}
		if blank(f.Run) {
			return Toolset{}, fmt.Errorf("fixers[%d]: `run` is missing", i)
		}
		if slices.Contains(stepNames, f.Name) {
			return Toolset{}, stepNameError(i, f.Name)
		}
		if seen[f.Name] {
			return Toolset{}, fmt.Errorf("fixers[%d]: %s already has a tool named %s", i, w.Name, f.Name)
		}
		seen[f.Name] = true
		add(f.Name, RoleFixer, f.Run)
	}
	if !blank(w.Symbols) {
		add("symbols", RoleSymbols, w.Symbols)
	}
	if !blank(w.Lookup) {
		add("lookup", RoleLookup, w.Lookup)
	}
	if !blank(w.Mutate) {
		add("mutate", RoleMutate, w.Mutate)
	}
	return ts, nil
}

// linePattern compiles one of the patterns of `no_tests`.
func linePattern(key, pattern string) (*regexp.Regexp, error) {
	if blank(pattern) {
		return nil, fmt.Errorf("no_tests: `%s` is missing", key)
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("no_tests.%s: %w", key, err)
	}
	return re, nil
}

// stepNameError refuses the fixer at index i for taking a step's name.
func stepNameError(i int, name string) error {
	return fmt.Errorf("fixers[%d]: %s is the name of a step; give the fixer another name", i, name)
}

// Catalogue is a set of toolsets by name.
type Catalogue struct {
	byName map[string]Toolset
}

// NewCatalogue holds the toolsets, refusing two with one name.
func NewCatalogue(ts ...Toolset) (Catalogue, error) {
	c := Catalogue{byName: map[string]Toolset{}}
	for _, t := range ts {
		if _, ok := c.byName[t.Name]; ok {
			return Catalogue{}, fmt.Errorf("two toolsets are named %s", t.Name)
		}
		c.byName[t.Name] = t
	}
	return c, nil
}

// Lookup returns the toolset with the given name.
func (c Catalogue) Lookup(name string) (Toolset, bool) {
	t, ok := c.byName[name]
	return t, ok
}

// Names lists the toolset names, sorted.
func (c Catalogue) Names() []string {
	return slices.Sorted(maps.Keys(c.byName))
}

// ForFile returns the toolset whose patterns match the file's base name, the
// first by name if several do.
func (c Catalogue) ForFile(file string) (Toolset, bool) {
	for _, name := range c.Names() {
		if t := c.byName[name]; t.matches(file) {
			return t, true
		}
	}
	return Toolset{}, false
}

//go:embed toolsets
var shipped embed.FS

// Shipped is the catalogue of toolsets foreman ships, compiled into mason.
func Shipped() (Catalogue, error) { return FromFS(shipped) }

// FromFS is the catalogue of the toolsets in fsys's toolsets folder, one
// *.yaml file each. A file that doesn't parse is named in the error.
func FromFS(fsys fs.FS) (Catalogue, error) {
	files, err := fs.Glob(fsys, "toolsets/*.yaml")
	if err != nil {
		return Catalogue{}, err
	}
	var all []Toolset
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return Catalogue{}, err
		}
		t, err := Parse(data)
		if err != nil {
			return Catalogue{}, fmt.Errorf("%s: %w", f, err)
		}
		all = append(all, t)
	}
	return NewCatalogue(all...)
}
