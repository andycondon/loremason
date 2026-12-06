package issues

import (
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/issuecache"
)

// Ack is what a re-check shows of a promoted task's issue, from this checkout's cache.
type Ack struct {
	URL          string           // where the issue is now: its history is at this address
	Current      issuecache.Copy  // the cached copy: FP, Title, Body; FetchedAt is the entry's CheckedAt
	Age          time.Duration    // how old Current is
	Acknowledged *issuecache.Copy // the copy whose FP is acked, when this checkout's cache holds it; nil otherwise
}

// Acknowledgement returns what a re-check shows for the issue at url, given the fingerprint the graph acknowledged. It returns nil when this checkout's cache holds no found copy of the issue. It doesn't fetch.
func Acknowledgement(root, url string, acked fingerprint.FP) (*Ack, error) {
	snap, err := issuecache.Read(root)
	if err != nil {
		return nil, err
	}
	e, ok := snap.Entry(url)
	if !ok || e.Result != issuecache.Found {
		return nil, nil
	}
	a := &Ack{
		URL:     e.CurrentURL,
		Current: issuecache.Copy{FP: e.FP, Title: e.Title, Body: e.Body, FetchedAt: e.CheckedAt},
		Age:     time.Since(e.CheckedAt),
	}
	if a.URL == "" {
		a.URL = url
	}
	switch {
	case e.Acknowledged != nil && e.Acknowledged.FP == acked:
		c := *e.Acknowledged
		a.Acknowledged = &c
	case e.FP == acked:
		c := a.Current
		a.Acknowledged = &c
	}
	return a, nil
}
