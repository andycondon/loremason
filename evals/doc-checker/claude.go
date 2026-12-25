package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// claudeProgram runs claude in the folder dir with stdin as its standard input,
// and returns what it wrote to its standard output, also when it fails.
type claudeProgram func(ctx context.Context, dir, stdin string, args []string) ([]byte, error)

// claude is the checker and the judge, over the claude CLI.
type claude struct {
	plugin string // a copy of plugins/foreman, outside the checkout
	start  claudeProgram
}

// claudeArgs are what the checker and the judge both start with. The person's
// settings aren't read, file tools stay in the folder, and the web is refused:
// the answers are public on GitHub.
func claudeArgs(more ...string) []string {
	return append([]string{
		"-p", "--output-format", "json",
		"--restricted", "--strict-mcp-config", "--no-session-persistence",
		"--permission-prompts", "none",
		"--disallowedTools", "WebFetch,WebSearch",
	}, more...)
}

func (c claude) check(ctx context.Context, q question) (reply, error) {
	args := claudeArgs(
		"--agent", "foreman:doc-checker",
		"--plugin-dir", c.plugin,
		"--tools", "Read,Grep,Glob,Bash,Skill",
		"--allowedTools", "Bash(git diff *)", "Bash(git log *)", "Bash(git show *)", "Bash(foreman docs *)",
	)
	if q.Model != "" {
		args = append(args, "--model", q.Model)
	}
	res, err := c.ask(ctx, q.Folder, q.Prompt, args)
	r := reply{Text: res.Result, Tokens: res.tokens()}
	if err == nil && strings.TrimSpace(res.Result) == "" {
		err = errors.New("claude gave an empty result")
	}
	return r, err
}

// reportsSchema is what the judge answers with: a list of report. It is inside
// an object, as a structured output is one.
const reportsSchema = `{"type":"object","additionalProperties":false,"required":["reports"],"properties":{"reports":{"type":"array","items":{` +
	`"type":"object","additionalProperties":false,"required":["says","verdict"],"properties":{` +
	`"says":{"type":"string"},` +
	`"verdict":{"type":"string","enum":["` + string(verdictFound) + `","` + string(verdictUncounted) + `","` + string(verdictUntrue) + `"]},` +
	`"answers":{"type":"array","items":{"type":"string"}}}}}}}`

func (c claude) judge(ctx context.Context, folder string, ec evalCase, reports string) ([]report, error) {
	res, err := c.ask(ctx, folder, judgePrompt(ec, reports), claudeArgs(
		"--model", "opus",
		"--tools", "Read,Grep,Glob",
		"--json-schema", reportsSchema,
	))
	if err != nil {
		return nil, err
	}
	var out struct {
		Reports []report `json:"reports"`
	}
	if len(res.StructuredOutput) > 0 {
		if err := json.Unmarshal(res.StructuredOutput, &out); err != nil {
			return nil, fmt.Errorf("read claude's structured output: %w: %s", err, res.StructuredOutput)
		}
	}
	// An empty list is an answer: the checker reported nothing.
	if out.Reports == nil {
		return nil, fmt.Errorf("claude gave no list of reports: %s", res.Result)
	}
	return out.Reports, nil
}

// judgePrompt asks the judge to read the checker's reply on the case c.
func judgePrompt(c evalCase, reply string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "A doc checker was asked to find where the page `%s` of this repository is wrong about the code, or leaves something out. Judge its reply, which is below. Change no file.\n\n", c.Page)
	b.WriteString("Split the reply into reports, one for each thing it says is wrong or missing. What it says holds is no report. Give each report one verdict:\n\n")
	fmt.Fprintf(&b, "- %s: it reports one or more of the answers below. Put their ids in `answers`.\n", verdictFound)
	fmt.Fprintf(&b, "- %s: it is real but none of the answers, or it is not the checker's job. Wording is %[1]s, and so is anything in the list of uncounted reports below.\n", verdictUncounted)
	fmt.Fprintf(&b, "- %s: what it says isn't true.\n\n", verdictUntrue)
	b.WriteString("Only a found report has `answers`. Before you call a report that is none of the answers untrue or real, look in the code.\n\n## Answers\n\n")
	for _, a := range c.Answers {
		fmt.Fprintf(&b, "- id: %s\n", a.ID)
		if a.Says != "" {
			fmt.Fprintf(&b, "  the page says: %s\n", a.Says)
		} else {
			b.WriteString("  the page leaves this out\n")
		}
		fmt.Fprintf(&b, "  the truth: %s\n", a.Truth)
	}
	b.WriteString("\n## Uncounted reports\n\n")
	for _, u := range c.Uncounted {
		fmt.Fprintf(&b, "- %s\n", u)
	}
	fmt.Fprintf(&b, "\n## The checker's reply\n\n%s\n", reply)
	return b.String()
}

// claudeResult is what of claude's JSON result is read.
type claudeResult struct {
	Subtype          string          `json:"subtype"`
	IsError          bool            `json:"is_error"`
	Result           string          `json:"result"`
	Errors           []string        `json:"errors"`
	StructuredOutput json.RawMessage `json:"structured_output"`
	// ModelUsage also counts the agents that claude starts.
	ModelUsage map[string]struct {
		Input         int `json:"inputTokens"`
		Output        int `json:"outputTokens"`
		CacheRead     int `json:"cacheReadInputTokens"`
		CacheCreation int `json:"cacheCreationInputTokens"`
	} `json:"modelUsage"`
}

func (r claudeResult) tokens() int {
	n := 0
	for _, u := range r.ModelUsage {
		n += u.Input + u.Output + u.CacheRead + u.CacheCreation
	}
	return n
}

// ask runs claude once. The result it returns with an error holds what could be
// read, as a run that fails has used tokens too.
func (c claude) ask(ctx context.Context, folder, prompt string, args []string) (claudeResult, error) {
	out, runErr := c.start(ctx, folder, prompt, args)
	var res claudeResult
	readErr := json.Unmarshal(out, &res)
	said := res.Result
	if said == "" {
		said = strings.Join(res.Errors, "; ")
	}
	if said == "" {
		said = strings.TrimSpace(string(out))
	}
	switch {
	case runErr != nil:
		return res, fmt.Errorf("claude: %w: %s", runErr, said)
	case readErr != nil:
		return res, fmt.Errorf("claude gave no JSON result: %w: %s", readErr, said)
	case res.IsError:
		return res, fmt.Errorf("claude reports an error (%s): %s", res.Subtype, said)
	case len(res.ModelUsage) == 0:
		return res, fmt.Errorf("claude gave no modelUsage, so its tokens can't be counted: %s", said)
	}
	return res, nil
}

// execClaude runs the claude on the PATH. When ctx ends first, the error wraps
// ctx.Err().
func execClaude(ctx context.Context, dir, stdin string, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir = dir
	// A GIT_ variable could lead the checker's git to a repository that has the
	// answers, and PWD and OLDPWD, as inherited, name the checkout that has them.
	env := slices.DeleteFunc(gitEnv(), func(v string) bool {
		return strings.HasPrefix(v, "PWD=") || strings.HasPrefix(v, "OLDPWD=")
	})
	cmd.Env = append(env, "PWD="+dir)
	cmd.Stdin = strings.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	switch {
	case err == nil:
		return out, nil
	case ctx.Err() != nil:
		return out, ctx.Err()
	}
	return out, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
}
