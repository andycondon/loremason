// Package sparkytest gives sparky's tests their registry, and stand-ins for
// KiCad's command-line program and for git.
package sparkytest

import (
	"sync"
	"testing"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/packs/sparky/schema"
	coreschema "github.com/andycondon/loremason/schema"
)

var load = sync.OnceValues(func() (*registry.Registry, error) {
	return registry.Parse(coreschema.FS, schema.Pack)
})

// Registry returns the core's types and the sparky pack's, as a sparky test
// needs them. It fails the test if they don't load.
func Registry(t testing.TB) *registry.Registry {
	t.Helper()
	reg, err := load()
	if err != nil {
		t.Fatal(err)
	}
	return reg
}
