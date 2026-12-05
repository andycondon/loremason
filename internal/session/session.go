// Package session knows which session a command runs in, and attaches what
// it writes to the session's activity.
package session

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/id"
	"github.com/andycondon/loremason/internal/index"
	"github.com/andycondon/loremason/internal/publish"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/registry"
)

// The variables that name the session.
const (
	EnvSession = "LOREMASON_SESSION"
	// EnvClaudeSession is the session ID Claude Code sets in the commands,
	// hooks and servers it starts. EnvSession wins over it.
	EnvClaudeSession = "CLAUDE_CODE_SESSION_ID"
	EnvActor         = "LOREMASON_ACTOR"
)

// EnvVars are the variables that name the session or who ran it, for tests
// that must not see the caller's.
var EnvVars = []string{EnvSession, EnvClaudeSession, EnvActor}

// HowToName tells a user how to name a session. Inside Claude Code the session
// is named already, so it never says to set EnvClaudeSession.
const HowToName = "set " + EnvSession + " (inside Claude Code, " + EnvClaudeSession + " names it)"

// ErrNoInitiative is returned by Ensure when the session's activity doesn't
// exist yet and no initiative says where to put it.
var ErrNoInitiative = errors.New("the session has no activity yet and no initiative says where to put it")

// Source says where an initiative reference came from.
type Source string

// The sources of an initiative reference.
const (
	FromFlag Source = "--initiative"
	FromArg  Source = "mason session argument"
)

// InitiativeError is returned when a reference to an initiative doesn't
// resolve. From is where the reference came from. Commands treat every one as
// a usage error.
type InitiativeError struct {
	From Source
	Err  error
}

func (e *InitiativeError) Error() string { return string(e.From) + ": " + e.Err.Error() }
func (e *InitiativeError) Unwrap() error { return e.Err }

// CheckInitiative reports whether ref names an initiative in the workspace at
// root, for a flag when no session is there to resolve it.
func CheckInitiative(root string, reg *registry.Registry, allowed graph.Allowed, ref string) error {
	x, err := index.Open(root, reg, allowed)
	if err != nil {
		return err
	}
	defer x.Close()
	if _, err := x.ResolveInitiative(ref); err != nil {
		return &InitiativeError{From: FromFlag, Err: err}
	}
	return nil
}

// ErrElsewhere is returned by Ensure when the initiative was named by flag
// and the session's activity belongs to another one.
var ErrElsewhere = errors.New("the session's activity belongs to another initiative")

// elsewhereError is an ErrElsewhere that says which initiatives are in play.
type elsewhereError struct{ has, asked string }

func (e *elsewhereError) Error() string {
	return fmt.Sprintf("the session's activity belongs to %s, not %s", e.has, e.asked)
}
func (e *elsewhereError) Is(target error) bool { return target == ErrElsewhere }

// ErrInitiativeGone is returned when the session's activity is part of an
// initiative that no longer exists.
var ErrInitiativeGone = errors.New("the session's activity names an initiative that no longer exists")

// Session is the session a command runs in, as the environment names it.
type Session struct {
	Key   string // whatever the harness calls the session
	Actor string // who the activity is associated with; "" when unset

	// Created is set by Ensure: true when this call wrote the activity's
	// file, false when it was already there.
	Created bool
}

// FromEnv returns the session the environment names, or nil when both
// LOREMASON_SESSION and CLAUDE_CODE_SESSION_ID are unset or blank. A key that
// spans lines, or an actor that isn't a reference, is an error, which callers
// treat as an environment error (exit 2): either would be written into the activity's header and break the file.
func FromEnv() (*Session, error) {
	name, key := sessionKey()
	if key == "" {
		return nil, nil
	}
	if strings.ContainsAny(key, "\r\n") {
		return nil, fmt.Errorf("%s must be one line", name)
	}
	actor := os.Getenv(EnvActor)
	if actor != "" {
		if _, err := graph.ParseRef(actor); err != nil {
			return nil, fmt.Errorf("%s: %w", EnvActor, err)
		}
	}
	return &Session{Key: key, Actor: actor}, nil
}

// sessionKey reads the session's name, and the variable it came from.
// EnvSession comes first; when it is unset or blank, EnvClaudeSession is read.
func sessionKey() (string, string) {
	for _, name := range []string{EnvSession, EnvClaudeSession} {
		if key := strings.TrimSpace(os.Getenv(name)); key != "" {
			return name, key
		}
	}
	return "", ""
}

// ActivityID is the ID of the session's activity. It comes from the key
// alone, so the file's path is known without loading the graph.
func (s *Session) ActivityID() string { return id.Derive("actv", s.Key) }

// Ensure makes sure the session's activity exists, and returns its path
// relative to root. flag is the initiative a flag names, or "": it is refused
// when the activity belongs to another (ErrElsewhere). With no flag the
// activity's own initiative stands, and a new activity has nowhere to go
// (ErrNoInitiative). Commands that start together all get one file: each tries
// to link its own copy into place, only the first succeeds, and the others use
// what is there. A file for another session under the same ID is an error, and
// so is an activity whose initiative is gone (ErrInitiativeGone).
func (s *Session) Ensure(root string, reg *registry.Registry, allowed graph.Allowed, flag string, now time.Time) (string, error) {
	return s.bind(root, reg, allowed, flag, FromFlag, now)
}

// Bind makes the session's activity part of the initiative ref names, making
// the activity if it isn't there. It changes nothing when the activity
// already names that initiative, and is an error wrapping ErrElsewhere when it
// names another. It returns the activity's path relative to root.
func (s *Session) Bind(root string, reg *registry.Registry, allowed graph.Allowed, ref string, now time.Time) (string, error) {
	return s.bind(root, reg, allowed, ref, FromArg, now)
}

// bind is Ensure and Bind: ref came from src, and is empty when nothing named
// one.
func (s *Session) bind(root string, reg *registry.Registry, allowed graph.Allowed, ref string, src Source, now time.Time) (string, error) {
	typ, err := reg.Find("activity")
	if err != nil {
		return "", err
	}
	s.Created = false
	rid := s.ActivityID()
	rel := graph.RecordPath(typ, rid)
	p := filepath.Join(root, filepath.FromSlash(rel))

	partOf, err := s.check(p, rid)
	if err == nil {
		have, _, err := readInitiative(root, reg, rel, partOf)
		if err != nil {
			return "", err
		}
		return rel, s.compare(root, reg, allowed, ref, src, have)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if ref == "" {
		return "", ErrNoInitiative
	}
	x, err := index.Open(root, reg, allowed)
	if err != nil {
		return "", err
	}
	ini, err := x.ResolveInitiative(ref)
	x.Close()
	if err != nil {
		return "", &InitiativeError{From: src, Err: err}
	}
	if ini.Slug == "" {
		ini.Slug = ini.ID
	}

	err = publish.File(p, s.render(typ, rid, ini, now))
	s.Created = err == nil
	if errors.Is(err, fs.ErrExist) {
		_, err = s.check(p, rid) // another command got there first
		return rel, err
	}
	return rel, err
}

// compare handles a reference that may differ from the activity's initiative
// have (the zero Initiative when the activity has none). Once the activity has
// one, naming another is an error (ErrElsewhere, or the *InitiativeError when
// it doesn't resolve). It opens the index only when there is something to
// compare.
func (s *Session) compare(root string, reg *registry.Registry, allowed graph.Allowed, ref string, src Source, have Initiative) error {
	if ref == "" || have.ID == "" {
		return nil
	}
	x, err := index.Open(root, reg, allowed)
	if err != nil {
		return err
	}
	defer x.Close()
	asked, err := x.ResolveInitiative(ref)
	if err != nil {
		return &InitiativeError{From: src, Err: err}
	}
	if asked.ID != have.ID {
		return &elsewhereError{has: have.Slug, asked: ref}
	}
	return nil
}

// Initiative is the initiative a session works under by default.
type Initiative struct {
	ID   string
	Slug string // the ID when the record has no slug
}

// DefaultInitiative answers what the session's initiative is: the initiative
// of its activity if the activity has one, else none (false). A nil Session
// has none.
//
// The activity is read at its derived path and its initiative at its own, so
// the index is not opened, which keeps it fast enough for the session-start
// hook. An activity whose initiative is gone is an error wrapping
// ErrInitiativeGone.
func (s *Session) DefaultInitiative(root string, reg *registry.Registry) (Initiative, bool, error) {
	if s == nil {
		return Initiative{}, false, nil
	}
	actv, err := reg.Find("activity")
	if err != nil {
		return Initiative{}, false, err
	}
	rid := s.ActivityID()
	rel := graph.RecordPath(actv, rid)
	partOf, err := s.check(filepath.Join(root, filepath.FromSlash(rel)), rid)
	if errors.Is(err, fs.ErrNotExist) {
		return Initiative{}, false, nil
	} else if err != nil {
		return Initiative{}, false, err
	}
	return readInitiative(root, reg, rel, partOf)
}

// readInitiative reads the initiative record with the given ID, the one the
// activity at rel is part of, at its own path. It is the zero Initiative and
// false when rid is empty, the activity having none.
func readInitiative(root string, reg *registry.Registry, rel, rid string) (Initiative, bool, error) {
	if rid == "" {
		return Initiative{}, false, nil
	}
	typ, err := reg.Find("initiative")
	if err != nil {
		return Initiative{}, false, err
	}
	p := filepath.Join(root, filepath.FromSlash(graph.RecordPath(typ, rid)))
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return Initiative{}, false, fmt.Errorf("%w: %s is part of %s; delete %s to start the session over, or restore the initiative", ErrInitiativeGone, rel, rid, rel)
	} else if err != nil {
		return Initiative{}, false, err
	}
	rec, errs := record.Parse(data)
	if len(errs) > 0 {
		return Initiative{}, false, fmt.Errorf("%s: %v", p, errs[0])
	}
	return Initiative{ID: rid, Slug: slugOr(rec.Header.Text("slug"), rid)}, true, nil
}

func slugOr(slug, rid string) string {
	if slug == "" {
		return rid
	}
	return slug
}

// check reads the activity file at p and reports whether it is this
// session's, returning its part_of. A missing file gives an error that wraps
// fs.ErrNotExist.
func (s *Session) check(p, rid string) (string, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	rec, errs := record.Parse(data)
	if len(errs) > 0 {
		return "", fmt.Errorf("%s: %v", p, errs[0])
	}
	if got := rec.Header.Text("session"); got != s.Key {
		return "", fmt.Errorf("%s is the activity of session %q, not %q; two session keys share the ID %s", p, got, s.Key, rid)
	}
	partOf, err := partOfID(rec.Header)
	if err != nil {
		return "", fmt.Errorf("%s: %v", p, err)
	}
	return partOf, nil
}

// partOfID reads the activity's part_of as the graph loader reads a link: a
// reference, alone or in a list, perhaps as {to: ...}. A list of more than
// one is an error, since an activity is part of one initiative. It is "" when
// there is none.
func partOfID(h record.Map) (string, error) {
	v, _ := h.Get("part_of")
	items := v.Items()
	switch len(items) {
	case 0:
		return "", nil
	case 1:
	default:
		return "", fmt.Errorf("part_of names %d records; an activity is part of one initiative", len(items))
	}
	item := items[0]
	if m, ok := item.Map(); ok {
		item, _ = m.Get("to")
	}
	text, _ := item.Text()
	if text == "" {
		return "", nil
	}
	r, err := graph.ParseRef(text)
	if err != nil {
		return "", fmt.Errorf("part_of: %w", err)
	}
	return r.Name, nil
}

// render writes the activity: the activity template filled in by graph.Render.
// part_of is passed as a value, not a link, so it stays a single ID; the
// activity template must not name part_of.
func (s *Session) render(typ *registry.Type, rid string, ini index.Initiative, now time.Time) string {
	actors := []string{}
	if s.Actor != "" {
		actors = append(actors, s.Actor)
	}
	return graph.Render(typ, rid, fmt.Sprintf("Session %s (%s)", now.Format(time.DateOnly), ini.Slug), now, graph.CreateOptions{
		Links:  map[string][]string{"associated_with": actors},
		Values: map[string]record.Out{"part_of": record.Str(ini.ID), "session": record.Str(s.Key)},
	})
}
