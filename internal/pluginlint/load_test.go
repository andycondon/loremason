package pluginlint

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// ---- Load ----

func TestLoadReadsTheShippedPlugins(t *testing.T) {
	r := load(t, map[string]string{
		MarketplacePath:                          marketplace(entry("alpha", "./tools/alpha"), entry("beta", "./beta")),
		"tools/alpha/.claude-plugin/plugin.json": `{"name": "alpha"}`,
		"tools/alpha/skills/one/SKILL.md":        "x",
		"tools/alpha/skills/two/SKILL.md":        "x",
		"tools/alpha/skills/notes/README.md":     "x",
		"tools/alpha/agents/helper.md":           "x",
		"tools/alpha/agents/notes.txt":           "x",
		"beta/.claude-plugin/plugin.json":        `{"name": "beta"}`,
		"beta/agents/x.md":                       "x",
	})
	if len(r.Plugins) != 2 {
		t.Fatalf("got %d plugins, want 2", len(r.Plugins))
	}
	want := Plugin{
		Name:   "alpha",
		Dir:    "tools/alpha",
		Skills: []Item{{"one", "tools/alpha/skills/one/SKILL.md"}, {"two", "tools/alpha/skills/two/SKILL.md"}},
		Agents: []Item{{"helper", "tools/alpha/agents/helper.md"}},
	}
	if !reflect.DeepEqual(*r.Plugins[0], want) {
		t.Errorf("plugin 0 = %+v, want %+v", *r.Plugins[0], want)
	}
	b := r.Plugins[1]
	if b.Name != "beta" || b.Dir != "beta" || len(b.Skills) != 0 ||
		!slices.Equal(b.Agents, []Item{{"x", "beta/agents/x.md"}}) {
		t.Errorf("plugin 1 = %+v", *b)
	}
}

func TestLoadPlacesEachEntry(t *testing.T) {
	text := "{\n  \"name\": \"m\",\n  \"plugins\": [\n    {\n      \"name\": \"a\",\n      \"source\": \"./a\"\n    },\n    {\"name\": \"b\", \"source\": \"./b\"},\n\n\t{\"name\": \"c\", \"source\": \"./c\"}\n  ]\n}\n"
	r := load(t, map[string]string{MarketplacePath: text})
	var lines []int
	var names []string
	for _, e := range r.Marketplace.Entries {
		lines = append(lines, e.Line)
		names = append(names, e.Name)
	}
	if !slices.Equal(lines, []int{4, 8, 10}) {
		t.Errorf("lines = %v, want [4 8 10]", lines)
	}
	if !slices.Equal(names, []string{"a", "b", "c"}) {
		t.Errorf("names = %v", names)
	}

	r = load(t, map[string]string{MarketplacePath: `{"plugins":[{"name":"a"},{"name":"b"}]}`})
	if len(r.Marketplace.Entries) != 2 || r.Marketplace.Entries[0].Line != 1 || r.Marketplace.Entries[1].Line != 1 {
		t.Errorf("one-line entries = %+v", r.Marketplace.Entries)
	}
}

func TestLoadReadsSources(t *testing.T) {
	tests := []struct {
		in   string
		want Source
	}{
		{`"./x"`, Source{"./x", "x"}},
		{`"./"`, Source{"./", "."}},
		{`"./x/../y"`, Source{"./x/../y", "y"}},
		{`"x"`, Source{"x", ""}},
		{`"../x"`, Source{"../x", ""}},
		{`"./x/../../y"`, Source{"./x/../../y", ""}},
		{`{"source": "github", "repo": "o/r"}`, Source{`{"source":"github","repo":"o/r"}`, ""}},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			r := load(t, map[string]string{MarketplacePath: `{"plugins": [{"name": "p", "source": ` + tt.in + `}]}`})
			got := r.Marketplace.Entries[0].Source
			if got != tt.want {
				t.Errorf("Source = %+v, want %+v", got, tt.want)
			}
			if got.IsPath() != (tt.want.Dir != "") {
				t.Errorf("IsPath = %v", got.IsPath())
			}
		})
	}
	r := load(t, map[string]string{MarketplacePath: `{"plugins": [{"name": "p"}]}`})
	if got := r.Marketplace.Entries[0].Source; got != (Source{}) {
		t.Errorf("no source: Source = %+v, want zero", got)
	}
}

func TestLoadReadsManifests(t *testing.T) {
	r := load(t, map[string]string{
		MarketplacePath:                marketplace(entry("p", "./x"), entry("q", "./y"), entry("r", "./z"), entry("s", "./w")),
		"x/.claude-plugin/plugin.json": `{"name": "other"}`,
		"y/README.md":                  "x",
		"w/.claude-plugin/plugin.json": `{}`,
	})
	es := r.Marketplace.Entries
	if want := (&Manifest{Path: "x/.claude-plugin/plugin.json", Name: "other"}); !reflect.DeepEqual(es[0].Manifest, want) {
		t.Errorf("entry 0 manifest = %+v, want %+v", es[0].Manifest, want)
	}
	if es[1].Manifest != nil || es[2].Manifest != nil {
		t.Errorf("entries 1 and 2 should hold no manifest: %+v %+v", es[1].Manifest, es[2].Manifest)
	}
	if es[3].Manifest == nil || es[3].Manifest.Name != "" {
		t.Errorf("entry 3 manifest = %+v", es[3].Manifest)
	}
	var names, dirs []string
	for _, p := range r.Plugins {
		names = append(names, p.Name)
		dirs = append(dirs, p.Dir)
	}
	if !slices.Equal(names, []string{"p", "s"}) || !slices.Equal(dirs, []string{"x", "w"}) {
		t.Errorf("plugins = %v in %v", names, dirs)
	}
}

func TestLoadIgnoresWhatValidateChecks(t *testing.T) {
	r := load(t, map[string]string{
		MarketplacePath:                `{"name": "m", "owner": {"name": "o"}, "plugins": [{"name": "p", "source": "./p", "description": "d"}]}`,
		"p/.claude-plugin/plugin.json": `{"name": "p", "version": "1", "extra": [1, 2]}`,
	})
	if len(r.Plugins) != 1 {
		t.Errorf("got %d plugins, want 1", len(r.Plugins))
	}
	for _, text := range []string{`{}`, `{"plugins": null}`} {
		r := load(t, map[string]string{MarketplacePath: text})
		if len(r.Marketplace.Entries) != 0 {
			t.Errorf("%s: got %d entries", text, len(r.Marketplace.Entries))
		}
	}
}

func TestLoadRefuses(t *testing.T) {
	if _, err := Load(tree(nil)); !errors.Is(err, ErrNoMarketplace) {
		t.Errorf("empty tree: err = %v, want ErrNoMarketplace", err)
	}
	_, err := Load(tree(map[string]string{MarketplacePath: "{"}))
	if err == nil || errors.Is(err, ErrNoMarketplace) || !strings.HasPrefix(err.Error(), MarketplacePath) {
		t.Errorf("truncated marketplace: err = %v", err)
	}
	if _, err := Load(tree(map[string]string{MarketplacePath: "[]"})); err == nil {
		t.Error("array marketplace: want an error")
	}
	_, err = Load(tree(map[string]string{
		MarketplacePath:                marketplace(entry("p", "./p")),
		"p/.claude-plugin/plugin.json": "{",
	}))
	if err == nil || !strings.Contains(err.Error(), "p/.claude-plugin/plugin.json") {
		t.Errorf("bad plugin.json: err = %v", err)
	}
}

// ---- pluginFolders ----

func TestLoadFindsPluginFolders(t *testing.T) {
	const pj = `{"name": "n"}`
	r := load(t, map[string]string{
		".claude-plugin/marketplace.json":       marketplace(),
		".claude-plugin/plugin.json":            pj,
		"a/.claude-plugin/plugin.json":          pj,
		"a-b/.claude-plugin/plugin.json":        pj,
		"deep/x/y/.claude-plugin/plugin.json":   pj,
		".hidden/p/.claude-plugin/plugin.json":  pj,
		"a/.cache/q/.claude-plugin/plugin.json": pj,
		"b/c/README.md":                         "x",
	})
	want := []string{".", "a", "a-b", "deep/x/y"}
	if !slices.Equal(r.Folders, want) {
		t.Errorf("Folders = %q, want %q", r.Folders, want)
	}
	r = load(t, map[string]string{".claude-plugin/marketplace.json": marketplace()})
	if len(r.Folders) != 0 {
		t.Errorf("Folders = %q, want none", r.Folders)
	}
}
