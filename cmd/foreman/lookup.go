package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/mcpfilter"
)

// stdin is the client's side of the conversation. cli.Env has no stdin, so
// the command reads this; the in-process test sets it.
var stdin io.Reader = os.Stdin

var lookupCmd = &cli.Command{
	Name:     "lookup",
	Summary:  "run an MCP server on stdio, offering only the tools --allow names",
	Args:     []string{"command"},
	Variadic: true,
	Setup: func(fs *flag.FlagSet) cli.Action {
		allow := fs.String("allow", "", "the `tools` the server may offer, separated by commas")
		return func(env *cli.Env, args []string) error {
			if strings.TrimSpace(*allow) == "" {
				return cli.Usagef("lookup needs --allow: the tools the server may offer")
			}
			f, err := mcpfilter.New(strings.Split(*allow, ","))
			if err != nil {
				return cli.Usagef("--allow: %v", err)
			}
			return runLookup(env, f, args)
		}
	},
}

// runLookup starts the server command and carries its stdio through f until
// the client or the server ends the conversation.
func runLookup(env *cli.Env, f *mcpfilter.Filter, args []string) error {
	ctx := context.Background()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Stderr = env.Stderr
	serverStdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	serverStdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("can't start %s: %w", args[0], err)
	}
	err = mcpfilter.Pump(ctx, f, stdin, env.Stdout, serverStdout, serverStdin)
	switch {
	case err == nil:
		// The client closed the server's stdin and the server has answered
		// and stopped, or was given its grace period; end it if it still runs.
		_ = cmd.Process.Kill()
		_ = cmd.Wait() // the kill causes its error
		return nil
	case errors.Is(err, mcpfilter.ErrServerClosed):
		waitErr := cmd.Wait()
		status := ""
		if cmd.ProcessState != nil {
			status = cmd.ProcessState.String()
		} else if waitErr != nil {
			status = waitErr.Error()
		}
		return fmt.Errorf("%w: %s", mcpfilter.ErrServerClosed, status)
	default:
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
}
