package main

import (
	"fmt"
	"sync"

	"github.com/andycondon/loremason/internal/registry"
	sparkyschema "github.com/andycondon/loremason/packs/sparky/schema"
	"github.com/andycondon/loremason/schema"
)

// packs are the type packs built into mason: their schemas, never their
// commands. Until the sparky binary step, margin.go also imports sparky's code.
var packs = []registry.Pack{sparkyschema.Pack}

// loadTypes builds the one registry the commands use: the core's types and
// every pack's. A test stands in another.
var loadTypes = sync.OnceValues(func() (*registry.Registry, error) {
	return registry.Parse(schema.FS, packs...)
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
