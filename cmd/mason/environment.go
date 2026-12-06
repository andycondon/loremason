package main

import (
	"os"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/session"
)

// The environment variables mason reads. This file is the only place that
// names them, and cmd/mason the only place that reads the environment; the
// packages under internal/ take plain values.
const (
	// workspaceEnv points at a workspace explicitly.
	workspaceEnv = "LOREMASON_WORKSPACE"
	// sessionEnv names the session. It wins over claudeSessionEnv.
	sessionEnv = "LOREMASON_SESSION"
	// claudeSessionEnv is the session ID Claude Code sets in the commands,
	// hooks and servers it starts.
	claudeSessionEnv = "CLAUDE_CODE_SESSION_ID"
	actorEnv         = "LOREMASON_ACTOR"
	// fetchEnv turns issue fetching on or off for one run.
	fetchEnv = "LOREMASON_ISSUES_FETCH"
)

// sessionEnvVars are the variables that name the session or who ran it, for
// tests that must not see the caller's.
var sessionEnvVars = []string{sessionEnv, claudeSessionEnv, actorEnv}

// howToNameSession tells a user how to name a session. Inside Claude Code the
// session is named already, so it never says to set claudeSessionEnv.
const howToNameSession = "set " + sessionEnv + " (inside Claude Code, " + claudeSessionEnv + " names it)"

// sessionFromEnv returns the session the environment names, or nil when
// neither sessionEnv nor claudeSessionEnv is set to something. sessionEnv wins
// when it is set and not blank. A key or actor the session refuses is an
// environment error: exit 2 from every command, with no pointer to the
// command's help.
func sessionFromEnv() (*session.Session, error) {
	name, key := sessionEnv, os.Getenv(sessionEnv)
	if strings.TrimSpace(key) == "" {
		name, key = claudeSessionEnv, os.Getenv(claudeSessionEnv)
	}
	if strings.TrimSpace(key) == "" {
		return nil, nil
	}
	actor := os.Getenv(actorEnv)
	if _, err := session.New(key, ""); err != nil {
		return nil, cli.Envf("%s %v", name, err)
	}
	sess, err := session.New(key, actor)
	if err != nil {
		return nil, cli.Envf("%s: %v", actorEnv, err)
	}
	return sess, nil
}
