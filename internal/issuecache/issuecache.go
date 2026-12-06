// Package issuecache keeps what this checkout has fetched about tracked
// issues: one JSON file per issue under .loremason/cache/issues/, named by
// the hash of the issue's address in the graph. The cache is ignored by git
// (index writes the ignore line). Only issues.Refresh writes it. Each write
// is one rename, so a reader sees whole entries only, and a file that won't
// read counts as never fetched. Read takes one Snapshot per command, and
// Observe is the one place a graph is told what the cache has seen.
package issuecache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/tracker"
)

// Version is the file format of a cache entry.
const Version = 1

// Result is what GitHub answered about an issue.
type Result string

const (
	// Found means the issue was fetched.
	Found Result = "found"
	// NotFound means GitHub said the issue isn't there.
	NotFound Result = "not_found"
)

// Entry is what the cache holds about one issue.
type Entry struct {
	URL          string // the address in the graph; the key
	CurrentURL   string // where the issue is now; differs after a transfer
	Result       Result
	CheckedAt    time.Time // when GitHub last answered about it; the expiry runs from here
	UpdatedAt    time.Time // GitHub's own updatedAt at the last fetch
	Title, Body  string    // the last content seen; kept through a NotFound
	State        tracker.State
	FP           fingerprint.FP // of Title and Body
	Acknowledged *Copy          // the copy whose FP the graph acknowledged, when this checkout saw it
}

// Current returns the entry's current content as a Copy; its FetchedAt is
// CheckedAt.
func (e Entry) Current() Copy {
	return Copy{FP: e.FP, Title: e.Title, Body: e.Body, FetchedAt: e.CheckedAt}
}

// CopyFor returns the copy whose fingerprint is fp: the current content when
// the entry is Found and its FP is fp, else the kept Acknowledged copy when
// its FP is fp, else nil. It is the one home of "which copy is the
// acknowledged one".
func (e Entry) CopyFor(fp fingerprint.FP) *Copy {
	if e.Result == Found && e.FP == fp {
		c := e.Current()
		return &c
	}
	if e.Acknowledged != nil && e.Acknowledged.FP == fp {
		c := *e.Acknowledged
		return &c
	}
	return nil
}

// Location says where the issue is now, given the address the graph holds
// for it, and where it moved from. An issue has moved only when the canonical
// form of the graph's address differs from CurrentURL's (compared without
// regard to case, as GitHub names are), so a trailing slash or a query on the
// graph's address is not a move. canonical turns an address into its
// canonical form, or returns it as it is when it isn't one. A NotFound entry,
// or one with no CurrentURL, hasn't moved.
func (e Entry) Location(graphURL string, canonical func(string) string) (url, movedFrom string) {
	if e.Result != Found || e.CurrentURL == "" {
		return graphURL, ""
	}
	if strings.EqualFold(canonical(graphURL), canonical(e.CurrentURL)) {
		return graphURL, ""
	}
	return e.CurrentURL, graphURL
}

// Copy is the content of an issue as it was when the graph acknowledged it.
type Copy struct {
	FP          fingerprint.FP
	Title, Body string
	FetchedAt   time.Time
}

type wireCopy struct {
	FP        string    `json:"fp"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	FetchedAt time.Time `json:"fetched_at"`
}

type wire struct {
	Version      int           `json:"version"`
	URL          string        `json:"url"`
	CurrentURL   string        `json:"current_url"`
	Result       Result        `json:"result"`
	CheckedAt    time.Time     `json:"checked_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
	Title        string        `json:"title"`
	Body         string        `json:"body"`
	State        tracker.State `json:"state"`
	FP           string        `json:"fp"`
	Acknowledged *wireCopy     `json:"acknowledged,omitempty"`
}

var nameRE = regexp.MustCompile(`^[0-9a-f]{64}\.json$`)

func dir(root string) string {
	return filepath.Join(root, ".loremason", "cache", "issues")
}

func name(url string) string {
	sum := sha256.Sum256([]byte(url))
	return hex.EncodeToString(sum[:]) + ".json"
}

func (e Entry) wire() wire {
	w := wire{
		Version: Version, URL: e.URL, CurrentURL: e.CurrentURL, Result: e.Result,
		CheckedAt: e.CheckedAt, UpdatedAt: e.UpdatedAt, Title: e.Title, Body: e.Body,
		State: e.State, FP: e.FP.String(),
	}
	if a := e.Acknowledged; a != nil {
		w.Acknowledged = &wireCopy{FP: a.FP.String(), Title: a.Title, Body: a.Body, FetchedAt: a.FetchedAt}
	}
	return w
}

// parseFP reads a fingerprint that may be empty, meaning none.
func parseFP(s string) (fingerprint.FP, bool) {
	if s == "" {
		return fingerprint.FP{}, true
	}
	fp, err := fingerprint.Parse(s)
	return fp, err == nil
}

func (w wire) entry() (Entry, bool) {
	fp, ok := parseFP(w.FP)
	if !ok {
		return Entry{}, false
	}
	e := Entry{
		URL: w.URL, CurrentURL: w.CurrentURL, Result: w.Result,
		CheckedAt: w.CheckedAt, UpdatedAt: w.UpdatedAt, Title: w.Title, Body: w.Body,
		State: w.State, FP: fp,
	}
	if a := w.Acknowledged; a != nil {
		afp, ok := parseFP(a.FP)
		if !ok {
			return Entry{}, false
		}
		e.Acknowledged = &Copy{FP: afp, Title: a.Title, Body: a.Body, FetchedAt: a.FetchedAt}
	}
	return e, true
}

// Write stores e under root, replacing the entry for the same URL. It writes
// a temporary file beside the target and renames it, so a reader sees an old
// entry or a new one, never half of one.
func Write(root string, e Entry) (err error) {
	d := dir(root)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(e.wire(), "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	n := name(e.URL)
	f, err := os.CreateTemp(d, "."+n+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(d, n))
}

// Snapshot is every entry the cache held when it was read.
type Snapshot struct {
	entries map[string]Entry
}

// Read reads every entry under root once. A missing cache is an empty
// Snapshot. A file that won't read or parse, has another version, or isn't
// named for its URL counts as never fetched. When the cache folder itself
// can't be read, Read returns an empty Snapshot and the error together, so a
// caller that can do without the cache uses the Snapshot and says what went wrong.
func Read(root string) (*Snapshot, error) {
	s := &Snapshot{entries: map[string]Entry{}}
	d := dir(root)
	items, err := os.ReadDir(d)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	for _, it := range items {
		if it.IsDir() || !nameRE.MatchString(it.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(d, it.Name()))
		if err != nil {
			continue
		}
		var w wire
		if json.Unmarshal(data, &w) != nil || w.Version != Version {
			continue
		}
		e, ok := w.entry()
		if !ok || name(e.URL) != it.Name() {
			continue
		}
		s.entries[e.URL] = e
	}
	return s, nil
}

// Entry returns the entry for the issue at url, and whether there is one.
func (s *Snapshot) Entry(url string) (Entry, bool) {
	if s == nil {
		return Entry{}, false
	}
	e, ok := s.entries[url]
	return e, ok
}

// Observed returns the fingerprint of each Found entry, keyed by URL.
func (s *Snapshot) Observed() map[string]fingerprint.FP {
	out := map[string]fingerprint.FP{}
	if s == nil {
		return out
	}
	for url, e := range s.entries {
		if e.Result == Found {
			out[url] = e.FP
		}
	}
	return out
}

// ContentHash returns a hash of each Found entry's URL and fingerprint, and
// nothing else, or "" when there are none.
func (s *Snapshot) ContentHash() string {
	obs := s.Observed()
	if len(obs) == 0 {
		return ""
	}
	urls := make([]string, 0, len(obs))
	for u := range obs {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	var b strings.Builder
	for _, u := range urls {
		b.WriteString(u + "\t" + obs[u].String() + "\n")
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// Observe tells g what this checkout has fetched. It changes the graph it is
// given.
func (s *Snapshot) Observe(g *graph.Graph) {
	g.Observe(s.Observed())
}

// Observe reads the cache under root and applies it to g, for callers with
// no other use for the snapshot.
func Observe(root string, g *graph.Graph) (*Snapshot, error) {
	s, err := Read(root)
	if err != nil {
		return nil, err
	}
	s.Observe(g)
	return s, nil
}
