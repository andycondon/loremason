package main

// Who may approve a change to an intended circuit: a person, typing at a
// terminal. No flag, variable or build setting approves or skips any of this.

import (
	"bufio"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/mattn/go-isatty"
)

// agentEnvVars mark a command that an agent runs. With any of them set,
// whatever to, sparky takes no approval. This is the only place that names
// them.
var agentEnvVars = []string{
	"CLAUDECODE",
	"CLAUDE_CODE_SESSION_ID",
	"AI_AGENT",
	"CODEX_SANDBOX",
	"CODEX_SANDBOX_NETWORK_DISABLED",
	"CURSOR_AGENT",
	"GEMINI_CLI",
}

// What a person types, and whether they are at a terminal. Only test code
// changes these, to play a person.
var (
	answers    io.Reader = os.Stdin
	atTerminal           = func() bool { return isTerminal(os.Stdin) && isTerminal(os.Stdout) }
)

// isTerminal says whether f is a terminal, such as Git Bash's on Windows too.
func isTerminal(f *os.File) bool {
	return isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd())
}

// personCanApprove says whether whoever runs the command can be taken for a
// person.
func personCanApprove() bool {
	return atTerminal() && !slices.ContainsFunc(agentEnvVars, func(name string) bool {
		_, set := os.LookupEnv(name)
		return set
	})
}

// typedYes reads the answer to a question. Only the line `yes` is one; an end
// of input, or an error, is a no.
func typedYes() bool {
	line, err := bufio.NewReader(answers).ReadString('\n')
	return err == nil && strings.TrimSpace(line) == "yes"
}
