package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newWorkspace(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".loremason"), 0o755)
	os.MkdirAll(filepath.Join(root, "a", "b"), 0o755)
	os.WriteFile(filepath.Join(root, ".loremason", "config.yaml"), []byte(config), 0o644)
	return root
}

func TestFindWalksUp(t *testing.T) {
	root := newWorkspace(t, "version: 1.2.3\n")
	w, err := Find(filepath.Join(root, "a", "b"), "")
	if err != nil || w.Root != root || w.Config.Version != "1.2.3" {
		t.Fatalf("got %+v, %v", w, err)
	}
}

func TestOverrideWins(t *testing.T) {
	here, there := newWorkspace(t, "version: 1\n"), newWorkspace(t, "version: 2\n")
	w, err := Find(here, there)
	if err != nil || w.Root != there {
		t.Fatalf("got %+v, %v", w, err)
	}
}

func TestErrors(t *testing.T) {
	plain := t.TempDir()
	for name, c := range map[string]struct{ dir, override, want string }{
		"no workspace":    {plain, "", "no workspace here"},
		"bad override":    {newWorkspace(t, "version: 1\n"), plain, "which has no"},
		"unknown setting": {newWorkspace(t, "version: 1\nversoin: 2\n"), "", "versoin"},
		"empty config":    {newWorkspace(t, ""), "", "`version` is missing"},
	} {
		if _, err := Find(c.dir, c.override); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestNearest(t *testing.T) {
	root := newWorkspace(t, "version: 1\n")
	if got, err := Nearest(filepath.Join(root, "a", "b")); err != nil || got != root {
		t.Errorf("got %q, %v", got, err)
	}
	if got, err := Nearest(t.TempDir()); err != nil || got != "" {
		t.Errorf("plain folder: got %q, %v", got, err)
	}
	empty := newWorkspace(t, "")
	if got, err := Nearest(empty); err != nil || got != empty {
		t.Errorf("empty config: got %q, %v", got, err)
	}
	missing := newWorkspace(t, "")
	os.Remove(filepath.Join(missing, ".loremason", "config.yaml"))
	if got, err := Nearest(missing); err != nil || got != missing {
		t.Errorf("missing config: got %q, %v", got, err)
	}
}

func TestCreateMakesAFolderAWorkspace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "x", "y")
	made, err := Create(dir, "1.2.3", false)
	if err != nil {
		t.Fatal(err)
	}
	found, err := Find(dir, "")
	if err != nil || found.Root != dir || found.Config.Version != "1.2.3" {
		t.Fatalf("got %+v, %v", found, err)
	}
	if made.Root != dir || made.Config.Version != "1.2.3" {
		t.Errorf("returned %+v", made)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".loremason", "config.yaml"))
	if err != nil || string(data) != "version: 1.2.3\n" {
		t.Errorf("config %q, %v", data, err)
	}
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestCreateRefusesAWorkspace(t *testing.T) {
	root := newWorkspace(t, "version: 1\n")
	cfg := filepath.Join(root, ".loremason", "config.yaml")
	before, _ := os.ReadFile(cfg)
	rootNames, markerNames := names(t, root), names(t, filepath.Join(root, ".loremason"))
	for _, nested := range []bool{false, true} {
		_, err := Create(root, "2", nested)
		if !errors.Is(err, ErrExists) || !strings.Contains(err.Error(), root) {
			t.Errorf("nested=%v: got %v", nested, err)
		}
	}
	after, _ := os.ReadFile(cfg)
	if string(after) != string(before) ||
		strings.Join(names(t, root), ",") != strings.Join(rootNames, ",") ||
		strings.Join(names(t, filepath.Join(root, ".loremason")), ",") != strings.Join(markerNames, ",") {
		t.Error("a refused Create changed the workspace")
	}
}

func TestCreateRefusesANestedWorkspace(t *testing.T) {
	outer := newWorkspace(t, "version: 1\n")
	for _, inner := range []string{filepath.Join(outer, "a", "b"), filepath.Join(outer, "new")} {
		_, err := Create(inner, "1", false)
		if !errors.Is(err, ErrNested) || !strings.Contains(err.Error(), outer) {
			t.Errorf("%s: got %v", inner, err)
		}
		if _, err := os.Stat(filepath.Join(inner, ".loremason")); err == nil {
			t.Errorf("%s: marker was created", inner)
		}
	}
	if _, err := os.Stat(filepath.Join(outer, "new")); err == nil {
		t.Error("refused folder was created")
	}
	inner := filepath.Join(outer, "a", "b")
	if _, err := Create(inner, "1", true); err != nil {
		t.Fatal(err)
	}
	if w, err := Find(inner, ""); err != nil || w.Root != inner {
		t.Errorf("got %+v, %v", w, err)
	}
}

func TestCreateNestedMessage(t *testing.T) {
	outer := newWorkspace(t, "version: 1\n")
	_, err := Create(filepath.Join(outer, "new"), "1", false)
	if err == nil || !strings.Contains(err.Error(), "is inside the workspace "+outer) || strings.Contains(err.Error(), "inside another") {
		t.Errorf("got %v", err)
	}
}

func TestCreateRefusesWhatIsNotAFolder(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file")
	os.WriteFile(file, []byte("x"), 0o644)
	broken := filepath.Join(base, "broken")
	os.Symlink(filepath.Join(base, "nowhere"), broken)
	withFile := filepath.Join(base, "withfile")
	os.MkdirAll(withFile, 0o755)
	os.WriteFile(filepath.Join(withFile, ".loremason"), []byte("x"), 0o644)

	for _, c := range []struct{ dir, named string }{
		{file, file},
		{broken, broken},
		{withFile, filepath.Join(withFile, ".loremason")},
	} {
		_, err := Create(c.dir, "1", false)
		if !errors.Is(err, ErrNotFolder) || !strings.Contains(err.Error(), c.named) {
			t.Errorf("%s: got %v", c.dir, err)
		}
	}
	if data, _ := os.ReadFile(file); string(data) != "x" {
		t.Errorf("file changed to %q", data)
	}
	if _, err := os.Lstat(filepath.Join(base, "nowhere")); err == nil {
		t.Error("broken symlink target was created")
	}
	if got := strings.Join(names(t, withFile), ","); got != ".loremason" {
		t.Errorf("withfile holds %s", got)
	}
	if info, _ := os.Stat(filepath.Join(withFile, ".loremason")); info.IsDir() {
		t.Error(".loremason file was replaced")
	}
}

func TestCreateRefusesAnEmptyVersion(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "x")
	if _, err := Create(dir, "", false); err == nil || !strings.Contains(err.Error(), "no version given") {
		t.Errorf("got %v", err)
	}
	if _, err := os.Lstat(dir); err == nil {
		t.Error("something was written")
	}
}

func TestCreateExplainsABrokenMarker(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".loremason"), 0o755)
	_, err := Create(dir, "1", false)
	if !errors.Is(err, ErrExists) || !strings.Contains(err.Error(), "config.yaml is missing") {
		t.Errorf("got %v", err)
	}
	if got := strings.Join(names(t, filepath.Join(dir, ".loremason")), ","); got != "" {
		t.Errorf("marker holds %s", got)
	}
}

func TestCreateFollowsSymlinks(t *testing.T) {
	base := t.TempDir()
	outer := filepath.Join(base, "a")
	os.MkdirAll(filepath.Join(outer, ".loremason"), 0o755)
	os.WriteFile(filepath.Join(outer, ".loremason", "config.yaml"), []byte("version: 1\n"), 0o644)
	os.MkdirAll(filepath.Join(outer, "deep"), 0o755)
	os.MkdirAll(filepath.Join(base, "k"), 0o755)
	link := filepath.Join(base, "k", "ld")
	if err := os.Symlink(filepath.Join(outer, "deep"), link); err != nil {
		t.Fatal(err)
	}
	realOuter, err := filepath.EvalSymlinks(outer)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{link, filepath.Join(link, "new")} {
		_, err := Create(dir, "1", false)
		if !errors.Is(err, ErrNested) || !strings.Contains(err.Error(), realOuter) && !strings.Contains(err.Error(), outer) {
			t.Errorf("%s: got %v", dir, err)
		}
	}
	if got := strings.Join(names(t, filepath.Join(outer, "deep")), ","); got != "" {
		t.Errorf("deep holds %s", got)
	}
	if _, err := Create(link, "1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(outer, "deep", ".loremason", "config.yaml")); err != nil {
		t.Error(err)
	}
}

func TestLockWaitsForTheHolder(t *testing.T) {
	w, err := Find(newWorkspace(t, "version: 1\n"), "")
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := w.Lock()
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan func())
	go func() {
		u, err := w.Lock() // its own file descriptor, so it contends
		if err != nil {
			t.Error(err)
		}
		got <- u
	}()
	// The skill's exception to "No test sleeps to wait for an event": "a test
	// proving something blocks, which may wait briefly, with a comment saying
	// why". A blocked call sends no event, so only a short wait shows it held.
	select {
	case <-got:
		t.Fatal("a second Lock returned while the first was held")
	case <-time.After(200 * time.Millisecond):
	}
	unlock()
	unlock()  // harmless twice
	(<-got)() // a hang here is caught by go test -timeout
}

func TestLockOnAReadOnlyWorkspaceIsANoOp(t *testing.T) {
	root := newWorkspace(t, "version: 1\n")
	w, err := Find(root, "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".loremason")
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	unlock, err := w.Lock()
	if err != nil {
		t.Fatalf("got %v", err)
	}
	unlock()
	unlock()
}

// ---- a workspace further down ----

func TestCreateRefusesAFolderAroundAWorkspace(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "x", "y")
	os.MkdirAll(filepath.Join(in, ".loremason"), 0o755)
	before := names(t, dir)
	_, err := Create(dir, "1", false)
	if !errors.Is(err, ErrContains) || !strings.Contains(err.Error(), in) {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".loremason")); err == nil {
		t.Error("marker was created")
	}
	if strings.Join(names(t, dir), ",") != strings.Join(before, ",") {
		t.Error("a refused Create changed the folder")
	}
	if _, err := Create(dir, "1", true); err != nil {
		t.Fatal(err)
	}
}

func TestCreateIgnoresWorkspacesInGitAndNodeModules(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".git", "m", ".loremason"), 0o755)
	os.MkdirAll(filepath.Join(dir, "node_modules", "p", ".loremason"), 0o755)
	if _, err := Create(dir, "1", false); err != nil {
		t.Fatal(err)
	}
}

func TestCreateDoesNotFollowSymlinksToAWorkspace(t *testing.T) {
	elsewhere := newWorkspace(t, "version: 1\n")
	dir := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	if _, err := Create(dir, "1", false); err != nil {
		t.Fatal(err)
	}
}

func TestCreateLooksDownThroughASymlinkedFolder(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "real")
	os.MkdirAll(filepath.Join(target, "sub", ".loremason"), 0o755)
	os.WriteFile(filepath.Join(target, "sub", ".loremason", "config.yaml"), []byte("version: 1\n"), 0o644)
	link := filepath.Join(base, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(link, "1", false); !errors.Is(err, ErrContains) {
		t.Fatalf("got %v, want ErrContains", err)
	}
}

func TestAllowListIsRead(t *testing.T) {
	root := newWorkspace(t, "version: 1\nallow:\n  - \"*.comments.json\"\n")
	w, err := Find(root, "")
	if err != nil || len(w.Config.Allow) != 1 || !w.Config.Allow.Has("a.md.comments.json") {
		t.Fatalf("got %+v, %v", w, err)
	}
}

func TestUnusableAllowPatternsAreRefused(t *testing.T) {
	for _, p := range []string{"[", "*.md", "review/*"} {
		root := newWorkspace(t, "version: 1\nallow: [\""+p+"\"]\n")
		_, err := Find(root, "")
		if err == nil || !strings.Contains(err.Error(), "config.yaml") || !strings.Contains(err.Error(), `"`+p+`"`) {
			t.Errorf("pattern %q: got %v", p, err)
		}
	}
}

func TestIssuesSettingsAreRead(t *testing.T) {
	w, err := Find(newWorkspace(t, "version: 1\nissues:\n  expiry: 30m\n"), "")
	if err != nil || w.Config.Issues.ExpiryOrDefault() != 30*time.Minute || w.Config.Issues.FetchOff() {
		t.Fatalf("got %+v, %v", w, err)
	}
	w, err = Find(newWorkspace(t, "version: 1\n"), "")
	if err != nil || w.Config.Issues.ExpiryOrDefault() != DefaultExpiry || w.Config.Issues.FetchOff() {
		t.Fatalf("got %+v, %v", w, err)
	}
	w, err = Find(newWorkspace(t, "version: 1\nissues:\n  fetch: off\n"), "")
	if err != nil || !w.Config.Issues.FetchOff() {
		t.Fatalf("got %+v, %v", w, err)
	}
}

func TestUnusableIssuesSettingsAreRefused(t *testing.T) {
	for _, line := range []string{"expiry: soon", "expiry: 0s", "expiry: -1m", "fetch: maybe", "fetch: \"true\""} {
		_, err := Find(newWorkspace(t, "version: 1\nissues:\n  "+line+"\n"), "")
		if err == nil || !strings.Contains(err.Error(), "config.yaml") {
			t.Errorf("%s: got %v", line, err)
		}
	}
}

func TestParseFetch(t *testing.T) {
	for in, tc := range map[string]struct {
		off bool
		bad bool
	}{"": {}, "on": {}, "off": {off: true}, "OFF": {bad: true}, "no": {bad: true}} {
		off, err := ParseFetch(in)
		if off != tc.off || (err != nil) != tc.bad {
			t.Errorf("ParseFetch(%q) = %v, %v", in, off, err)
		}
	}
}

// ---- review and files ----

func TestReviewSettingIsRead(t *testing.T) {
	root := newWorkspace(t, "version: 1\nreview: bin/review\n")
	w, err := Find(root, "")
	if err != nil || w.Config.Review != "bin/review" {
		t.Fatalf("got %+v, %v", w, err)
	}
	if _, err := Find(newWorkspace(t, "version: 1\nreviw: bin/review\n"), ""); err == nil || !strings.Contains(err.Error(), "reviw") {
		t.Errorf("a misspelt setting: got %v, want an error naming it", err)
	}
}

func TestFileJoinsTheRootAndAForwardSlashPath(t *testing.T) {
	w := &Workspace{Root: filepath.Join("a", "b")}
	if got, want := w.File("graph/task/x.md"), filepath.Join("a", "b", "graph", "task", "x.md"); got != want {
		t.Errorf("File = %q, want %q", got, want)
	}
}

func TestReviewCommand(t *testing.T) {
	for name, tc := range map[string]struct{ root, review, want string }{
		"plain":           {"/work/ws", "bin/review", "cd /work/ws && bin/review task_a1"},
		"space":           {"/work/my ws", "bin/review", "cd '/work/my ws' && bin/review task_a1"},
		"percent":         {"/work/100%", "bin/review", "cd /work/100% && bin/review task_a1"},
		"space and quote": {"/work/it's ws", "bin/review", `cd '/work/it'\''s ws' && bin/review task_a1`},
		"dollar":          {"/work/$HOME", "bin/review", "cd '/work/$HOME' && bin/review task_a1"},
		"command words":   {"/w", " review --open ", "cd /w && review --open task_a1"},
	} {
		w := &Workspace{Root: tc.root, Config: Config{Review: tc.review}}
		if got, err := w.ReviewCommand("task_a1"); err != nil || got != tc.want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, tc.want)
		}
	}
}

func TestShellQuote(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"plain path":           {"/work/ws/board.kicad_sch", "/work/ws/board.kicad_sch"},
		"space":                {"my board", "'my board'"},
		"dollar":               {"rev$2", "'rev$2'"},
		"backtick":             {"a`b", "'a`b'"},
		"command substitution": {"$(id)", "'$(id)'"},
		"double quote":         {`a"b`, `'a"b'`},
		"single quote":         {"it's", `'it'\''s'`},
		"star":                 {"*.kicad_sch", "'*.kicad_sch'"},
		"empty":                {"", "''"},
	} {
		if got := ShellQuote(tc.in); got != tc.want {
			t.Errorf("%s: got %s, want %s", name, got, tc.want)
		}
	}
}

func TestReviewCommandNeedsTheSetting(t *testing.T) {
	for _, review := range []string{"", "  "} {
		w := &Workspace{Root: "/w", Config: Config{Review: review}}
		if _, err := w.ReviewCommand("task_a1"); !errors.Is(err, ErrNoReview) || !strings.Contains(err.Error(), "config.yaml") {
			t.Errorf("review %q: got %v, want ErrNoReview", review, err)
		}
	}
}

func TestOverrideRootIsAbsolute(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "ws")
	os.MkdirAll(filepath.Join(root, ".loremason"), 0o755)
	os.WriteFile(filepath.Join(root, ".loremason", "config.yaml"), []byte("version: 1\n"), 0o644)
	t.Chdir(parent)
	for _, override := range []string{"ws", "./ws", "./ws/../ws"} {
		w, err := Find(parent, override)
		if err != nil {
			t.Fatalf("%s: %v", override, err)
		}
		if !filepath.IsAbs(w.Root) || filepath.Base(w.Root) != "ws" || !filepath.IsAbs(w.File("graph/x.md")) {
			t.Errorf("%s: root %q, file %q, want absolute paths", override, w.Root, w.File("graph/x.md"))
		}
	}
}

func TestProductsSettingIsRead(t *testing.T) {
	root := newWorkspace(t, "version: 1\nproducts:\n  iot: ../iot\n  abs: /x/y\n")
	w, err := Find(root, "")
	if err != nil {
		t.Fatal(err)
	}
	got := w.Products("/base")
	if p := got["iot"]; p.Folder != "/iot" || p.Given != "../iot" {
		t.Errorf("iot = %+v", p)
	}
	if p := got["abs"]; p.Folder != "/x/y" || p.Given != "/x/y" {
		t.Errorf("abs = %+v", p)
	}
}

func TestUnusableProductsSettingsAreRefused(t *testing.T) {
	for key, config := range map[string]string{
		"IoT":    "IoT: ../iot",
		"a_b":    "a_b: ../iot",
		"iot":    "iot: \"\"",
		"spaces": "iot: \" ../iot\"",
		"~":      "iot: ~/iot",
	} {
		if key == "~" || key == "spaces" {
			key = "iot"
		}
		root := newWorkspace(t, "version: 1\nproducts:\n  "+config+"\n")
		_, err := Find(root, "")
		if err == nil || !strings.Contains(err.Error(), "config.yaml") || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: got %v", config, err)
		}
	}
}

func TestAProductFolderWithSpacesAroundItIsRefused(t *testing.T) {
	root := newWorkspace(t, "version: 1\nproducts:\n  iot: \"../iot \"\n")
	_, err := Find(root, "")
	if err == nil || !strings.Contains(err.Error(), "products.iot has spaces around it; remove them") {
		t.Errorf("got %v", err)
	}
}

func TestLoadReadsEachProductsToolsets(t *testing.T) {
	root := newWorkspace(t, "version: 1\nproducts:\n  iot: ../iot\ntoolsets:\n  iot:\n    - toolset: go\n      paths: [server, cmd/tool]\n      commands:\n        test: make test\n      fixers:\n        - {name: tidy, run: make tidy}\n      skip: [mutate]\n      measure: go test -run Mutate ./...\n")
	w, err := Find(root, "")
	require.NoError(t, err)
	assert.Equal(t, []ToolsetUse{{
		Toolset:  "go",
		Paths:    []string{"server", "cmd/tool"},
		Commands: map[string]string{"test": "make test"},
		Fixers:   []FixerUse{{Name: "tidy", Run: "make tidy"}},
		Skip:     []string{"mutate"},
		Measure:  "go test -run Mutate ./...",
	}}, w.Config.Toolsets["iot"])

	t.Run("dot covers the whole checkout", func(t *testing.T) {
		_, err := Find(newWorkspace(t, "version: 1\nproducts:\n  iot: ../iot\ntoolsets:\n  iot:\n    - {toolset: go, paths: ['.']}\n"), "")
		require.NoError(t, err)
	})

	head := "version: 1\nproducts:\n  iot: ../iot\ntoolsets:\n  iot:\n"
	for name, c := range map[string]struct{ config, key string }{
		"product not under products": {"version: 1\nproducts:\n  iot: ../iot\ntoolsets:\n  web:\n    - {toolset: go, paths: ['.']}\n", "toolsets.web"},
		"empty toolset":              {head + "    - {toolset: '', paths: ['.']}\n", "toolsets.iot[0].toolset"},
		"toolset listed twice":       {head + "    - {toolset: go, paths: ['.']}\n    - {toolset: go, paths: [a]}\n", "toolsets.iot[1]"},
		"no paths":                   {head + "    - {toolset: go}\n", "toolsets.iot[0].paths"},
		"empty path":                 {head + "    - {toolset: go, paths: ['']}\n", "toolsets.iot[0].paths[0]"},
		"spaces around path":         {head + "    - {toolset: go, paths: [' server']}\n", "toolsets.iot[0].paths[0]"},
		"tilde path":                 {head + "    - {toolset: go, paths: ['~/x']}\n", "toolsets.iot[0].paths[0]"},
		"absolute path":              {head + "    - {toolset: go, paths: ['/abs']}\n", "toolsets.iot[0].paths[0]"},
		"leaves the checkout":        {head + "    - {toolset: go, paths: ['../x']}\n", "toolsets.iot[0].paths[0]"},
		"dotdot inside":              {head + "    - {toolset: go, paths: ['a/../b']}\n", "toolsets.iot[0].paths[0]"},
		"trailing slash":             {head + "    - {toolset: go, paths: ['server/']}\n", "toolsets.iot[0].paths[0]"},
		"leading dot slash":          {head + "    - {toolset: go, paths: ['./server']}\n", "toolsets.iot[0].paths[0]"},
		"empty command":              {head + "    - {toolset: go, paths: ['.'], commands: {test: ' '}}\n", "toolsets.iot[0].commands.test"},
		"blank toolset":              {head + "    - {toolset: '  ', paths: ['.']}\n", "toolsets.iot[0].toolset"},
		"fixer with blank run":       {head + "    - {toolset: go, paths: ['.'], fixers: [{name: lf, run: '  '}]}\n", "toolsets.iot[0].fixers[0]"},
		"spaced toolset":             {head + "    - {toolset: ' go', paths: ['.']}\n", "toolsets.iot[0].toolset"},
		"empty command key":          {head + "    - {toolset: go, paths: ['.'], commands: {'': x}}\n", "toolsets.iot[0].commands key"},
		"spaced command key":         {head + "    - {toolset: go, paths: ['.'], commands: {' test': x}}\n", "toolsets.iot[0].commands key"},
		"spaced fixer name":          {head + "    - {toolset: go, paths: ['.'], fixers: [{name: ' lf', run: x}]}\n", "toolsets.iot[0].fixers[0]"},
		"fixer with blank name":      {head + "    - {toolset: go, paths: ['.'], fixers: [{name: ' ', run: x}]}\n", "toolsets.iot[0].fixers[0]"},
		"fixer with empty name":      {head + "    - {toolset: go, paths: ['.'], fixers: [{name: '', run: x}]}\n", "toolsets.iot[0].fixers[0]"},
		"fixer with empty run":       {head + "    - {toolset: go, paths: ['.'], fixers: [{name: a, run: ''}]}\n", "toolsets.iot[0].fixers[0]"},
		"two fixers with one name":   {head + "    - {toolset: go, paths: ['.'], fixers: [{name: a, run: x}, {name: a, run: y}]}\n", "toolsets.iot[0].fixers[1]"},
		"blank skip":                 {head + "    - {toolset: go, paths: ['.'], skip: [' ']}\n", "toolsets.iot[0].skip[0]"},
		"blank measure":              {head + "    - {toolset: go, paths: ['.'], measure: '  '}\n", "toolsets.iot[0].measure"},
		"measure without ./...":      {head + "    - {toolset: go, paths: ['.'], measure: 'go test ./x'}\n", "toolsets.iot[0].measure"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Find(newWorkspace(t, c.config), "")
			require.Error(t, err)
			assert.Contains(t, err.Error(), "config.yaml")
			assert.Contains(t, err.Error(), c.key)
		})
	}
}

func TestConfigRefusesASecondMeasure(t *testing.T) {
	root := newWorkspace(t, "version: 1\nproducts:\n  iot: ../iot\ntoolsets:\n  iot:\n    - {toolset: go, paths: [a], measure: 'm ./...'}\n    - {toolset: other, paths: [b], measure: 'n ./...'}\n")
	_, err := Find(root, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "toolsets.iot[1].measure: iot lists a slow measurement already, at [0]; a product lists one")
}

func TestFindFromNamesTheSettingForABadOverride(t *testing.T) {
	plain := t.TempDir()
	_, err := FindFrom(newWorkspace(t, "version: 1\n"), "MY_SETTING", plain)
	var unmarked *NotMarkedError
	if !errors.As(err, &unmarked) || err.Error() != "MY_SETTING is "+plain+", which has no .loremason folder" {
		t.Errorf("got %v", err)
	}
	here := newWorkspace(t, "version: 1\n")
	if w, err := FindFrom(here, "MY_SETTING", ""); err != nil || w.Root != here {
		t.Errorf("no override: %v, %v", w, err)
	}
	if _, err := FindFrom(plain, "MY_SETTING", ""); err == nil || strings.Contains(err.Error(), "MY_SETTING") {
		t.Errorf("no workspace: got %v", err)
	}
}

func TestCheckVersionNamesTheProgram(t *testing.T) {
	w, err := Find(newWorkspace(t, "version: 1.2.3\n"), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.CheckVersion("sparky", "1.2.3"); err != nil {
		t.Errorf("same version: %v", err)
	}
	if err := w.CheckVersion("sparky", "9"); err == nil || err.Error() != "this is sparky 9, but the workspace uses 1.2.3" {
		t.Errorf("got %v", err)
	}
}
