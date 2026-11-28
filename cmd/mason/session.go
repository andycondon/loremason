package main

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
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
// type typ, making the activity if it isn't there yet. made is the
// activity's path when this call made it, so a command that then fails can
// remove it. initiative is the --initiative flag, or "" without one: it wins
// over the environment, and naming one on a type that isn't attached is a
// usage error. The ID is "" when the type isn't attached, no session is
// named, or the session has no initiative and no activity yet; in the last
// two cases, for an attached type, it notes that the record isn't attached.
//
// generated is true when the record already names what generated it, so
// there is nothing to note. hint finishes the note about a missing
// initiative, in the caller's terms: the flag or variable that would supply it.
func attachSession(env *cli.Env, w *workspace.Workspace, typ *registry.Type, initiative string, generated bool, hint string, now time.Time) (actv, made string, err error) {
	sess, err := session.FromEnv()
	if err != nil {
		return "", "", cli.Usagef("%v", err) // the environment is wrong, as a flag would be
	}
	if !attached[typ.Name] {
		if initiative != "" {
			return "", "", cli.Usagef("--initiative only applies to %s, not %s", strings.Join(slices.Sorted(maps.Keys(attached)), " or "), typ.Name)
		}
		return "", "", nil
	}
	if sess == nil {
		if initiative != "" {
			if err := session.CheckInitiative(w.Root, registry.Load(), initiative); err != nil {
				return "", "", cli.Usagef("%v", err)
			}
		}
		if !generated {
			fmt.Fprintf(env.Stderr, "note: this %s isn't attached to a session; set %s to attach records you write\n", typ.Name, session.EnvSession)
		}
		return "", "", nil
	}
	sess.Warn = env.Stderr
	if initiative != "" {
		sess.Initiative, sess.Flag = initiative, true
	}
	rel, err := sess.Ensure(w.Root, registry.Load(), now)
	var bad *session.InitiativeError
	if errors.Is(err, session.ErrNoInitiative) {
		if !generated {
			fmt.Fprintf(env.Stderr, "note: this %s isn't attached to a session activity, since no initiative is named; %s\n", typ.Name, hint)
		}
		return "", "", nil
	} else if errors.Is(err, session.ErrElsewhere) || (errors.As(err, &bad) && bad.Flag) {
		return "", "", cli.Usagef("%v", err)
	} else if err != nil {
		return "", "", err
	}
	if sess.Created {
		made = filepath.Join(w.Root, filepath.FromSlash(rel))
	}
	return sess.ActivityID(), made, nil
}
