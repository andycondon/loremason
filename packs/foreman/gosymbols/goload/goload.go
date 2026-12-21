// Package goload loads a Go module's packages with
// golang.org/x/tools/go/packages (which runs `go list`) for gosymbols.
package goload

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/andycondon/loremason/packs/foreman/gosymbols"
)

// maxShown is how many build errors BuildError's message lists.
const maxShown = 10

// BuildError is the code failing to build: the errors of the packages loaded.
type BuildError struct {
	Errors []string
}

func (e *BuildError) Error() string {
	var b strings.Builder
	b.WriteString("the code doesn't build:")
	for i, msg := range e.Errors {
		if i == maxShown {
			fmt.Fprintf(&b, "\n  and %d more", len(e.Errors)-maxShown)
			break
		}
		b.WriteString("\n  " + msg)
	}
	return b.String()
}

// Load returns the root packages that patterns match in the module at dir,
// sorted by path, type-checked. A pattern matching nothing gives an empty
// slice. If any package has errors it returns a *BuildError instead.
func Load(ctx context.Context, dir string, patterns []string) ([]gosymbols.Package, error) {
	cfg := &packages.Config{
		Context: ctx,
		Dir:     dir,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo,
		Tests: false,
	}
	roots, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, fmt.Errorf("can't load the Go packages: %w", err)
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i].PkgPath < roots[j].PkgPath })
	var errs []string
	for _, p := range roots {
		for _, e := range p.Errors {
			errs = append(errs, e.Error())
		}
	}
	if len(errs) > 0 {
		return nil, &BuildError{Errors: errs}
	}
	out := make([]gosymbols.Package, 0, len(roots))
	for _, p := range roots {
		out = append(out, gosymbols.Package{
			Path: p.PkgPath, Fset: p.Fset, Files: p.Syntax, Types: p.Types, Info: p.TypesInfo,
		})
	}
	return out, nil
}
