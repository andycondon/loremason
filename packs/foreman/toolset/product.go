package toolset

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/words"
	"github.com/andycondon/loremason/internal/workspace"
)

// markdownToolset is the name of the toolset for pages, which gives way to
// any other toolset that covers a file.
const markdownToolset = "markdown"

// Use is one toolset a product lists, resolved against the catalogue.
type Use struct {
	// Toolset is the toolset as foreman ships it.
	Toolset Toolset
	// Paths are the folders or files it covers inside the product's checkout.
	Paths []string
	// Overrides are the commands the config runs instead of the toolset's, by
	// tool name.
	Overrides map[string]Command
	// Fixers are the fixers the config adds beside the toolset's.
	Fixers []Tool
	// Skip are the names of the tools the build doesn't run for this product.
	Skip []string
	// Measure is the slow measurement the config lists, empty when none.
	Measure Command
}

// Covers reports whether the toolset covers the file: the file is under one
// of the paths and its base name matches one of the toolset's patterns.
func (u Use) Covers(file string) bool {
	under := false
	for _, p := range u.Paths {
		if p == "." || file == p || strings.HasPrefix(file, p+"/") {
			under = true
			break
		}
	}
	if !under {
		return false
	}
	base := path.Base(file)
	for _, pat := range u.Toolset.Files {
		if ok, _ := path.Match(pat, base); ok {
			return true
		}
	}
	return false
}

// Tools returns every tool the build runs for this use: the toolset's tools
// in order, an overridden one taking the config's command, and the config's
// own fixers after the gate commands and the toolset's fixers, before
// symbols, lookup and mutate. A skipped tool is left out.
// A listed measure comes last, as a tool named measure with the measure role.
func (u Use) Tools() []Tool {
	out := make([]Tool, 0, len(u.Toolset.Tools)+len(u.Fixers)+1)
	own := u.Fixers // the config's, until they are placed
	for _, tl := range u.Toolset.Tools {
		if slices.Contains(u.Skip, tl.Name) {
			continue
		}
		switch tl.Role {
		case RoleSymbols, RoleLookup, RoleMutate:
			out, own = append(out, own...), nil
		}
		if cmd, ok := u.Overrides[tl.Name]; ok {
			tl.Command, tl.From = cmd, FromConfig
		}
		out = append(out, tl)
	}
	out = append(out, own...)
	if u.Measure != "" {
		out = append(out, Tool{Name: "measure", Role: RoleMeasure, Command: u.Measure, From: FromConfig})
	}
	return out
}

// UnknownError says a product lists a toolset foreman doesn't ship.
type UnknownError struct {
	// Toolset is the name the product listed.
	Toolset string
	// Shipped are the names foreman ships, sorted.
	Shipped []string
}

// Error names the toolset and what foreman ships.
func (e *UnknownError) Error() string {
	if len(e.Shipped) == 0 {
		return fmt.Sprintf("foreman ships no toolset named %s; it ships none yet", e.Toolset)
	}
	return fmt.Sprintf("foreman ships no toolset named %s; it ships: %s", e.Toolset, strings.Join(e.Shipped, ", "))
}

// OverlapError says more than one of a product's toolsets cover the files
// given. The markdown toolset isn't counted beside another toolset.
type OverlapError struct {
	// Product is the product's id.
	Product string
	// Covering lists, by toolset name, the files it covers, in the order given.
	Covering map[string][]string
}

// Error names each covering toolset with its files.
func (e *OverlapError) Error() string {
	names := slices.Sorted(maps.Keys(e.Covering))
	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, fmt.Sprintf("%s covers %s", n, strings.Join(e.Covering[n], ", ")))
	}
	return fmt.Sprintf("%s cover these files: %s; give a brief one toolset's files",
		words.Plural(len(names), "toolset"), strings.Join(parts, "; "))
}

// Product is one product's toolsets, resolved. It is not workspace.Product,
// which is where the product's checkout is.
type Product struct {
	// ID is the product's id.
	ID string
	// Uses are the toolsets the product lists that foreman ships and that
	// carry no fault, in the order listed.
	Uses []Use
	// Unknown are the listed toolsets foreman doesn't ship, in the order
	// listed.
	Unknown []*UnknownError
}

// Resolve resolves a product's listed toolsets against the catalogue and
// returns every fault, in the order listed: an unknown toolset (an error
// wrapping an *UnknownError), an override of a tool the toolset lacks, a skip
// of any tool but mutate, the only one of a toolset's tools a config can
// skip, and a config fixer named like one of the toolset's tools, like a step
// the toolset leaves out or, when the entry lists a measure, named measure.
// One entry's fault never
// hides another's, so the faults don't depend on the order of the entries. An
// entry with a fault is left out of Uses.
func Resolve(id string, listed []workspace.ToolsetUse, c Catalogue) (Product, []error) {
	p := Product{ID: id}
	var faults []error
	for i, e := range listed {
		ts, ok := c.Lookup(e.Toolset)
		if !ok {
			unknown := &UnknownError{Toolset: e.Toolset, Shipped: c.Names()}
			p.Unknown = append(p.Unknown, unknown)
			faults = append(faults, fmt.Errorf("toolsets.%s[%d]: %w", id, i, unknown))
			continue
		}
		before := len(faults)
		for _, n := range slices.Sorted(maps.Keys(e.Commands)) {
			if _, ok := ts.Tool(n); !ok {
				toolNames := make([]string, 0, len(ts.Tools))
				for _, tl := range ts.Tools {
					toolNames = append(toolNames, tl.Name)
				}
				faults = append(faults, fmt.Errorf("toolsets.%s[%d].commands.%s: %s has no tool named %s; its tools are %s",
					id, i, n, ts.Name, n, strings.Join(toolNames, ", ")))
			}
		}
		for j, n := range e.Skip {
			if n != string(RoleMutate) {
				faults = append(faults, fmt.Errorf("toolsets.%s[%d].skip[%d]: %s can't be skipped; only mutate can", id, i, j, n))
			}
		}
		u := Use{Toolset: ts, Paths: append([]string(nil), e.Paths...), Skip: append([]string(nil), e.Skip...)}
		if len(e.Commands) > 0 {
			u.Overrides = make(map[string]Command, len(e.Commands))
			for n, cmd := range e.Commands {
				u.Overrides[n] = Command(cmd)
			}
		}
		u.Measure = Command(e.Measure)
		for j, f := range e.Fixers {
			if e.Measure != "" && f.Name == "measure" {
				faults = append(faults, fmt.Errorf("toolsets.%s[%d].fixers[%d]: the entry lists a measure, which is a tool named measure; give the fixer another name", id, i, j))
				continue
			}
			if _, ok := ts.Tool(f.Name); ok {
				faults = append(faults, fmt.Errorf("toolsets.%s[%d].fixers[%d]: %s already has a tool named %s; to replace it, give its command under commands",
					id, i, j, ts.Name, f.Name))
				continue
			}
			if slices.Contains(stepNames, f.Name) {
				faults = append(faults, fmt.Errorf("toolsets.%s[%d].%w", id, i, stepNameError(j, f.Name)))
				continue
			}
			u.Fixers = append(u.Fixers, Tool{Name: f.Name, Role: RoleFixer, Command: Command(f.Run), From: FromConfig})
		}
		if len(faults) == before {
			p.Uses = append(p.Uses, u)
		}
	}
	return p, faults
}

// ForProduct is Resolve for a build that needs every listed toolset sound: it
// returns the first fault Resolve finds, in the order listed.
func ForProduct(id string, listed []workspace.ToolsetUse, c Catalogue) (Product, error) {
	p, faults := Resolve(id, listed, c)
	if len(faults) > 0 {
		return Product{}, faults[0]
	}
	return p, nil
}

// Pick returns the one toolset that covers the files of a brief or change
// contract. It reports false, with no error, when none covers any file, and
// an *OverlapError when more than one does. The markdown toolset is picked
// only when no other toolset covers any of the files: beside another, the
// result is as if the product didn't list it. Files no toolset covers may sit
// beside covered ones. A file must be a clean path inside the checkout.
func (p Product) Pick(files []string) (Use, bool, error) {
	for _, f := range files {
		if err := workspace.CheckRelPath("file", f); err != nil {
			return Use{}, false, err
		}
	}
	var hit []Use
	covering := map[string][]string{}
	for _, u := range p.Uses {
		var covered []string
		for _, f := range files {
			if u.Covers(f) {
				covered = append(covered, f)
			}
		}
		if len(covered) > 0 {
			hit = append(hit, u)
			covering[u.Toolset.Name] = append(covering[u.Toolset.Name], covered...)
		}
	}
	if _, pages := covering[markdownToolset]; pages && len(covering) > 1 {
		delete(covering, markdownToolset)
		hit = slices.DeleteFunc(hit, func(u Use) bool { return u.Toolset.Name == markdownToolset })
	}
	switch len(hit) {
	case 0:
		return Use{}, false, nil
	case 1:
		return hit[0], true, nil
	}
	return Use{}, false, &OverlapError{Product: p.ID, Covering: covering}
}
