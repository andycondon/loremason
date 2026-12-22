// Package foreman holds foreman's commands, issue-body, hollow, toolset,
// install-toolsets, time-limit and run, which mason runs. Foreman is the pack
// mason compiles in: its tracker, toolset and build run code is in the folders
// below this one, and only cmd/mason wires it in. The commands take what they need from mason through Mason, so this package imports no
// command. Departs from the testing method's "fakes only a port" rule: Mason's
// funcs stand in for code in cmd/ that a pack may not import, and tests stub
// them.
package foreman

import (
	"io"
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// Mason is what foreman's commands take from mason, which wires them in.
type Mason struct {
	// Open finds the workspace, as each of mason's commands does.
	Open func(env *cli.Env) (*workspace.Workspace, error)
	// Types is the registry mason checks records with.
	Types func() *registry.Registry
	// Today is today's date, as revisions record it.
	Today func() string
	// Commit returns the commit that holds a file exactly as it is now, or
	// "" when none does, as revisions record it.
	Commit func(root, rel string) string
	// Sync pins links and regenerates the pages, as mason sync does, after a
	// command's own write. Conflicts, when not nil, are artifacts it left
	// alone; the caller says so.
	Sync func(env *cli.Env, w *workspace.Workspace) (conflicts *pinning.AckConflictError, err error)
	// Toolsets is the toolsets foreman ships.
	Toolsets func() (toolset.Catalogue, error)
	// Installer is what installs a toolset, running its install command in
	// root.
	Installer func(env *cli.Env, root string) toolset.Installer
	// Runner is what runs a command under a time limit, in dir; an empty dir
	// is the current folder.
	Runner func(env *cli.Env, dir string) toolset.Runner
	// Now is the time, as a build run is named by it.
	Now func() time.Time
	// Stdin is what a command reads its input from.
	Stdin func() io.Reader
	// MainCheckout returns the folder in the repository's main checkout that
	// corresponds to root, and false where git gives none.
	MainCheckout func(root string) (string, bool)
	// Git is what a build run asks of git.
	Git buildrun.Git
	// Shell is what runs a build run's checks and keeps their output.
	Shell buildrun.Shell
}

// Commands returns foreman's commands, in the order mason lists them:
// issue-body, hollow, toolset, install-toolsets, time-limit, then run.
func Commands(m Mason) []*cli.Command {
	return []*cli.Command{issueBody(m), hollow(m), toolsetCmd(m), installToolsets(m), timeLimitCmd(m), runCmd(m)}
}
