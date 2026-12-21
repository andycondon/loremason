package toolset

import (
	"context"
	"sort"
	"strings"

	"github.com/andycondon/loremason/internal/workspace"
)

// Installer is the port setup installs a toolset through. An error says why
// the install failed and names the toolset.
type Installer interface {
	Install(ctx context.Context, t Toolset) error
}

// Missing is a listed toolset setup couldn't install.
type Missing struct {
	// Toolset is the name the products listed.
	Toolset string
	// Products are the ids of the products that list it, sorted.
	Products []string
	// Reason says why it couldn't be installed.
	Reason string
}

// String gives the reason and the products that list the toolset.
func (m Missing) String() string {
	return m.Reason + " (listed by " + strings.Join(m.Products, ", ") + ")"
}

// Report is what InstallAll did.
type Report struct {
	// Installed are the names of the toolsets installed, in name order.
	Installed []string
	// Missing are the toolsets that couldn't be installed, in name order.
	Missing []Missing
}

// OK says every listed toolset was installed.
func (r Report) OK() bool { return len(r.Missing) == 0 }

// InstallAll installs each toolset any product lists, once, in name order,
// through in. A name the catalogue doesn't hold is Missing with the
// UnknownError text, and in isn't asked to install it; a name in fails to
// install is Missing with the error's text. Either way it goes on to the next,
// so the report names every toolset that couldn't be installed.
func InstallAll(ctx context.Context, listed map[string][]workspace.ToolsetUse, c Catalogue, in Installer) Report {
	by := map[string][]string{}
	for id, uses := range listed {
		for _, u := range uses {
			if !contains(by[u.Toolset], id) {
				by[u.Toolset] = append(by[u.Toolset], id)
			}
		}
	}
	names := make([]string, 0, len(by))
	for n, ids := range by {
		sort.Strings(ids)
		names = append(names, n)
	}
	sort.Strings(names)
	var r Report
	for _, name := range names {
		ts, ok := c.Lookup(name)
		if !ok {
			r.Missing = append(r.Missing, Missing{Toolset: name, Products: by[name], Reason: (&UnknownError{Toolset: name, Shipped: c.Names()}).Error()})
			continue
		}
		if err := in.Install(ctx, ts); err != nil {
			r.Missing = append(r.Missing, Missing{Toolset: name, Products: by[name], Reason: err.Error()})
			continue
		}
		r.Installed = append(r.Installed, name)
	}
	return r
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
