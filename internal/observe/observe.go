package observe

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
)

// Copy is one fetched copy of a tracked record's content.
type Copy struct {
	FP          fingerprint.FP
	Title, Body string
}

// Snapshot is what a provider holds, by the url the graph links to: one
// Copy per url whose content it found. The zero Snapshot is empty.
type Snapshot struct{ copies map[string]Copy }

// NewSnapshot returns a Snapshot of found, copying the map.
func NewSnapshot(found map[string]Copy) Snapshot {
	m := make(map[string]Copy, len(found))
	for u, c := range found {
		m[u] = c
	}
	return Snapshot{copies: m}
}

// Copy returns the copy held for url, and whether there is one.
func (s Snapshot) Copy(url string) (Copy, bool) {
	c, ok := s.copies[url]
	return c, ok
}

// Hash is a hash of each url and its copy's fingerprint, and nothing else,
// or "" when s is empty. It is what the index keys a rebuild on: a copy
// refetched unchanged doesn't change it.
func (s Snapshot) Hash() string {
	if len(s.copies) == 0 {
		return ""
	}
	urls := make([]string, 0, len(s.copies))
	for u := range s.copies {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	var b strings.Builder
	for _, u := range urls {
		b.WriteString(u + "\t" + s.copies[u].FP.String() + "\n")
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// Observe tells g what s holds (graph.Graph.Observe, by url). It changes
// the graph it is given.
func (s Snapshot) Observe(g *graph.Graph) {
	byURL := make(map[string]fingerprint.FP, len(s.copies))
	for u, c := range s.copies {
		byURL[u] = c.FP
	}
	g.Observe(byURL)
}

// Source gives the copies a provider holds now, without asking anyone.
type Source interface {
	// Snapshot returns what is held. With an error, callers treat what is
	// returned as empty (index does); a provider should return the zero
	// Snapshot. A caller that can do without it says what went wrong and
	// goes on.
	Snapshot() (Snapshot, error)
}

// Target is a tracked record a view asks about.
type Target struct {
	ID, Title    string         // the record, and the title it was tracked with
	URL          string         // where its tracking link leads (graph.Node.TrackedURL)
	Acknowledged fingerprint.FP // graph.Node.Outside().Acked; zero when none
	Gone         bool           // no longer in force; recordFirstAcks leaves it alone
}

// Shown is what a view prints for one target.
type Shown struct {
	Title, Body string
	State       string // as the provider words it, such as "open"; "" when no content was fetched
	Closed      bool   // the work it tracks is closed, so where leaves it out
	URL         string // where it is now
	MovedFrom   string // the graph's url, when it moved; "" otherwise
	Notice      string // a remark the provider has worded for people; "" when current
	NotFound    bool   // the provider looked for it and found nothing
}

// HasContent reports whether s shows fetched content: State is set.
func (s Shown) HasContent() bool { return s.State != "" }

// FirstAck is a record whose content a provider fetched while it had no
// acknowledged fingerprint.
type FirstAck struct {
	ID   string
	FP   fingerprint.FP
	Gone bool
}

// Report is what one refresh found.
type Report struct {
	Shown     map[string]Shown // by record ID
	Warnings  []string         // one line each, worded by the provider, in the order to print
	FirstAcks []FirstAck
	Changed   bool // the provider wrote what it holds; a new Snapshot may differ (Open rebuilds only if Hash does)
}

// Drift is what a re-check shows of a tracked record's content.
type Drift struct {
	URL          string        // where it is now; its history is there
	Age          time.Duration // how old Current is
	Current      Copy
	Acknowledged *Copy // the copy whose FP was acknowledged, when held; nil otherwise
}

// NoCopyError says a provider holds no found copy of url: NotFound when it was
// looked for and not found (observe's one word for that, as in Shown.NotFound).
type NoCopyError struct {
	URL      string
	NotFound bool
	Words    string // NotFound: what where prints for it; else that it isn't held
}

// Error returns Words.
func (e *NoCopyError) Error() string { return e.Words }

// Provider holds copies of tracked content and refreshes them.
type Provider interface {
	Source
	// Refresh brings what is held up to date for ts, as the provider's
	// settings allow (every one when force), and returns what views show.
	// It never fails: what it couldn't do is in Report.Warnings.
	Refresh(ctx context.Context, ts []Target, force bool) *Report
	// Held shows ts from what is held now and asks no one. It writes
	// nothing: the Report has no FirstAcks and Changed is false. A target
	// the provider can't look up, or with nothing held, is shown with its
	// own title and url and no State; Notice is set only when the provider
	// has something to say (an age, a deleted issue, a link it can't read).
	Held(ts []Target) *Report
	// Drift returns what a re-check shows of the record at url against
	// the fingerprint acknowledged. When no found copy is held it returns
	// a *NoCopyError saying why. It asks no one.
	Drift(url string, acknowledged fingerprint.FP) (*Drift, error)
}

// Ago words a duration as people read an age: "just now" under a minute, then "12m ago", "3h ago" (under 48h), "2d ago".
func Ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
}
