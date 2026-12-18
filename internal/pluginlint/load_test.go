package pluginlint

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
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
		Skills: []Item{{Name: "one", Path: "tools/alpha/skills/one/SKILL.md"}, {Name: "two", Path: "tools/alpha/skills/two/SKILL.md"}},
		Agents: []Item{{Name: "helper", Path: "tools/alpha/agents/helper.md"}},
	}
	if !reflect.DeepEqual(*r.Plugins[0], want) {
		t.Errorf("plugin 0 = %+v, want %+v", *r.Plugins[0], want)
	}
	b := r.Plugins[1]
	if b.Name != "beta" || b.Dir != "beta" || len(b.Skills) != 0 ||
		!reflect.DeepEqual(b.Agents, []Item{{Name: "x", Path: "beta/agents/x.md"}}) {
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
		{`"./x/../y"`, Source{"./x/../y", ""}},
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

func TestLoadReadsSourcesUnderPluginRoot(t *testing.T) {
	tests := []struct {
		root, in string
		want     Source
	}{
		{"./plugins", `"x"`, Source{"x", "plugins/x"}},
		{"plugins", `"x/y"`, Source{"x/y", "plugins/x/y"}},
		{"./plugins", `"./x"`, Source{"./x", "x"}},
		{"./plugins", `"../x"`, Source{"../x", ""}},
		{"./plugins", `"../../x"`, Source{"../../x", ""}},
		{"./plugins", `"/x"`, Source{"/x", ""}},
		{"/abs", `"x"`, Source{"x", ""}},
		{"..", `"x"`, Source{"x", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.root+" "+tt.in, func(t *testing.T) {
			r := load(t, map[string]string{MarketplacePath: `{"metadata": {"pluginRoot": "` + tt.root + `"}, "plugins": [{"name": "p", "source": ` + tt.in + `}]}`})
			if r.Marketplace.PluginRoot != tt.root {
				t.Errorf("PluginRoot = %q, want %q", r.Marketplace.PluginRoot, tt.root)
			}
			if got := r.Marketplace.Entries[0].Source; got != tt.want {
				t.Errorf("Source = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadPluginRootLintsClean(t *testing.T) {
	r := load(t, map[string]string{
		MarketplacePath: "{\n  \"metadata\": {\"pluginRoot\": \"./plugins\"},\n  \"plugins\": [\n    " +
			entry("alpha", "alpha") + "\n  ]\n}\n",
		"plugins/alpha/" + ManifestPath:     `{"name": "alpha"}`,
		"plugins/alpha/skills/one/SKILL.md": "x",
	})
	if len(r.Plugins) != 1 || r.Plugins[0].Dir != "plugins/alpha" || r.Plugin("alpha").Skill("one") == nil {
		t.Errorf("plugins = %+v", r.Plugins)
	}
	if got := places(Lint(Input{Repo: r})); got != nil {
		t.Errorf("places = %v, want none", got)
	}
}

// Keys match only in their exact case, as they do to Claude Code, and the
// last of two equal keys counts.
func TestLoadMatchesKeysExactly(t *testing.T) {
	r := load(t, map[string]string{
		MarketplacePath:     "{\n  \"plugins\": [\n    {\"name\": \"a\", \"source\": \"./a\"}\n  ],\n  \"Plugins\": [{\"Name\": \"b\", \"Source\": \"./b\"}]\n}\n",
		"a/" + ManifestPath: `{"name": "a", "NAME": "x"}`,
	})
	es := r.Marketplace.Entries
	if len(es) != 1 || es[0].Name != "a" || es[0].Source.Dir != "a" || es[0].Line != 3 {
		t.Fatalf("entries = %+v, want a at line 3", es)
	}
	if es[0].Manifest == nil || es[0].Manifest.Name != "a" {
		t.Errorf("manifest = %+v, want named a", es[0].Manifest)
	}
	if got := places(Lint(Input{Repo: r})); got != nil {
		t.Errorf("places = %v, want none", got)
	}

	r = load(t, map[string]string{
		MarketplacePath:     `{"plugins": [{"name": "a", "source": "./a"}], "plugins": null}`,
		"a/" + ManifestPath: `{"name": "a"}`,
	})
	if len(r.Marketplace.Entries) != 0 {
		t.Errorf("a later null plugins: entries = %+v, want none", r.Marketplace.Entries)
	}

	r = load(t, map[string]string{
		MarketplacePath: "{\"plugins\": null,\n\"plugins\": [\n{\"name\": \"a\", \"name\": \"b\"}]}",
	})
	if es := r.Marketplace.Entries; len(es) != 1 || es[0].Name != "b" || es[0].Line != 3 {
		t.Errorf("later keys: entries = %+v, want b at line 3", es)
	}
}

// foldFS is a file system that, like macOS's by default, finds a name in any
// case.
type foldFS struct{ m fstest.MapFS }

func (f foldFS) Open(name string) (fs.File, error) {
	if file, err := f.m.Open(name); err == nil {
		return file, nil
	}
	want := strings.Split(name, "/")
	for k := range f.m {
		got := strings.Split(k, "/")
		if name != "." && len(got) >= len(want) && strings.EqualFold(strings.Join(got[:len(want)], "/"), name) {
			return f.m.Open(strings.Join(got[:len(want)], "/"))
		}
	}
	return f.m.Open(name)
}

// A source or a folder in another case than the repo's reads the same on a
// file system that ignores case as on one that doesn't.
func TestLoadMatchesNamesExactly(t *testing.T) {
	files := map[string]string{
		MarketplacePath:                   marketplace(entry("alpha", "./Alpha"), entry("beta", "./beta"), entry("gamma", "./gamma"), entry("delta", "./delta")),
		"alpha/" + ManifestPath:           `{"name": "alpha"}`,
		"beta/.Claude-Plugin/plugin.json": `{"name": "beta"}`,
		"gamma/" + ManifestPath:           `{"name": "gamma"}`,
		"gamma/Skills/s/SKILL.md":         "x",
		"gamma/agents/g.md":               "x",
		"delta/" + ManifestPath:           `{"name": "delta"}`,
		"delta/skills/t/skill.md":         "x",
		"delta/skills/u/SKILL.md":         "x",
	}
	for name, fsys := range map[string]fs.FS{"exact": tree(files), "folding": foldFS{tree(files)}} {
		t.Run(name, func(t *testing.T) {
			r, err := Load(fsys)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(r.Folders, []string{"alpha", "delta", "gamma"}) {
				t.Errorf("Folders = %q", r.Folders)
			}
			if len(r.Plugins) != 2 || r.Plugins[0].Name != "gamma" || r.Plugins[1].Name != "delta" {
				t.Fatalf("plugins = %+v, want gamma and delta", r.Plugins)
			}
			if g := r.Plugins[0]; len(g.Skills) != 0 || !reflect.DeepEqual(g.Agents, []Item{{Name: "g", Path: "gamma/agents/g.md"}}) {
				t.Errorf("gamma = %+v, want agent g alone", *g)
			}
			if d := r.Plugins[1]; !reflect.DeepEqual(d.Skills, []Item{{Name: "u", Path: "delta/skills/u/SKILL.md"}}) {
				t.Errorf("delta = %+v, want skill u alone", *d)
			}
			want := []string{
				MarketplacePath + ":3 not-a-plugin-folder",
				MarketplacePath + ":4 not-a-plugin-folder",
				"alpha/" + ManifestPath + ":1 unlisted-plugin",
			}
			if got := places(Lint(Input{Repo: r})); !reflect.DeepEqual(got, want) {
				t.Errorf("places = %v, want %v", got, want)
			}
		})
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
	for _, text := range []string{
		"[]",
		`{"plugins": 5}`,
		`{"plugins": [5]}`,
		`{"plugins": [{"name": 5}]}`,
		`{"metadata": {"pluginRoot": 5}, "plugins": []}`,
	} {
		if _, err := Load(tree(map[string]string{MarketplacePath: text})); err == nil {
			t.Errorf("%s: want an error", text)
		}
	}
	_, err = Load(tree(map[string]string{
		MarketplacePath:                marketplace(entry("p", "./p")),
		"p/.claude-plugin/plugin.json": "{",
	}))
	if err == nil || !strings.Contains(err.Error(), "p/.claude-plugin/plugin.json") {
		t.Errorf("bad plugin.json: err = %v", err)
	}
}

// symlinked is a TempDir holding files, with each link in links made to
// point at its target, and an os.DirFS over it.
func symlinked(t *testing.T, files, links map[string]string) fs.FS {
	t.Helper()
	root := t.TempDir()
	writeLinked(t, root, files, links)
	return os.DirFS(root)
}

// writeLinked writes files under root, and makes each link in links point at
// its target, written as given: relative to the link's folder, or absolute.
func writeLinked(t *testing.T, root string, files, links map[string]string) {
	t.Helper()
	for p, data := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for p, target := range links {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.FromSlash(target), full); err != nil {
			t.Skipf("can't make symlinks here: %v", err)
		}
	}
}

// A link Stat can't follow for a reason other than leading nowhere, such as
// a folder that can't be searched, is an error, not nothing there.
func TestLoadReportsALinkIntoAnUnsearchableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can search any folder")
	}
	root := t.TempDir()
	writeLinked(t, root, map[string]string{
		MarketplacePath:                 marketplace(entry("alpha", "./plugins/alpha")),
		"plugins/alpha/" + ManifestPath: `{"name": "alpha"}`,
		".locked/inner/extra/SKILL.md":  "x",
	}, map[string]string{"plugins/alpha/skills/extra": "../../../.locked/inner/extra"})
	locked := filepath.Join(root, ".locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	_, err := Load(os.DirFS(root))
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("err = %v, want one mentioning permission denied", err)
	}
}

// Claude Code installs a plugin folder, and a skills folder, that is reached
// through a symlink inside the repo.
func TestLoadFollowsSymlinks(t *testing.T) {
	fsys := symlinked(t, map[string]string{
		MarketplacePath:                marketplace(entry("alpha", "./plugins/alpha"), entry("a", "./a")),
		"real/alpha/" + ManifestPath:   `{"name": "alpha"}`,
		"real/alpha/skills/k/SKILL.md": "x",
		"a/" + ManifestPath:            `{"name": "a"}`,
		"shared/s1/SKILL.md":           "x",
		"shared/notes/README.md":       "x",
		"shared/helper.md":             "x",
	}, map[string]string{
		"plugins":                     "real",
		"a/skills":                    "../shared",
		"real/alpha/skills/loop":      "loop",
		"real/alpha/agents/loop.md":   "loop.md",
		"real/alpha/agents/gone.md":   "nowhere.md",
		"real/alpha/agents/notdir.md": "../../../shared/helper.md/x.md",
		"real/alpha/skills/notdir":    "../../../shared/helper.md/x",
		"docs/x/.claude-plugin":       ".claude-plugin",
	})
	r, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Plugins) != 2 {
		t.Fatalf("got %d plugins, want 2", len(r.Plugins))
	}
	if a := r.Plugin("alpha"); len(a.Skills) != 1 || a.Skill("k") == nil || len(a.Agents) != 0 {
		t.Errorf("alpha = %+v, want its skill k alone and no agents", a)
	}
	if got := r.Plugin("a").Skills; !reflect.DeepEqual(got, []Item{{Name: "s1", Path: "a/skills/s1/SKILL.md"}}) {
		t.Errorf("a's skills = %v, want s1", got)
	}
	if got := r.Marketplace.Entries[0].Folder; got != "real/alpha" {
		t.Errorf("Folder = %q, want real/alpha", got)
	}
	if got := places(Lint(Input{Repo: r})); got != nil {
		t.Errorf("places = %v, want none", got)
	}
}

// An entry reached through a link that is absolute, or that leaves the repo,
// names no folder, even when the link leads to a plugin: the entry is
// reported as not-a-plugin-folder, and a plugin folder in the repo that it
// would reach is unlisted.
func TestLoadDoesNotFollowLinksOutOfTheRepo(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	writeLinked(t, root, map[string]string{
		"repo/" + MarketplacePath:         marketplace(entry("alpha", "./plugins/alpha"), entry("beta", "./out/beta")),
		"repo/real/alpha/" + ManifestPath: `{"name": "alpha"}`,
		"outside/beta/" + ManifestPath:    `{"name": "beta"}`,
		"outside/beta/skills/k/SKILL.md":  "x",
	}, map[string]string{
		"repo/plugins": filepath.Join(repo, "real"),
		"repo/out":     "../outside",
	})
	r, err := Load(os.DirFS(repo))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Plugins) != 0 {
		t.Errorf("Plugins = %+v, want none", r.Plugins)
	}
	for _, e := range r.Marketplace.Entries {
		if e.Folder != "" || e.Manifest != nil {
			t.Errorf("entry %s: Folder = %q, Manifest = %+v; want none", e.Name, e.Folder, e.Manifest)
		}
	}
	want := []string{
		MarketplacePath + ":3 not-a-plugin-folder",
		MarketplacePath + ":4 not-a-plugin-folder",
		"real/alpha/" + ManifestPath + ":1 unlisted-plugin",
	}
	if got := places(Lint(Input{Repo: r})); !slices.Equal(got, want) {
		t.Errorf("places = %v, want %v", got, want)
	}
}

// deniedFS is a file system whose folder denied can't be read.
type deniedFS struct {
	fstest.MapFS
	denied string
}

func (d deniedFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == d.denied {
		return nil, fs.ErrPermission
	}
	return d.MapFS.ReadDir(name)
}

// A folder that can't be read is an error, not a plugin folder that isn't one.
func TestLoadReportsAnUnreadableFolder(t *testing.T) {
	fsys := deniedFS{tree(map[string]string{
		MarketplacePath:     marketplace(entry("a", "./a")),
		"a/" + ManifestPath: `{"name": "a"}`,
	}), "a/.claude-plugin"}
	_, err := Load(fsys)
	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), "a/.claude-plugin") {
		t.Errorf("Load error = %v, want a permission error naming a/.claude-plugin", err)
	}
}

// ---- resolveLinks ----

// A path with no link is itself; a link out of the repo, an absolute one and
// a loop aren't followed.
func TestResolveLinks(t *testing.T) {
	fsys := symlinked(t, map[string]string{"real/x/f": "x"}, map[string]string{
		"l":         "real",
		"chain":     "l",
		"out":       "../elsewhere",
		"abs":       "/",
		"loop":      "loop",
		"real/self": "../l/x",
	})
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"real/x", "real/x", true},
		{"l/x", "real/x", true},
		{"chain/x", "real/x", true},
		{"real/self", "real/x", true},
		{"missing/x", "missing/x", true},
		{"out/x", "", false},
		{"abs/x", "", false},
		{"loop/x", "", false},
	}
	for _, tt := range tests {
		if got, ok := resolveLinks(fsys, tt.in); got != tt.want || ok != tt.ok {
			t.Errorf("resolveLinks(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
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
