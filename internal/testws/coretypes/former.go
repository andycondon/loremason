package coretypes

import (
	"io/fs"
	"strings"
	"sync"
	"testing/fstest"

	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/schema"
)

var former = sync.OnceValue(func() *registry.Registry {
	files := fstest.MapFS{}
	names, err := fs.Glob(schema.FS, "*")
	if err != nil {
		panic(err)
	}
	for _, name := range names {
		data, err := fs.ReadFile(schema.FS, name)
		if err != nil {
			panic(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	types := files["types.yaml"]
	const finding = "  finding:\n    prefix: fnd\n"
	if !strings.Contains(string(types.Data), finding) {
		panic("types.yaml no longer declares finding as " + finding)
	}
	types.Data = []byte(strings.Replace(string(types.Data), finding, finding+"    formerly: {folder: digest, prefixes: [dg]}\n", 1))
	r, err := registry.Parse(files)
	if err != nil {
		panic("the core schemas with a former name are broken: " + err.Error())
	}
	return r
})

// FormerFinding returns the core's types with finding declaring that its
// records were once kept in graph/digest/ with the ID prefix dg, for tests of a
// renamed type (registry.Type.Formerly), which no shipped type is.
func FormerFinding() *registry.Registry { return former() }
