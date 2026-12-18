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
