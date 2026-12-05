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
// remove it. initiative is the --initiative flag, or "" without one. Naming
// one on a type that isn't attached, or with no session, is a usage error. The ID is "" when the type isn't attached, no session is
// named, or the session has no initiative and no activity yet; in the last
// two cases, for an attached type, it notes that the record isn't attached.
//
// generated is true when the record already names what generated it, so
// there is nothing to note. hint finishes the note about a missing
// initiative, in the caller's terms.
func attachSession(env *cli.Env, w *workspace.Workspace, typ *registry.Type, initiative string, generated bool, hint string, now time.Time) (actv, made string, err error) {
	sess, err := sessionFromEnv()
	if err != nil {
		return "", "", err
	}
	if !attached[typ.Name] {
		if initiative != "" {
			return "", "", cli.Usagef("--initiative only applies to %s, not %s", strings.Join(slices.Sorted(maps.Keys(attached)), " or "), typ.Name)
		}
		return "", "", nil
	}
	if sess == nil {
		if initiative != "" {
			return "", "", cli.Usagef("--initiative needs a named session; %s", session.HowToName)
		}
		if !generated {
			fmt.Fprintf(env.Stderr, "note: this %s isn't attached to a session; %s to attach records you write\n", typ.Name, session.HowToName)
		}
		return "", "", nil
	}
	rel, err := sess.Ensure(w.Root, registry.Load(), w.Config.Allow, initiative, now)
	if errors.Is(err, session.ErrNoInitiative) {
		if !generated {
			fmt.Fprintf(env.Stderr, "note: this %s isn't attached to a session activity, since no initiative is named; %s\n", typ.Name, hint)
		}
		return "", "", nil
	} else if err != nil {
		return "", "", initiativeUsage(err)
	}
	if sess.Created {
		made = filepath.Join(w.Root, filepath.FromSlash(rel))
	}
	return sess.ActivityID(), made, nil
}
