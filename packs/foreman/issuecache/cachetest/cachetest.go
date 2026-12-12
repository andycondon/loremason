// Package cachetest puts issues in a test workspace's issue cache. It is apart
// from issuecache because issuecache's own tests import testws. Only tests
// import it.
package cachetest

import (
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/packs/foreman/issuecache"
	"github.com/andycondon/loremason/packs/foreman/tracker"
)

type settings struct {
	state      tracker.State
	checkedAt  time.Time
	currentURL string
	ack        *issuecache.Copy
	notFound   bool
}

// Option changes how Issue writes the entry.
type Option func(*settings)

// State sets the issue's state; the default is open.
func State(s tracker.State) Option { return func(c *settings) { c.state = s } }

// CheckedAt sets when GitHub last answered; the default is now.
func CheckedAt(t time.Time) Option { return func(c *settings) { c.checkedAt = t } }

// CurrentURL sets where the issue is now; the default is its own address.
func CurrentURL(u string) Option { return func(c *settings) { c.currentURL = u } }

// Acknowledged keeps the acknowledged copy with the given title and body, as
// fetched an hour before the entry was checked.
func Acknowledged(title, body string) Option {
	return func(c *settings) {
		fp := tracker.Issue{Title: title, Body: body}.Fingerprint()
		c.ack = &issuecache.Copy{FP: fp, Title: title, Body: body}
	}
}

// NotFound writes the entry as not found (issuecache.NotFound); its state is still State's.
func NotFound() Option { return func(c *settings) { c.notFound = true } }

// Issue writes an entry for url (Found unless NotFound is given) to w's issue
// cache and returns the fingerprint of its title and body. It fails the test
// when the write fails.
func Issue(t testing.TB, w *testws.Workspace, url, title, body string, opts ...Option) fingerprint.FP {
	t.Helper()
	c := settings{state: tracker.Open, checkedAt: time.Now(), currentURL: url}
	for _, o := range opts {
		o(&c)
	}
	fp := tracker.Issue{Title: title, Body: body}.Fingerprint()
	if c.ack != nil {
		c.ack.FetchedAt = c.checkedAt.Add(-time.Hour)
	}
	result := issuecache.Found
	if c.notFound {
		result = issuecache.NotFound
	}
	e := issuecache.Entry{URL: url, CurrentURL: c.currentURL, Result: result, CheckedAt: c.checkedAt,
		Title: title, Body: body, State: c.state, FP: fp, Acknowledged: c.ack}
	if err := issuecache.Write(w.Root, e); err != nil {
		t.Fatal(err)
	}
	return fp
}
