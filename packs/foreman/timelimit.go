package foreman

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// timeLimitCmd is `time-limit`: it runs a command and stops it, with the
// processes it started, when the limit passes.
func timeLimitCmd(m Mason) *cli.Command {
	return &cli.Command{
		Name:    "time-limit",
		Summary: "run a command, stopping it and the processes it started when a time limit passes",
		Args:    []string{"limit", "command"},
		Setup: func(*flag.FlagSet) cli.Action {
			return func(env *cli.Env, args []string) error {
				d, err := time.ParseDuration(args[0])
				if err != nil || d <= 0 {
					return cli.Usagef("%s isn't a time limit; give one such as 60m", args[0])
				}
				return runUnderLimit(context.Background(), m, env, args[0], d, args[1])
			}
		},
	}
}

// runUnderLimit runs command until it ends, the limit d passes or ctx or a
// signal to this process cancels it, which stops the command's processes too.
func runUnderLimit(parent context.Context, m Mason, env *cli.Env, limit string, d time.Duration, command string) error {
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	err := m.Runner(env, "").Run(ctx, toolset.Command(command))
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("stopped at the time limit of %s: %s", limit, command)
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("stopped before the time limit of %s: %s", limit, command)
	}
	if err != nil {
		return fmt.Errorf("the command failed: %w", err)
	}
	return nil
}
