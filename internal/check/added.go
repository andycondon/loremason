package check

import (
	"slices"

	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/registry"
)

// Delta is what new contents would change in what validate reports.
type Delta struct {
	Added   diag.List // what the new graph reports that before didn't (List.Since)
	Changed []string  // paths outside the overlay edited, added or removed on disk since before: File.Sum differs, or the path is in only one of the two graphs
}

// Added loads the graph at root with over in place of those files, checks
// it (Graph), and compares it with before. It writes nothing.
func Added(root string, reg *registry.Registry, allowed graph.Allowed, before *Result, over graph.Overlay) (Delta, error) {
	g, loaded, err := graph.LoadWith(root, reg, allowed, over)
	if err != nil {
		return Delta{}, err
	}
	after := Graph(g, loaded, reg)

	sums := func(g *graph.Graph) map[string][32]byte {
		m := make(map[string][32]byte, len(g.Files))
		for _, f := range g.Files {
			m[f.Path] = f.Sum
		}
		return m
	}
	was, now := sums(before.Graph), sums(g)
	var changed []string
	consider := func(path string) {
		if _, ok := over[path]; ok {
			return
		}
		a, inWas := was[path]
		b, inNow := now[path]
		if inWas != inNow || a != b {
			changed = append(changed, path)
		}
	}
	for path := range was {
		consider(path)
	}
	for path := range now {
		if _, ok := was[path]; !ok {
			consider(path)
		}
	}
	slices.Sort(changed)
	return Delta{Added: after.Diagnostics.Since(before.Diagnostics), Changed: changed}, nil
}
