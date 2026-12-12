package main

import (
	"fmt"
	"sync"

	"github.com/andycondon/loremason/internal/registry"
	sparkyschema "github.com/andycondon/loremason/packs/sparky/schema"
	"github.com/andycondon/loremason/schema"
)

// loadTypes builds the one registry the commands use: the core's types and
// sparky's. sparky knows no other pack.
var loadTypes = sync.OnceValues(func() (*registry.Registry, error) {
	return registry.Parse(schema.FS, sparkyschema.Pack)
})

// types returns the registry. It panics if loadTypes failed; open reports
// that first, and the tests rule it out.
func types() *registry.Registry {
	reg, err := loadTypes()
	if err != nil {
		panic(fmt.Sprintf("the built-in schemas are broken: %v", err))
	}
	return reg
}
