// Package schema embeds the sparky pack's record types: chain.
package schema

import (
	"embed"

	"github.com/andycondon/loremason/internal/registry"
)

//go:embed types.yaml *.json
var fsys embed.FS

// Pack is the sparky pack's schema, as cmd/mason builds it into mason.
var Pack = registry.Pack{Name: "sparky", FS: fsys}
