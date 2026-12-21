package main

import (
	"os"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/andycondon/loremason/packs/foreman/toolset/shell"
)

// foremanCmds are foreman's commands, issue-body, hollow, toolset,
// install-toolsets and time-limit, compiled into mason and wired here with
// what they take from it.
var foremanCmds = foreman.Commands(foreman.Mason{
	Open:  open,
	Types: types,
	Today: today,
	// The closure is load-bearing: foremanCmds is built at package load, so
	// only a late read of commitOf reaches a test's stub.
	Commit: func(root, rel string) string { return commitOf(root, rel) },
	Sync: func(env *cli.Env, w *workspace.Workspace) (*pinning.AckConflictError, error) {
		sr, err := syncWorkspace(env, w, syncOpts{})
		return sr.Conflicts, err
	},
	Toolsets:  toolset.Shipped,
	Installer: toolsetInstaller,
	Runner:    commandRunner,
})

// toolsetInstaller installs a toolset by running its install command in root,
// with this process's environment and the command's output going to env's.
func toolsetInstaller(env *cli.Env, root string) toolset.Installer {
	return shell.Installer{Dir: root, Env: os.Environ(), Stdout: env.Stdout, Stderr: env.Stderr}
}

// commandRunner runs a command in dir, with this process's environment and the
// command's output going to env's.
func commandRunner(env *cli.Env, dir string) toolset.Runner {
	return shell.Runner{Dir: dir, Stdout: env.Stdout, Stderr: env.Stderr}
}
