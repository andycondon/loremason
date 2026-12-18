package pluginlint

import (
	"reflect"
	"testing"
)

// ---- unlistedPlugins ----

func TestUnlistedPlugins(t *testing.T) {
	plugin := func(name string) string { return `{"name": "` + name + `"}` }
	const mp = MarketplacePath
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"unlisted folders", map[string]string{
			mp:                          marketplace(entry("a", "./a")),
			"a/" + ManifestPath:         plugin("a"),
			"b/" + ManifestPath:         plugin("b"),
			"deep/c/" + ManifestPath:    plugin("c"),
			".hidden/d/" + ManifestPath: plugin("d"),
			"a/.git/e/" + ManifestPath:  plugin("e"),
		}, []string{"b/" + ManifestPath + ":1 unlisted-plugin", "deep/c/" + ManifestPath + ":1 unlisted-plugin"}},
		{"all listed", map[string]string{
			mp:                  marketplace(entry("a", "./a"), entry("b", "./x/../b")),
			"a/" + ManifestPath: plugin("a"),
			"b/" + ManifestPath: plugin("b"),
		}, nil},
		{"root listed", map[string]string{
			mp:           marketplace(entry("r", "./")),
			ManifestPath: plugin("r"),
		}, nil},
		{"root unlisted", map[string]string{
			mp:           marketplace(),
			ManifestPath: plugin("r"),
		}, []string{ManifestPath + ":1 unlisted-plugin"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := places(Lint(Input{Repo: load(t, tt.files)}))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("places = %v, want %v", got, tt.want)
			}
		})
	}
}

// ---- notPluginFolders ----

func TestNotPluginFolders(t *testing.T) {
	files := map[string]string{
		MarketplacePath:     marketplace(entry("a", "./a"), entry("b", "./b"), entry("c", "./c")),
		"a/" + ManifestPath: `{"name": "a"}`,
		"b/README.md":       "x",
	}
	got := places(Lint(Input{Repo: load(t, files)}))
	want := []string{MarketplacePath + ":4 not-a-plugin-folder", MarketplacePath + ":5 not-a-plugin-folder"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("places = %v, want %v", got, want)
	}
}

// ---- misnamedPlugins ----

func TestMisnamedPlugins(t *testing.T) {
	files := map[string]string{
		// c2: an entry with no name is left to claude plugin validate
		MarketplacePath:      marketplace(entry("a", "./a"), entry("b", "./b"), entry("c", "./c"), `{"source": "./c2"}`),
		"a/" + ManifestPath:  `{"name": "other"}`,
		"b/" + ManifestPath:  `{"name": "b"}`,
		"c/" + ManifestPath:  `{}`,
		"c2/" + ManifestPath: `{"name": "c2"}`,
	}
	got := places(Lint(Input{Repo: load(t, files)}))
	want := []string{MarketplacePath + ":3 plugin-name-mismatch"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("places = %v, want %v", got, want)
	}
}

// ---- sources that aren't paths ----

// An entry whose source isn't a path in the repo ships nothing the repo
// holds: it is no plugin and no check reports it. A bad path is left to
// `claude plugin validate`, and a remote source is valid.
func TestOtherSourcesReportNothing(t *testing.T) {
	r := load(t, map[string]string{
		MarketplacePath: marketplace(
			entry("x", "x"),
			entry("up", "../up"),
			`{"name": "g", "source": {"source": "github", "repo": "o/r"}}`,
			`{"name": "n"}`,
		),
	})
	if got := places(Lint(Input{Repo: r})); got != nil {
		t.Errorf("places = %v, want none", got)
	}
	if len(r.Plugins) != 0 {
		t.Errorf("got %d plugins, want none", len(r.Plugins))
	}
}

// ---- a clean marketplace ----

func TestCleanMarketplace(t *testing.T) {
	files := map[string]string{
		MarketplacePath:           marketplace(entry("a", "./a"), entry("b", "./tools/b")),
		"a/" + ManifestPath:       `{"name": "a"}`,
		"tools/b/" + ManifestPath: `{"name": "b"}`,
		"a/skills/s/SKILL.md":     "x",
		"tools/b/agents/g.md":     "x",
		".work/z/" + ManifestPath: `{"name": "z"}`,
	}
	if got := places(Lint(Input{Repo: load(t, files)})); got != nil {
		t.Errorf("places = %v, want none", got)
	}
}
