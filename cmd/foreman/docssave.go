package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/packs/foreman/claims"
	"github.com/andycondon/loremason/packs/foreman/jssymbols/tsread"
	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// runDocsSave saves the claims given on stdin as the claims of page, a path
// from the top level of the repo that holds the current folder. It writes
// nothing when it fails. An interrupt or SIGTERM stops the reading of
// JavaScript files.
func runDocsSave(env *cli.Env, page string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	top, err := repoprofile.TopLevel(".")
	if err != nil {
		return err
	}
	data, err := io.ReadAll(stdin)
	if err != nil {
		return fmt.Errorf("can't read the claims on standard input: %w", err)
	}
	given, err := claims.ParseGiven(data)
	if err != nil {
		return fmt.Errorf("the claims on standard input: %w", err)
	}
	// The toolsets foreman ships, never a workspace's: save needs none.
	toolsets, err := toolset.Shipped()
	if err != nil {
		return err
	}
	saved, err := claims.Prove(ctx, page, given, os.DirFS(top), toolsets, tsread.Read)
	if err != nil {
		return err
	}
	file, err := claims.Write(top, saved)
	if err != nil {
		return err
	}
	noun := "claims"
	if len(saved.Claims) == 1 {
		noun = "claim"
	}
	fmt.Fprintf(env.Stdout, "%s: %d %s\n", file, len(saved.Claims), noun)
	return nil
}
