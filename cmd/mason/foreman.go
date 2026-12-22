package main

import (
	"io"
	"os"
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/vcs"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman"
	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/buildrun/gitrepo"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/andycondon/loremason/packs/foreman/toolset/shell"
)

// stdin is where foreman's commands read their input; a test replaces it.
var stdin io.Reader = os.Stdin

// foremanCmds are foreman's commands, issue-body, hollow, toolset,
// install-toolsets, time-limit and run, compiled into mason.
var foremanCmds = foreman.Commands(foremanMason)

// foremanMason is what foreman's commands take from mason.
var foremanMason = foreman.Mason{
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
	Now:       time.Now,
	// A closure, like Commit's, so that a test's stub is read.
	Stdin:        func() io.Reader { return stdin },
	MainCheckout: vcs.MainCheckout,
	Git:          gitrepo.Repo{Env: os.Environ()},
	Shell:        checkShell,
}

// checkShell runs a build run's check in dir, with this process's environment
// less git's variables, so the check's git is the checkout's, and all it
// prints going to output.
func checkShell(dir buildrun.Path, output io.Writer) toolset.Runner {
	return shell.Runner{Dir: string(dir), Env: gitrepo.WithoutGitVars(os.Environ()), Stdout: output, Stderr: output}
}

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
