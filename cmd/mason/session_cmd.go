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
var errSessionUnnamed = cli.Envf("the session isn't named; set %s", session.EnvSession)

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
// When the reference came from the variable the mistake is in the environment,
// not the command line. Other errors pass through.
func initiativeUsage(err error) error {
	var bad *session.InitiativeError
	switch {
	case errors.As(err, &bad) && bad.From == session.FromEnvVar:
		return cli.Envf("%v", err)
	case errors.Is(err, session.ErrElsewhere) || errors.As(err, &bad):
		return cli.Usagef("%v", err)
	}
	return err
}

// nameInitiativeHint finishes the advice on a session with no initiative: how
// to name one for it. sess is the session the environment names, or nil.
func nameInitiativeHint(sess *session.Session) string {
	if sess == nil {
		return fmt.Sprintf("set %s and run mason session <slug>, or set %s", session.EnvSession, session.EnvInitiative)
	}
	return "run mason session <slug>"
}

// sessionDefault returns the session the environment names, which is nil when
// none is, and its default initiative: the activity's, else the variable's.
// ok is false when there is none. The variable works with no session named.
func sessionDefault(env *cli.Env, w *workspace.Workspace) (sess *session.Session, ini session.Initiative, ok bool, err error) {
	sess, err = sessionFromEnv()
	if err != nil {
		return nil, ini, false, err
	}
	ini, ok, err = sess.DefaultInitiative(w.Root, registry.Load(), env.Stderr)
	return sess, ini, ok, initiativeUsage(err)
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
			if len(args) == 0 {
				_, ini, ok, err := sessionDefault(env, w)
				if err != nil {
					return err
				}
				if ok {
					fmt.Fprintf(env.Stdout, "%s  (%s)\n", ini.Slug, ini.From)
				}
				return nil
			}
			sess, err := sessionFromEnv()
			if err != nil {
				return err
			}
			if sess == nil {
				return errSessionUnnamed
			}
			unlock, err := w.Lock()
			if err != nil {
				return err
			}
			defer unlock()
			if _, err := sess.Bind(w.Root, registry.Load(), args[0], time.Now()); err != nil {
				return initiativeUsage(err)
			}
			ini, ok, err := sess.DefaultInitiative(w.Root, registry.Load(), nil)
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
