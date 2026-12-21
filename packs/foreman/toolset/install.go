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

// Missing is a toolset setup couldn't install.
type Missing struct {
	// Toolset is the toolset's name.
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

// OK reports whether every listed toolset was installed.
func (r Report) OK() bool { return len(r.Missing) == 0 }

// InstallAll installs each toolset any product lists, once, in name order,
// through in. A name the catalogue doesn't hold is Missing with the reason an
// UnknownError gives, and in isn't asked. An install that fails is Missing
// with the error's text. Either way InstallAll goes on to the next, so the
// report names every toolset it couldn't install. Each Missing lists the
// products that list the toolset, sorted, with no repeats.
func InstallAll(ctx context.Context, listed map[string][]workspace.ToolsetUse, c Catalogue, in Installer) Report {
	owners := map[string]map[string]bool{}
	for id, uses := range listed {
		for _, u := range uses {
			if owners[u.Toolset] == nil {
				owners[u.Toolset] = map[string]bool{}
			}
			owners[u.Toolset][id] = true
		}
	}
	names := make([]string, 0, len(owners))
	for n := range owners {
		names = append(names, n)
	}
	sort.Strings(names)
	var r Report
	for _, n := range names {
		products := make([]string, 0, len(owners[n]))
		for id := range owners[n] {
			products = append(products, id)
		}
		sort.Strings(products)
		ts, ok := c.Lookup(n)
		if !ok {
			r.Missing = append(r.Missing, Missing{Toolset: n, Products: products,
				Reason: (&UnknownError{Toolset: n, Shipped: c.Names()}).Error()})
			continue
		}
		if err := in.Install(ctx, ts); err != nil {
			r.Missing = append(r.Missing, Missing{Toolset: n, Products: products, Reason: err.Error()})
			continue
		}
		r.Installed = append(r.Installed, n)
	}
	return r
}
