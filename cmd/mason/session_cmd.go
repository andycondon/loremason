package main

import (
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/session"
	"github.com/andycondon/loremason/internal/workspace"
)

// errSessionUnnamed is the usage error for a command that needs the session
// and finds none named.
var errSessionUnnamed = cli.Envf("the session isn't named; %s", session.HowToName)

// sessionFromEnv is session.FromEnv with its error made an environment error:
// exit 2 from every command, with no pointer to the command's help.
func sessionFromEnv() (*session.Session, error) {
	sess, err := session.FromEnv()
	if err != nil {
		return nil, cli.Envf("%v", err)
	}
	return sess, nil
}

// initiativeUsage makes the errors of naming an initiative usage errors: one
// that doesn't resolve, and one that disagrees with the session's activity.
// Other errors pass through.
func initiativeUsage(err error) error {
	var bad *session.InitiativeError
	switch {
	case errors.Is(err, session.ErrElsewhere) || errors.As(err, &bad):
		return cli.Usagef("%v", err)
	}
	return err
}

// sessionDefault returns the session the environment names, which is nil when
// none is, and its default initiative: the activity's. ok is false when there
// is none.
func sessionDefault(w *workspace.Workspace) (sess *session.Session, ini session.Initiative, ok bool, err error) {
	sess, err = sessionFromEnv()
	if err != nil {
		return nil, ini, false, err
	}
	ini, ok, err = sess.DefaultInitiative(w.Root, registry.Load())
	return sess, ini, ok, err
}

// initiativeHint says how to name an initiative, for the error or note of a
// command that has none. sess is the session the environment names, nil when
// none is. pass is how the command itself takes one, such as "pass --part-of
// <slug>", or "" when it takes none (recheck).
func initiativeHint(sess *session.Session, pass string) string {
	switch {
	case sess != nil && pass == "":
		return "run mason session <slug>"
	case sess != nil:
		return "run mason session <slug>, or " + pass
	case pass == "":
		return session.HowToName + ", then run mason session <slug>"
	}
	return pass
}

var sessionCmd = &cli.Command{
	Name:     "session",
	Summary:  "name the initiative this session works under, or show it",
	Args:     []string{"initiative"},
	Optional: true,
	Setup: func(*flag.FlagSet) cli.Action {
		return func(env *cli.Env, args []string) error {
			if len(args) > 0 && strings.TrimSpace(args[0]) == "" {
				return cli.Usagef("session needs an initiative: a slug, ID or alias, not an empty name")
			}
			w, err := open(env)
			if err != nil {
				return err
			}
			sess, err := sessionFromEnv()
			if err != nil {
				return err
			}
			if sess == nil {
				return errSessionUnnamed
			}
			if len(args) == 0 {
				ini, ok, err := sess.DefaultInitiative(w.Root, registry.Load())
				if err != nil {
					return err
				}
				if ok {
					fmt.Fprintln(env.Stdout, ini.Slug)
				}
				return nil
			}
			unlock, err := w.Lock()
			if err != nil {
				return err
			}
			defer unlock()
			if _, err := sess.Bind(w.Root, registry.Load(), w.Config.Allow, args[0], time.Now()); err != nil {
				return initiativeUsage(err)
			}
			ini, ok, err := sess.DefaultInitiative(w.Root, registry.Load())
			if err != nil {
				return err
			}
			if !ok { // the activity was just made or checked, so it names one
				return fmt.Errorf("the session's activity names no initiative")
			}
			fmt.Fprintln(env.Stdout, ini.Slug)
			return nil
		}
	},
}
