package toolset_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// kit builds a toolset file with made-up commands and returns it parsed. The
// files default to ["*.<name>"].
func kit(t *testing.T, name string, files ...string) toolset.Toolset {
	t.Helper()
	if len(files) == 0 {
		files = []string{"*." + name}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "name: %s\nfiles:\n", name)
	for _, f := range files {
		fmt.Fprintf(&b, "  - %q\n", f)
	}
	fmt.Fprintf(&b, "install: %s-install\ngate:\n", name)
	for _, s := range toolset.GateSteps {
		fmt.Fprintf(&b, "  %s: %s-%s\n", s, name, s)
	}
	fmt.Fprintf(&b, "fixers:\n  - name: tidy\n    run: %s-tidy\n", name)
	fmt.Fprintf(&b, "symbols: %s-symbols\nlookup: %s-lookup\n", name, name)
	ts, err := toolset.Parse([]byte(b.String()))
	require.NoError(t, err)
	return ts
}
