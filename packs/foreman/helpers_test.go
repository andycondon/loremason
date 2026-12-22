package foreman

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/andycondon/loremason/packs/foreman/toolset/toolsettest"
)

var update = flag.Bool("update", false, "rewrite testdata with what foreman's commands print")

// kitToolset is a toolset file with made-up commands, covering *.k files.
const kitToolset = `name: kit
files:
  - "*.k"
install: kit-install
gate:
  format: kit-format
  build: kit-build
  check: kit-check
  api: kit-api
  test: kit-test
fixers:
  - name: tidy
    run: kit-tidy
symbols: kit-symbols
lookup: kit-lookup
`

// kitCatalogue returns a catalogue holding the kit toolset, and the
// toolsets text names, each parsed from kitToolset with kit replaced by its
// name.
func kitCatalogue(t *testing.T, others ...string) toolset.Catalogue {
	t.Helper()
	all := []toolset.Toolset{}
	for _, n := range append([]string{"kit"}, others...) {
		ts, err := toolset.Parse([]byte(strings.ReplaceAll(kitToolset, "kit", n)))
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, ts)
	}
	c, err := toolset.NewCatalogue(all...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// checkGolden compares got with the golden file at path. With -update it
// writes the file first, so the comparison then passes and the run leaves the
// file as foreman printed it.
func checkGolden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs; run with -update to rewrite it\n--- got\n%s\n--- want\n%s", path, got, want)
	}
}

const readyTaskBody = "\n## Intent\n\nSay which file could not be read.\n\n## Value\n\nPeople find the file.\n\n## Scope\n\nValidate only.\n\n## Acceptance criteria\n\n```gherkin\nFeature: reporting\n  Scenario: an unreadable file\n    Given a file that cannot be read\n    When validate runs\n    Then it names the file\n```\n"

const readyTask = "---\nid: task_9w4hzd\ntitle: Report files\nstatus: accepted\nprogress: todo\ncreated: 2026-11-22\n---\n" + readyTaskBody

const issueArtifact = "---\nid: art_a1a1a1\ntitle: o/r#1\nkind: issue\nurl: https://github.com/o/r/issues/1\ncreated: 2026-11-22\n---\n"

// stubMason is a Mason over a test workspace, with Sync stubbed: it counts
// its calls and returns what the test sets.
type stubMason struct {
	ws        *testws.Workspace
	syncs     int
	conflicts *pinning.AckConflictError
	syncErr   error
	catalogue toolset.Catalogue
	installer *toolsettest.Installer
	runner    *toolsettest.Runner
}

func newStub(t *testing.T, records map[string]string) *stubMason {
	t.Helper()
	return &stubMason{ws: testws.New(t, records), installer: &toolsettest.Installer{}, runner: &toolsettest.Runner{}}
}

func (s *stubMason) mason() Mason {
	return Mason{
		Open:   func(*cli.Env) (*workspace.Workspace, error) { return workspace.Find(s.ws.Root, s.ws.Root) },
		Types:  func() *registry.Registry { return s.ws.Reg() },
		Today:  func() string { return "2026-12-01" },
		Commit: func(root, rel string) string { return "" },
		Sync: func(*cli.Env, *workspace.Workspace) (*pinning.AckConflictError, error) {
			s.syncs++
			return s.conflicts, s.syncErr
		},
		Toolsets:  func() (toolset.Catalogue, error) { return s.catalogue, nil },
		Installer: func(*cli.Env, string) toolset.Installer { return s.installer },
		Runner:    func(*cli.Env, string) toolset.Runner { return s.runner },
	}
}

// config writes the workspace's config.yaml: the current version, then yaml.
func (s *stubMason) config(t *testing.T, yaml string) {
	t.Helper()
	cfg := "version: " + testws.Version + "\n" + yaml
	if err := os.WriteFile(filepath.Join(s.ws.Root, ".loremason", "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
}

// run runs foreman's commands as mason would, and returns the exit code and
// what was printed.
func (s *stubMason) run(args ...string) (code int, stdout, stderr string) {
	return runWith(s.mason(), args...)
}

// runWith is run over a Mason a test has changed.
func runWith(m Mason, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	app := &cli.App{Name: "mason", Commands: Commands(m)}
	code = app.Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}
