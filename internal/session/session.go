// Package session knows which session a command runs in, and attaches what
// it writes to the session's activity.
package session

import (
	"errors"
	"fmt"
	"io"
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
	EnvSession    = "LOREMASON_SESSION"
	EnvInitiative = "LOREMASON_INITIATIVE"
	EnvActor      = "LOREMASON_ACTOR"
)

// ErrNoInitiative is returned by Ensure when the session's activity doesn't
// exist yet and no initiative says where to put it.
var ErrNoInitiative = errors.New("the session has no activity yet and no initiative says where to put it")

// Source says where an initiative reference came from.
type Source string

// The sources of an initiative reference.
const (
	FromEnvVar Source = EnvInitiative
	FromFlag   Source = "--initiative"
	FromArg    Source = "mason session argument"
)

// InitiativeError is returned when a reference to an initiative doesn't
// resolve. From is where the reference came from. Commands treat every one as
// a usage error, whether the mistake was typed or in the environment; they
// tell the two apart by From.
type InitiativeError struct {
	From Source
	Err  error
}

func (e *InitiativeError) Error() string { return string(e.From) + ": " + e.Err.Error() }
func (e *InitiativeError) Unwrap() error { return e.Err }

// CheckInitiative reports whether ref names an initiative in the workspace at
// root, for a flag when no session is there to resolve it.
func CheckInitiative(root string, reg *registry.Registry, ref string) error {
	x, err := index.Open(root, reg)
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

// envInitiative is what LOREMASON_INITIATIVE holds, trimmed like the session's
// key: blank means unset. It is the one place the variable is read.
func envInitiative() string { return strings.TrimSpace(os.Getenv(EnvInitiative)) }

// Session is the session a command runs in, as the environment names it.
type Session struct {
	Key string // whatever the harness calls the session
	// Initiative is what LOREMASON_INITIATIVE names (slug, ID or alias), or
	// "" when unset. It is the fallback until the activity has an initiative.
	Initiative string
	Actor      string // who the activity is associated with; "" when unset

	// Warn is where Ensure writes a note about what it ignored. Nil writes none.
	Warn io.Writer

	// Created is set by Ensure: true when this call wrote the activity's
	// file, false when it was already there.
	Created bool
}

// FromEnv returns the session the environment names, or nil when
// LOREMASON_SESSION is unset or blank. A key that spans lines, or an actor
// that isn't a reference, is an error, which callers treat as a usage error:
// either would be written into the activity's header and break the file.
func FromEnv() (*Session, error) {
	key := strings.TrimSpace(os.Getenv(EnvSession))
	if key == "" {
		return nil, nil
	}
	if strings.ContainsAny(key, "\r\n") {
		return nil, fmt.Errorf("%s must be one line", EnvSession)
	}
	actor := os.Getenv(EnvActor)
	if actor != "" {
		if _, err := graph.ParseRef(actor); err != nil {
			return nil, fmt.Errorf("%s: %w", EnvActor, err)
		}
	}
	return &Session{Key: key, Initiative: envInitiative(), Actor: actor}, nil
}

// ActivityID is the ID of the session's activity. It comes from the key
// alone, so the file's path is known without loading the graph.
func (s *Session) ActivityID() string { return id.Derive("actv", s.Key) }

// Ensure makes sure the session's activity exists, and returns its path
// relative to root. flag is the initiative a flag names, or "": it is
// refused when the activity belongs to another (ErrElsewhere), where the
// variable is only noted. With no flag the variable says where to put a new
// activity. Commands that start together all get one file: each tries to link
// its own copy into place, only the first succeeds, and the others use what
// is there. A file for another session under the same ID is an error, and so
// is an activity whose initiative is gone (ErrInitiativeGone).
func (s *Session) Ensure(root string, reg *registry.Registry, flag string, now time.Time) (string, error) {
	if flag != "" {
		return s.bind(root, reg, flag, FromFlag, now)
	}
	return s.bind(root, reg, s.Initiative, FromEnvVar, now)
}

// Bind makes the session's activity part of the initiative ref names, making
// the activity if it isn't there. It changes nothing when the activity
// already names that initiative, and is an error wrapping ErrElsewhere when it
// names another. It returns the activity's path relative to root.
func (s *Session) Bind(root string, reg *registry.Registry, ref string, now time.Time) (string, error) {
	return s.bind(root, reg, ref, FromArg, now)
}

// bind is Ensure and Bind: ref came from src, and is empty when nothing named
// one. Only the variable is ignored when the activity has its own initiative.
func (s *Session) bind(root string, reg *registry.Registry, ref string, src Source, now time.Time) (string, error) {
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
		return rel, s.compare(root, reg, ref, src, have)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if ref == "" {
		return "", ErrNoInitiative
	}
	x, err := index.Open(root, reg)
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
// one it wins: the variable is noted and ignored, even when it doesn't
// resolve, and anything typed on the command line is an error (ErrElsewhere,
// or the *InitiativeError when it doesn't resolve). It opens the index only
// when there is something to compare.
func (s *Session) compare(root string, reg *registry.Registry, ref string, src Source, have Initiative) error {
	if ref == "" || have.ID == "" {
		return nil
	}
	if src == FromEnvVar {
		return noteIgnored(root, reg, s.Warn, ref, have)
	}
	x, err := index.Open(root, reg)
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

// noteIgnored writes to w that the variable's value ref is ignored, when it
// names no initiative or one other than have, the initiative the session's
// activity already has. It is the one place that note is decided. A nil w
// writes none, and then the index isn't opened.
func noteIgnored(root string, reg *registry.Registry, w io.Writer, ref string, have Initiative) error {
	if w == nil || ref == "" {
		return nil
	}
	x, err := index.Open(root, reg)
	if err != nil {
		return err
	}
	defer x.Close()
	asked, err := x.ResolveInitiative(ref)
	switch {
	case err != nil:
		fmt.Fprintf(w, "note: this session's activity belongs to %s already, so %s=%s, which names no initiative, is ignored\n", have.Slug, EnvInitiative, ref)
	case asked.ID != have.ID:
		fmt.Fprintf(w, "note: this session's activity belongs to %s already, so %s=%s is ignored\n", have.Slug, EnvInitiative, ref)
	}
	return nil
}

// Origin says where a session's initiative was found.
type Origin string

// The places a session's initiative comes from.
const (
	InActivity Origin = "activity"
	InVariable Origin = EnvInitiative
)

// Initiative is the initiative a session works under by default.
type Initiative struct {
	ID   string
	Slug string // the ID when the record has no slug
	From Origin
}

// DefaultInitiative answers what the session's initiative is: the initiative
// of its activity if the activity has one, else the one LOREMASON_INITIATIVE
// names, else none (false). A nil Session has no activity, so only the
// variable counts; that is how the variable works with no session named.
//
// The activity is read at its derived path and its initiative at its own, so
// the index is not opened, which keeps it fast enough for the session-start
// hook. The variable's reference, which may be a slug or alias, needs the
// index: to resolve it when it is the answer, and, when warn isn't nil, to
// note that the activity overrides it. A variable that doesn't resolve is an
// *InitiativeError, but only when the activity has no initiative to take
// precedence over it. An activity whose initiative is gone is an error
// wrapping ErrInitiativeGone.
func (s *Session) DefaultInitiative(root string, reg *registry.Registry, warn io.Writer) (Initiative, bool, error) {
	var ref string
	if s == nil {
		ref = envInitiative()
	} else {
		ref = s.Initiative
		actv, err := reg.Find("activity")
		if err != nil {
			return Initiative{}, false, err
		}
		rid := s.ActivityID()
		rel := graph.RecordPath(actv, rid)
		partOf, err := s.check(filepath.Join(root, filepath.FromSlash(rel)), rid)
		switch {
		case err == nil && partOf != "":
			have, _, err := readInitiative(root, reg, rel, partOf)
			if err != nil {
				return Initiative{}, false, err
			}
			return have, true, noteIgnored(root, reg, warn, ref, have)
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return Initiative{}, false, err
		}
	}
	if ref == "" {
		return Initiative{}, false, nil
	}
	x, err := index.Open(root, reg)
	if err != nil {
		return Initiative{}, false, err
	}
	defer x.Close()
	ini, err := x.ResolveInitiative(ref)
	if err != nil {
		return Initiative{}, false, &InitiativeError{From: FromEnvVar, Err: err}
	}
	return Initiative{ID: ini.ID, Slug: slugOr(ini.Slug, ini.ID), From: InVariable}, true, nil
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
	return Initiative{ID: rid, Slug: slugOr(rec.Header.Text("slug"), rid), From: InActivity}, true, nil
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
