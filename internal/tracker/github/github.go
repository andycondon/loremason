// Package github is a tracker.Tracker for GitHub issues. It runs the gh
// program, so it uses whatever login gh already has.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/tracker"
)

// Runner runs the gh program with args, passing stdin when it is not empty,
// and returns what gh printed on stdout.
type Runner interface {
	Run(ctx context.Context, stdin string, args ...string) (stdout string, err error)
}

// waitDelay is how long Run waits for gh's output pipes to close once gh has
// exited or the context has ended, whichever comes first, so a gh that left a
// child holding them can't hang the caller. A gh that leaves a child therefore
// adds up to waitDelay to a call, and output the child writes after gh exits
// can be included in what Run returns.
var waitDelay = 5 * time.Second

// ExecRunner runs gh with os/exec.
type ExecRunner struct{}

// Run runs gh. On failure the error carries gh's own message from stderr. When
// gh succeeded but a child held the pipe open past waitDelay, the output is
// returned with no error; that holds even if ctx was cancelled during the
// delay, since gh itself had already succeeded.
func (ExecRunner) Run(ctx context.Context, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	cmd.WaitDelay = waitDelay
	if err := cmd.Run(); err != nil {
		// gh itself succeeded; a leftover child only held the pipe open.
		if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
			return out.String(), nil
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("gh %s: %w", strings.Join(args, " "), ctx.Err())
		}
		if errors.Is(err, exec.ErrNotFound) {
			return "", errors.New("gh isn't installed or isn't on PATH")
		}
		if msg := strings.TrimSpace(errOut.String()); msg != "" {
			return "", fmt.Errorf("gh %s: %s: %w", strings.Join(args, " "), msg, err)
		}
		return "", fmt.Errorf("gh %s: %w", strings.Join(args, " "), err)
	}
	return out.String(), nil
}

// GitHub files and reads issues through gh.
type GitHub struct {
	// Repo is "owner/repo", or empty to let gh use the checkout's repo.
	Repo string
	// Run runs gh. When nil, ExecRunner is used (see runner).
	Run Runner
}

var _ tracker.Tracker = (*GitHub)(nil)

// New returns a GitHub for repo ("owner/repo", or "" for the checkout's
// repo) that runs the real gh; Run is left nil so runner supplies ExecRunner.
func New(repo string) *GitHub {
	return &GitHub{Repo: repo}
}

func (g *GitHub) runner() Runner {
	if g.Run == nil {
		return ExecRunner{}
	}
	return g.Run
}

// Create files the draft with gh issue create, sending the body on stdin, and
// returns the new issue's Ref.
func (g *GitHub) Create(ctx context.Context, d tracker.Draft) (tracker.Ref, error) {
	if strings.TrimSpace(d.Title) == "" {
		return tracker.Ref{}, errors.New("an issue needs a title")
	}
	args := []string{"issue", "create", "--title", d.Title, "--body-file", "-"}
	if g.Repo != "" {
		args = append(args, "--repo", g.Repo)
	}
	out, err := g.runner().Run(ctx, d.Body, args...)
	if err != nil {
		return tracker.Ref{}, err
	}
	// gh may print other lines before the URL; the URL is the last line.
	last := ""
	for _, line := range strings.Split(out, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			last = s
		}
	}
	ref, err := ParseURL(last)
	if err != nil {
		return tracker.Ref{}, fmt.Errorf("reading the new issue's address from gh's output: %w", err)
	}
	return ref, nil
}

// Get reads the issue at r with gh issue view.
func (g *GitHub) Get(ctx context.Context, r tracker.Ref) (tracker.Issue, error) {
	canon, err := ParseURL(r.URL)
	if err != nil {
		return tracker.Issue{}, err
	}
	out, err := g.runner().Run(ctx, "", "issue", "view", "--json", "title,body,state,url", "--", canon.URL)
	if err != nil {
		return tracker.Issue{}, err
	}
	var got struct {
		Title string `json:"title"`
		Body  string `json:"body"`
		State string `json:"state"`
		URL   string `json:"url"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return tracker.Issue{}, fmt.Errorf("reading gh's answer for %s: %w", r.URL, err)
	}
	var state tracker.State
	switch got.State {
	case "OPEN":
		state = tracker.Open
	case "CLOSED":
		state = tracker.Closed
	default:
		return tracker.Issue{}, fmt.Errorf("issue %s has state %q; expected OPEN or CLOSED", r.URL, got.State)
	}
	ref, err := ParseURL(got.URL)
	if err != nil {
		return tracker.Issue{}, err
	}
	return tracker.Issue{Ref: ref, Title: got.Title, Body: got.Body, State: state}, nil
}

// ParseURL turns the address of a GitHub issue into a Ref. It accepts
// https://github.com/<owner>/<repo>/issues/<n>, ignoring a trailing slash,
// query or fragment, and gives the Ref the canonical address and the name
// <owner>/<repo>#<n>.
func ParseURL(raw string) (tracker.Ref, error) {
	bad := fmt.Errorf("%q is not a GitHub issue address; expected https://github.com/<owner>/<repo>/issues/<number>", raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" {
		return tracker.Ref{}, bad
	}
	if u.User != nil {
		return tracker.Ref{}, bad
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || !validName(parts[0]) || !validName(parts[1]) || parts[2] != "issues" {
		return tracker.Ref{}, bad
	}
	n, err := strconv.Atoi(parts[3])
	if err != nil || n < 1 || strconv.Itoa(n) != parts[3] {
		return tracker.Ref{}, bad
	}
	return tracker.Ref{
		URL:  fmt.Sprintf("https://github.com/%s/%s/issues/%d", parts[0], parts[1], n),
		Name: fmt.Sprintf("%s/%s#%d", parts[0], parts[1], n),
	}, nil
}

// validName reports whether s can be a GitHub owner or repo name: letters,
// digits, '.', '_' and '-', and not "." or "..".
func validName(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}
