package pluginlint

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

// tree is an in-memory repo holding files, each path relative to its root.
func tree(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for k, v := range files {
		m[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return m
}

// load is Load over tree(files), failing the test on an error.
func load(t *testing.T, files map[string]string) *Repo {
	t.Helper()
	r, err := Load(tree(files))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return r
}

// marketplace is a marketplace.json listing entries one per line: entry i
// (from 0) is on line 3+i.
func marketplace(entries ...string) string {
	if len(entries) == 0 {
		return "{\n  \"plugins\": []\n}\n"
	}
	return "{\n  \"plugins\": [\n" + "    " + strings.Join(entries, ",\n    ") + "\n  ]\n}\n"
}

// entry is one marketplace entry with a string source.
func entry(name, source string) string {
	return fmt.Sprintf(`{"name": %q, "source": %q}`, name, source)
}

// places is each problem's "<path>:<line> <code>", in order, for comparing without the wording.
func places(ps []Problem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, fmt.Sprintf("%s:%d %s", p.Path, p.Line, p.Code))
	}
	return out
}

// fullProfile is a lint profile that uses every key of the format.
const fullProfile = `version: 1
scan:
  - README.md
  - docs/**/*.md
not_plugins: [file]
groups:
  north: [alpha, beta]
  south: rest
rules:
  - source: north
    target: south
    may_not_name: [agents]
  - source: alpha:one
    target: south
    may_not_name: [skills, agents]
tables:
  - file: README.md
    header: Plugin
    lists: plugins
`

// refusalsOf is err's refusals, failing the test unless err is a *ProfileError.
func refusalsOf(t *testing.T, err error) []Refusal {
	t.Helper()
	var pe *ProfileError
	if !errors.As(err, &pe) {
		t.Fatalf("error = %v (%T), want a *ProfileError", err, err)
	}
	return pe.Refusals
}
