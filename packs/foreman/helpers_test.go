package foreman

import (
	"bytes"
	"testing"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/workspace"
)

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
}

func newStub(t *testing.T, records map[string]string) *stubMason {
	t.Helper()
	return &stubMason{ws: testws.New(t, records)}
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
	}
}

// run runs foreman's commands as mason would, and returns the exit code and
// what was printed.
func (s *stubMason) run(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	app := &cli.App{Name: "mason", Commands: Commands(s.mason())}
	code = app.Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}
