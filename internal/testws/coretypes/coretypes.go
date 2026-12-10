// Package coretypes holds the core's record types alone, for core tests.
// Only tests import it.
package coretypes

import (
	"sync"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/schema"
)

var load = sync.OnceValue(func() *registry.Registry {
	r, err := registry.Parse(schema.FS)
	if err != nil {
		panic("the core schemas are broken: " + err.Error())
	}
	return r
})

// Registry returns the core's types alone, parsed once from the embedded
// core schema; it panics if they don't load, which registry's tests rule out.
// It is for core tests: a core test passes the core's types.
func Registry() *registry.Registry { return load() }
