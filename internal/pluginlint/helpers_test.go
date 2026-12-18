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

// shipping is the files of a repo whose marketplace lists each name, in
// order, at ./<name>, each a plugin folder, plus extra (which may add a
// .mason-lint.yaml or skills and agents).
func shipping(names []string, extra map[string]string) map[string]string {
	files := map[string]string{}
	var entries []string
	for _, n := range names {
		entries = append(entries, entry(n, "./"+n))
		files[n+"/.claude-plugin/plugin.json"] = fmt.Sprintf(`{"name": %q}`, n)
	}
	files[MarketplacePath] = marketplace(entries...)
	for k, v := range extra {
		files[k] = v
	}
	return files
}

// loadProfile is LoadProfile over tree(files), with the repo load(t, files) reads.
func loadProfile(t *testing.T, files map[string]string) (*Profile, error) {
	t.Helper()
	return LoadProfile(tree(files), load(t, files))
}

// groupPlugins is each group's name and its plugins' names, as "name: a b".
func groupPlugins(p *Profile) []string {
	var out []string
	for _, g := range p.Groups {
		out = append(out, g.Name+": "+strings.Join(pluginNames(g), " "))
	}
	return out
}

// pluginNames is the names of a group's plugins, in order.
func pluginNames(g *Group) []string {
	var out []string
	for _, p := range g.Plugins {
		out = append(out, p.Name)
	}
	return out
}
