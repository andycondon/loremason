package issues

import (
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/issuecache"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/tracker"
)

const url = "https://github.com/o/r/issues/1"

func fpOf(t *testing.T, hex string) fingerprint.FP {
	t.Helper()
	f, err := fingerprint.Parse("fp1:" + hex)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func put(t *testing.T, root string, e issuecache.Entry) {
	t.Helper()
	if err := issuecache.Write(root, e); err != nil {
		t.Fatal(err)
	}
}

func found(t *testing.T, hex string) issuecache.Entry {
	return issuecache.Entry{
		URL: url, CurrentURL: url, Result: issuecache.Found,
		CheckedAt: time.Now().Add(-time.Hour), Title: "T " + hex, Body: "B " + hex,
		State: tracker.Open, FP: fpOf(t, hex),
	}
}

func TestAcknowledgement(t *testing.T) {
	a, b := "aaaaaaaaaaaa", "bbbbbbbbbbbb"
	t.Run("changed since acknowledged", func(t *testing.T) {
		root := testws.New(t, nil).Root
		e := found(t, b)
		e.Acknowledged = &issuecache.Copy{FP: fpOf(t, a), Title: "T " + a, Body: "B " + a}
		put(t, root, e)
		got, err := Acknowledgement(root, url, fpOf(t, a))
		if err != nil || got == nil {
			t.Fatal(got, err)
		}
		if got.Current.FP != fpOf(t, b) || got.Acknowledged == nil || got.Acknowledged.FP != fpOf(t, a) {
			t.Errorf("got %+v", got)
		}
		if got.Age < time.Hour || got.URL != url {
			t.Errorf("age/url = %v %q", got.Age, got.URL)
		}
	})
	t.Run("fresh checkout", func(t *testing.T) {
		root := testws.New(t, nil).Root
		put(t, root, found(t, b))
		got, err := Acknowledgement(root, url, fpOf(t, a))
		if err != nil || got == nil || got.Acknowledged != nil {
			t.Errorf("got %+v, %v", got, err)
		}
	})
	t.Run("current is acknowledged", func(t *testing.T) {
		root := testws.New(t, nil).Root
		put(t, root, found(t, a))
		got, err := Acknowledgement(root, url, fpOf(t, a))
		if err != nil || got == nil || got.Acknowledged == nil || got.Acknowledged.Title != "T "+a {
			t.Errorf("got %+v, %v", got, err)
		}
	})
	t.Run("moved issue uses current url", func(t *testing.T) {
		root := testws.New(t, nil).Root
		e := found(t, a)
		e.CurrentURL = "https://github.com/o/r2/issues/9"
		put(t, root, e)
		got, _ := Acknowledgement(root, url, fpOf(t, a))
		if got == nil || got.URL != e.CurrentURL {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("no entry", func(t *testing.T) {
		root := testws.New(t, nil).Root
		got, err := Acknowledgement(root, url, fpOf(t, a))
		if got != nil || err != nil {
			t.Errorf("got %+v, %v", got, err)
		}
	})
	t.Run("not found entry", func(t *testing.T) {
		root := testws.New(t, nil).Root
		e := found(t, a)
		e.Result = issuecache.NotFound
		put(t, root, e)
		got, err := Acknowledgement(root, url, fpOf(t, a))
		if got != nil || err != nil {
			t.Errorf("got %+v, %v", got, err)
		}
	})
}
