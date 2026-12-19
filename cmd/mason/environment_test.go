package main

import (
	"strings"
	"testing"
)

func TestSessionFromEnv(t *testing.T) {
	for name, c := range map[string]struct {
		session, claude, actor string
		key                    string // "" means no session
		err                    string // what the error names; "" means none
	}{
		"neither":                     {},
		"blank":                       {session: " \t", claude: "  "},
		"only Claude Code":            {claude: "claude-1", key: "claude-1"},
		"only LOREMASON_SESSION":      {session: "mine", key: "mine"},
		"LOREMASON_SESSION wins":      {session: "mine", claude: "claude-1", key: "mine"},
		"blank LOREMASON_SESSION":     {session: " ", claude: "claude-2", key: "claude-2"},
		"the key is trimmed":          {session: "  abc  ", key: "abc"},
		"an actor alias":              {session: "k", actor: "andy", key: "k"},
		"multi-line session":          {session: "a\nb", err: sessionEnv},
		"multi-line Claude Code":      {claude: "a\rb", err: claudeSessionEnv},
		"multi-line wins by name":     {session: "a\nb", claude: "fine", err: sessionEnv},
		"actor is not a reference":    {session: "k", actor: "a], status: x", err: actorEnv},
		"actor with spaces":           {session: "k", actor: "Andy Condon", err: actorEnv},
		"a bad actor with no session": {actor: "Andy Condon"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(sessionEnv, c.session)
			t.Setenv(claudeSessionEnv, c.claude)
			t.Setenv(actorEnv, c.actor)
			sess, err := sessionFromEnv()
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Errorf("got %v, want an error naming %s", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if (sess == nil) != (c.key == "") || sess != nil && sess.Key != c.key {
				t.Errorf("got %+v, want key %q", sess, c.key)
			}
		})
	}
}

func TestSessionAndActor(t *testing.T) {
	for name, c := range map[string]struct {
		session, claude, actor string
		key, gotActor          string // what sessionAndActor returns
		err                    string // what the error names; "" means none
	}{
		"neither":                     {},
		"blank":                       {session: " \t", claude: "  "},
		"only Claude Code":            {claude: "claude-1", key: "claude-1"},
		"only LOREMASON_SESSION":      {session: "mine", key: "mine"},
		"LOREMASON_SESSION wins":      {session: "mine", claude: "claude-1", key: "mine"},
		"blank LOREMASON_SESSION":     {session: " ", claude: "claude-2", key: "claude-2"},
		"the key is trimmed":          {session: "  abc  ", key: "abc"},
		"an actor alias":              {session: "k", actor: "andy", key: "k", gotActor: "andy"},
		"an actor reference":          {session: "k", actor: "who_a1a1a1", key: "k", gotActor: "who_a1a1a1"},
		"multi-line session":          {session: "a\nb", key: "a\nb", err: sessionEnv},
		"multi-line Claude Code":      {claude: "a\rb", key: "a\rb", err: claudeSessionEnv},
		"multi-line wins by name":     {session: "a\nb", claude: "fine", key: "a\nb", err: sessionEnv},
		"actor is not a reference":    {session: "k", actor: "a], status: x", key: "k", gotActor: "a], status: x", err: actorEnv},
		"actor with spaces":           {session: "k", actor: "Andy Condon", key: "k", gotActor: "Andy Condon", err: actorEnv},
		"a bad actor with no session": {actor: "Andy Condon", gotActor: "Andy Condon", err: actorEnv},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(sessionEnv, c.session)
			t.Setenv(claudeSessionEnv, c.claude)
			t.Setenv(actorEnv, c.actor)
			key, actor, err := sessionAndActor()
			if key != c.key || actor != c.gotActor {
				t.Errorf("got key %q and actor %q, want %q and %q", key, actor, c.key, c.gotActor)
			}
			if c.err == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("got %v, want an error naming %s", err, c.err)
			}
		})
	}
}
