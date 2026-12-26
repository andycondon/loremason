package buildrun

import (
	"bytes"
	"context"
	"io"
	"unicode/utf8"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// Shell makes what runs a command in dir, its standard output and error both
// written to output. cmd/mason builds it over toolset/shell.
type Shell func(dir Path, output io.Writer) toolset.Runner

// run runs command in dir and returns all it printed. err is the runner's: it
// wraps ctx.Err() when the context ended first.
func (s Shell) run(ctx context.Context, dir Path, command Command) (string, error) {
	var out bytes.Buffer
	err := s(dir, &out).Run(ctx, toolset.Command(command))
	return out.String(), err
}

// outputKept is how much of a command's output a result keeps: its end.
const outputKept = 8 << 10

func tail(s string) string {
	if len(s) <= outputKept {
		return s
	}
	i := len(s) - outputKept
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return s[i:]
}

// noTestRan ends the failure of a brief whose test command passed without
// running a test.
const noTestRan = "No test ran, so nothing is proven. Is the test committed, under the name the command gives?"

// failureOf says how a command failed: what failed, then the end of its
// output, or the runner's error when it printed nothing.
func failureOf(what, output string, err error) string {
	if output == "" {
		output = err.Error()
	}
	return what + " failed:\n" + tail(output)
}
