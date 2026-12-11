package tracker

import (
	"errors"
	"strings"
	"testing"
)

func TestFingerprintAgreesAcrossHowContentArrives(t *testing.T) {
	graphql := Issue{Title: "Fix it", Body: "line one\nline two"}
	rest := Issue{Title: "Fix it", Body: "line one  \r\nline two\r\n\r\n"}
	if graphql.Fingerprint() != rest.Fingerprint() {
		t.Errorf("graphql %s != rest %s", graphql.Fingerprint(), rest.Fingerprint())
	}
	if graphql.Fingerprint().IsZero() {
		t.Error("fingerprint is zero")
	}
	renamed := rest
	renamed.Title = "Fix that"
	if renamed.Fingerprint() == rest.Fingerprint() {
		t.Error("a new title kept the fingerprint")
	}
	if (Issue{Title: "t"}).Fingerprint() != (Issue{Title: "t", Body: ""}).Fingerprint() {
		t.Error("an empty body differs from itself")
	}
}

func TestErrorWording(t *testing.T) {
	cause := errors.New("boom")
	cases := []struct {
		e    *Error
		want string
	}{
		{&Error{Kind: Unreachable, Err: cause}, "GitHub couldn't be reached: boom"},
		{&Error{Kind: Unreachable}, "GitHub couldn't be reached"},
		{&Error{Kind: RateLimited, Err: cause}, "GitHub's rate limit was reached: boom"},
		{&Error{Kind: RateLimited}, "GitHub's rate limit was reached"},
		{&Error{Kind: NotLoggedIn, Err: cause}, "gh isn't logged in; run `gh auth login`"},
		{&Error{Kind: NotFound, Err: cause}, "the issue couldn't be found or read"},
		{&Error{Kind: NotReached, Err: cause}, "GitHub couldn't be reached in time"},
	}
	for _, c := range cases {
		if got := c.e.Error(); got != c.want {
			t.Errorf("kind %d: %q, want %q", c.e.Kind, got, c.want)
		}
	}
	if !strings.Contains((&Error{Kind: NotLoggedIn}).Error(), "gh auth login") {
		t.Error("NotLoggedIn lacks the hint")
	}
	if !errors.Is(&Error{Kind: Unreachable, Err: cause}, cause) {
		t.Error("Unwrap doesn't reach the cause")
	}
}

func TestStopsRun(t *testing.T) {
	want := map[ErrorKind]bool{Unreachable: false, RateLimited: true, NotLoggedIn: true, NotFound: false, NotReached: true}
	for k, w := range want {
		if k.StopsRun() != w {
			t.Errorf("%v.StopsRun() = %v, want %v", k, k.StopsRun(), w)
		}
	}
}

func TestErrorsAsFindsErrorInsideAJoin(t *testing.T) {
	joined := errors.Join(&Error{Kind: Unreachable, Refs: []string{"a"}}, &Error{Kind: RateLimited, Refs: []string{"b"}})
	var e *Error
	if !errors.As(joined, &e) || e.Kind != Unreachable {
		t.Errorf("errors.As = %v", e)
	}
}
