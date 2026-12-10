package registry

import (
	"sync"
	"testing"

	"github.com/andycondon/loremason/schema"
)

// parsedCore is the core's types, parsed once for the package's tests.
var parsedCore = sync.OnceValues(func() (*Registry, error) { return Parse(schema.FS) })

// coreTypes returns the core's types alone. registry's tests can't import
// testws/coretypes, which imports registry.
func coreTypes(t testing.TB) *Registry {
	t.Helper()
	r, err := parsedCore()
	if err != nil {
		t.Fatal(err)
	}
	return r
}
