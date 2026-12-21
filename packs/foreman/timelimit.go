package foreman

import (
	"context"
	"errors"
	"flag"
	"fmt"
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
				ctx, cancel := context.WithTimeout(context.Background(), d)
				defer cancel()
				err = m.Runner(env, "").Run(ctx, toolset.Command(args[1]))
				if errors.Is(err, context.DeadlineExceeded) {
					return fmt.Errorf("stopped at the time limit of %s: %s", args[0], args[1])
				}
				if err != nil {
					return fmt.Errorf("the command failed: %w", err)
				}
				return nil
			}
		},
	}
}
