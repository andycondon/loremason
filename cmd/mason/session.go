package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/session"
	"github.com/andycondon/loremason/internal/workspace"
)

// attached are the types commands attach to the session's activity: the two
// with no other path back to their initiative.
var attached = map[string]bool{"finding": true, "evidence": true}

// attachSession returns the ID of the session's activity for a new record of
// type typ, making the activity if it isn't there yet. It returns "" when the
// type isn't attached, or no session is named; for an attached type it then
// notes that the record isn't attached.
func attachSession(env *cli.Env, w *workspace.Workspace, typ *registry.Type, now time.Time) (string, error) {
	sess, err := session.FromEnv()
	if err != nil {
		return "", cli.Usagef("%v", err) // the environment is wrong, as a flag would be
	}
	if !attached[typ.Name] {
		return "", nil
	}
	if sess == nil {
		fmt.Fprintf(env.Stderr, "note: this %s isn't attached to a session; set %s to attach records you write\n", typ.Name, session.EnvSession)
		return "", nil
	}
	sess.Warn = env.Stderr
	if _, err := sess.Ensure(w.Root, registry.Load(), now); errors.Is(err, session.ErrNoInitiative) {
		return "", cli.Usagef("%v", err)
	} else if err != nil {
		return "", err
	}
	return sess.ActivityID(), nil
}
