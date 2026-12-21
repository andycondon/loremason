package toolset

import (
	"context"
	"maps"
	"slices"
	"strings"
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

// InstallAll installs each toolset any of the products lists, once, in name
// order, through in. A toolset a product lists that foreman doesn't ship is
// Missing with the reason its UnknownError gives, and in isn't asked. An
// install that fails is Missing with the error's text. Either way InstallAll
// goes on to the next, so the report names every toolset it couldn't install.
// Each Missing lists the products that list the toolset, sorted, with no
// repeats.
func InstallAll(ctx context.Context, products []Product, c Catalogue, in Installer) Report {
	owners := map[string]map[string]bool{}
	unknown := map[string]*UnknownError{}
	own := func(name, id string) {
		if owners[name] == nil {
			owners[name] = map[string]bool{}
		}
		owners[name][id] = true
	}
	for _, p := range products {
		for _, u := range p.Uses {
			own(u.Toolset.Name, p.ID)
		}
		for _, e := range p.Unknown {
			own(e.Toolset, p.ID)
			unknown[e.Toolset] = e
		}
	}
	var r Report
	for _, n := range slices.Sorted(maps.Keys(owners)) {
		ids := slices.Sorted(maps.Keys(owners[n]))
		if e, ok := unknown[n]; ok {
			r.Missing = append(r.Missing, Missing{Toolset: n, Products: ids, Reason: e.Error()})
			continue
		}
		ts, _ := c.Lookup(n)
		if err := in.Install(ctx, ts); err != nil {
			r.Missing = append(r.Missing, Missing{Toolset: n, Products: ids, Reason: err.Error()})
			continue
		}
		r.Installed = append(r.Installed, n)
	}
	return r
}
