package buildrun

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAGateFailureIsBlamedOnABriefByTheFilesItNames(t *testing.T) {
	o := ownership{
		files:  []Path{"go.mod", "a/a.go", "a/a_test.go", "a/b.go", "c/c.go", "tools/build"},
		own:    []Path{"a/a.go", "a/new.go"},
		others: []Path{"a/b.go", "c/c.go"},
	}
	for output, want := range map[string]bool{
		"a/a.go:3:1: undefined: x":           true,
		"./a/new.go:3: bad":                  true,
		"/tmp/checkout/a/a.go: needs gofmt":  true,
		"    a_test.go:5: boom":              true,  // a file beside its own
		"# example.com/m/a\na/b.go:3: x":     false, // another brief's
		"c/c.go:1:1: x":                      false,
		"go.mod:3: unknown directive":        false,
		"c/c.go:1: x\na/a.go:2: y":           true,
		"the build failed":                   true, // names no file
		"":                                   true,
		"vet: (c/c.go) says \"go.mod\" bad.": false,
	} {
		assert.Equal(t, want, o.blames(output), "%q", output)
	}
}
