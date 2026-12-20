package main

import (
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman"
)

// foremanCmds are foreman's commands, issue-body and hollow, compiled into
// mason and wired here with what they take from it.
var foremanCmds = foreman.Commands(foreman.Mason{
	Open:   open,
	Types:  types,
	Today:  today,
	// The closure is load-bearing: foremanCmds is built at package load, so
	// only a late read of commitOf reaches a test's stub.
	Commit: func(root, rel string) string { return commitOf(root, rel) },
	Sync: func(env *cli.Env, w *workspace.Workspace) (*pinning.AckConflictError, error) {
		sr, err := syncWorkspace(env, w, syncOpts{})
		return sr.Conflicts, err
	},
})
