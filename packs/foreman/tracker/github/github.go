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
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/andycondon/loremason/packs/foreman/tracker"
)

// Runner runs the gh program with args, passing stdin when it is not empty,
// and returns what gh printed on stdout. On failure it still returns what gh
// printed, since gh exits 1 on a partial GraphQL answer.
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
type ExecRunner struct {
	// Env is the environment gh runs with, as os.Environ returns it. The zero
	// value gives gh an empty environment; New is how callers get a real one.
	Env []string
}

// Run runs gh with r.Env without ever letting it prompt: it appends GH_PROMPT_DISABLED, and
// gives gh no stdin when there is none to send, so a gh with no login exits 4
// instead of asking. On failure the error carries gh's own message from
// stderr, named by gh and its first two arguments only (never the rest of the
// command line), and the stdout gh printed is returned with it. When
// gh succeeded but a child held the pipe open past waitDelay, the output is
// returned with no error; that holds even if ctx was cancelled during the
// delay, since gh itself had already succeeded.
func (r ExecRunner) Run(ctx context.Context, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errOut bytes.Buffer
	cmd.Env = append(slices.Clone(r.Env), "GH_PROMPT_DISABLED=1")
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	cmd.WaitDelay = waitDelay
	if err := cmd.Run(); err != nil {
		// gh itself succeeded; a leftover child only held the pipe open.
		if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
			return out.String(), nil
		}
		cmdName := ghName(args)
		if ctx.Err() != nil {
			return out.String(), fmt.Errorf("%s: %w", cmdName, ctx.Err())
		}
		if errors.Is(err, exec.ErrNotFound) {
			return out.String(), fmt.Errorf("gh isn't installed or isn't on PATH: %w", err)
		}
		if msg := strings.TrimSpace(errOut.String()); msg != "" {
			return out.String(), fmt.Errorf("%s: %s: %w", cmdName, msg, err)
		}
		return out.String(), fmt.Errorf("%s: %w", cmdName, err)
	}
	return out.String(), nil
}

// ghName names a gh call by its first two arguments, such as "gh api graphql",
// so an error never carries the rest of the command line (a GraphQL query, an issue's text).
func ghName(args []string) string {
	if len(args) > 2 {
		args = args[:2]
	}
	return strings.Join(append([]string{"gh"}, args...), " ")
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
// repo) that runs the real gh with env, the environment gh sees (as
// os.Environ returns it; gh needs PATH, HOME and any GH_TOKEN from it).
func New(repo string, env []string) *GitHub {
	return &GitHub{Repo: repo, Run: ExecRunner{Env: env}}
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

// Parse turns the address of a GitHub issue into a Ref; see ParseURL.
func (g *GitHub) Parse(url string) (tracker.Ref, error) { return ParseURL(url) }

var httpStatusRE = regexp.MustCompile(`\(HTTP (\d{3})\)`)

// classify turns a failure of gh into a *tracker.Error of the right kind, with
// err as its cause. It is the one place that reads gh's failures; the caller
// fills in Refs.
func classify(err error) *tracker.Error {
	kind := func(k tracker.ErrorKind) *tracker.Error { return &tracker.Error{Kind: k, Err: err} }
	if errors.Is(err, context.DeadlineExceeded) {
		return kind(tracker.NotReached)
	}
	if errors.Is(err, exec.ErrNotFound) {
		return kind(tracker.Unreachable)
	}
	var exit *exec.ExitError
	if (errors.As(err, &exit) && exit.ExitCode() == 4) || strings.Contains(err.Error(), "gh auth login") {
		return kind(tracker.NotLoggedIn)
	}
	if m := httpStatusRE.FindStringSubmatch(err.Error()); m != nil {
		switch m[1] {
		case "429":
			return kind(tracker.RateLimited)
		case "403":
			if strings.Contains(strings.ToLower(err.Error()), "rate limit") {
				return kind(tracker.RateLimited)
			}
			return kind(tracker.NotFound)
		case "404", "410":
			return kind(tracker.NotFound)
		}
	}
	return kind(tracker.Unreachable)
}

// repoOf returns the "owner/repo" part of a Ref's name.
func repoOf(r tracker.Ref) string {
	repo, _, _ := strings.Cut(r.Name, "#")
	return repo
}

// numberOf returns the issue number of a Ref's name.
func numberOf(r tracker.Ref) string {
	_, n, _ := strings.Cut(r.Name, "#")
	return n
}

// Get reads the issue at r with gh api. The REST API answers a transferred
// issue's old address with a redirect, so the returned Ref is where the issue
// is now. An address that names a pull request is NotFound.
func (g *GitHub) Get(ctx context.Context, r tracker.Ref) (tracker.Issue, error) {
	canon, err := ParseURL(r.URL)
	if err != nil {
		return tracker.Issue{}, err
	}
	refs := []string{canon.URL}
	out, err := g.runner().Run(ctx, "", "api", "repos/"+repoOf(canon)+"/issues/"+numberOf(canon))
	if err != nil {
		e := classify(err)
		e.Refs = refs
		return tracker.Issue{}, e
	}
	var got struct {
		Title       string          `json:"title"`
		Body        *string         `json:"body"`
		State       string          `json:"state"`
		HTMLURL     string          `json:"html_url"`
		UpdatedAt   time.Time       `json:"updated_at"`
		PullRequest json.RawMessage `json:"pull_request"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return tracker.Issue{}, &tracker.Error{Kind: tracker.Unreachable, Err: fmt.Errorf("reading gh's answer for %s: %w", r.URL, err), Refs: refs}
	}
	if got.PullRequest != nil || strings.Contains(got.HTMLURL, "/pull/") {
		return tracker.Issue{}, &tracker.Error{Kind: tracker.NotFound, Refs: refs}
	}
	issue, err := issueFrom(got.Title, got.Body, got.State, got.HTMLURL, got.UpdatedAt)
	if err != nil {
		return tracker.Issue{}, &tracker.Error{Kind: tracker.Unreachable, Err: err, Refs: refs}
	}
	return issue, nil
}

// issueFrom builds an Issue from the fields REST and GraphQL both return. It
// reads state without regard to case, takes a null body as empty, and parses
// url into the Ref. It fails when the state isn't open or closed or the url
// isn't an issue address.
func issueFrom(title string, body *string, state, url string, updated time.Time) (tracker.Issue, error) {
	var st tracker.State
	switch strings.ToLower(state) {
	case "open":
		st = tracker.Open
	case "closed":
		st = tracker.Closed
	default:
		return tracker.Issue{}, fmt.Errorf("issue %s has state %q; expected open or closed", url, state)
	}
	ref, err := ParseURL(url)
	if err != nil {
		return tracker.Issue{}, err
	}
	text := ""
	if body != nil {
		text = *body
	}
	return tracker.Issue{Ref: ref, Title: title, Body: text, State: st, Updated: updated}, nil
}

// graphqlIssue is one aliased issue in a GraphQL answer.
type graphqlIssue struct {
	UpdatedAt time.Time `json:"updatedAt"`
	Title     string    `json:"title"`
	Body      *string   `json:"body"`
	State     string    `json:"state"`
	URL       string    `json:"url"`
}

// graphqlAnswer is what gh api graphql prints for the query Updated sends.
type graphqlAnswer struct {
	Data struct {
		Repository map[string]*graphqlIssue `json:"repository"`
	} `json:"data"`
	Errors []struct {
		Type    string `json:"type"`
		Path    []any  `json:"path"`
		Message string `json:"message"`
	} `json:"errors"`
}

// Updated asks GitHub when each issue last changed, with one gh api graphql
// call per repo. It stops making calls after a failure that stops the run
// (see tracker.ErrorKind.StopsRun) or once ctx has ended; the repos it didn't
// call take that failure.
func (g *GitHub) Updated(ctx context.Context, asks []tracker.Ask) (map[string]tracker.Answer, []string, error) {
	answers := map[string]tracker.Answer{}
	var missing []string
	var failed []error
	groups, bad := Groups(asks)
	for _, a := range bad {
		_, err := ParseURL(a.Ref.URL)
		failed = append(failed, &tracker.Error{Kind: tracker.Unreachable, Err: err, Refs: []string{a.Ref.URL}})
	}
	var stop *tracker.Error
	for _, group := range groups {
		repo := repoOf(group[0].Ref)
		urls := make([]string, len(group))
		for i, a := range group {
			urls[i] = a.Ref.URL
		}
		var e *tracker.Error
		switch {
		case ctx.Err() != nil:
			e = &tracker.Error{Kind: tracker.NotReached, Err: ctx.Err()}
		case stop != nil:
			e = &tracker.Error{Kind: stop.Kind, Err: stop.Err}
		default:
			var miss []string
			var got map[string]tracker.Answer
			got, miss, e = g.updatedRepo(ctx, repo, group)
			if e == nil {
				for u, a := range got {
					answers[u] = a
				}
				missing = append(missing, miss...)
			}
		}
		if e != nil {
			e.Refs = urls
			failed = append(failed, e)
			if e.Kind.StopsRun() && stop == nil {
				stop = e
			}
		}
	}
	return answers, missing, errors.Join(failed...)
}

// Groups splits asks by repo, one group per repo in order of repo name, each
// in the order asked and with its Refs parsed. Asks whose address isn't an
// issue's come back in bad. It is the one home of how Updated batches its
// calls.
func Groups(asks []tracker.Ask) (groups [][]tracker.Ask, bad []tracker.Ask) {
	by := map[string][]tracker.Ask{}
	for _, a := range asks {
		ref, err := ParseURL(a.Ref.URL)
		if err != nil {
			bad = append(bad, a)
			continue
		}
		a.Ref = ref
		by[repoOf(ref)] = append(by[repoOf(ref)], a)
	}
	repos := make([]string, 0, len(by))
	for repo := range by {
		repos = append(repos, repo)
	}
	sort.Strings(repos)
	for _, repo := range repos {
		groups = append(groups, by[repo])
	}
	return groups, bad
}

// updatedRepo makes the one GraphQL call for a repo's asks. It returns a
// failure for the whole repo, or the answers and the refs that weren't found.
func (g *GitHub) updatedRepo(ctx context.Context, repo string, group []tracker.Ask) (map[string]tracker.Answer, []string, *tracker.Error) {
	owner, name, _ := strings.Cut(repo, "/")
	var q strings.Builder
	q.WriteString("query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) {")
	for i, a := range group {
		fmt.Fprintf(&q, " i%d: issue(number: %s) { updatedAt", i, numberOf(a.Ref))
		if a.Content {
			q.WriteString(" title body state url")
		}
		q.WriteString(" }")
	}
	q.WriteString(" } }")
	out, runErr := g.runner().Run(ctx, "", "api", "graphql", "-f", "owner="+owner, "-f", "name="+name, "-f", "query="+q.String())
	var ans graphqlAnswer
	if err := json.Unmarshal([]byte(out), &ans); err != nil {
		if runErr != nil {
			return nil, nil, classify(runErr)
		}
		return nil, nil, &tracker.Error{Kind: tracker.Unreachable, Err: fmt.Errorf("reading gh's answer for %s: %w", repo, err)}
	}
	if runErr != nil && len(ans.Errors) == 0 {
		return nil, nil, classify(runErr)
	}
	notFound := map[string]bool{}
	repoGone := false
	var fail *tracker.Error
	for _, ge := range ans.Errors {
		switch {
		case ge.Type == "NOT_FOUND" && len(ge.Path) == 1 && ge.Path[0] == "repository":
			repoGone = true
		case ge.Type == "NOT_FOUND" && len(ge.Path) == 2 && ge.Path[0] == "repository":
			alias, _ := ge.Path[1].(string)
			notFound[alias] = true
		case ge.Type == "RATE_LIMITED":
			fail = &tracker.Error{Kind: tracker.RateLimited, Err: errors.New(ge.Message)}
		default:
			if fail == nil {
				fail = &tracker.Error{Kind: tracker.Unreachable, Err: errors.New(ge.Message)}
			}
		}
		if fail != nil && fail.Kind == tracker.RateLimited {
			break
		}
	}
	if fail != nil {
		return nil, nil, fail
	}
	answers := map[string]tracker.Answer{}
	var missing []string
	for i, a := range group {
		alias := fmt.Sprintf("i%d", i)
		got := ans.Data.Repository[alias]
		if repoGone || notFound[alias] || got == nil {
			missing = append(missing, a.Ref.URL)
			continue
		}
		answer := tracker.Answer{Updated: got.UpdatedAt}
		if a.Content {
			issue, err := issueFrom(got.Title, got.Body, got.State, got.URL, got.UpdatedAt)
			if err != nil {
				return nil, nil, &tracker.Error{Kind: tracker.Unreachable, Err: err}
			}
			answer.Issue = &issue
		}
		answers[a.Ref.URL] = answer
	}
	return answers, missing, nil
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
