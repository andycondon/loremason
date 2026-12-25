package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/internal/vcs"
	"github.com/andycondon/loremason/packs/foreman/claims"
	"github.com/andycondon/loremason/packs/foreman/jssymbols/tsread"
	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// docsClaims lists the claims files of the repo whose top level is top, their
// names relative to it; a test replaces it.
var docsClaims = func(top string) ([]string, error) {
	return vcs.Files(top, "*.claims.yaml")
}

// runDocsDue prints the claims that may no longer hold, of those saved in the
// repo that holds the current folder. It reads no file through a symlink that
// leads out of the repo, and writes nothing to the repo. A doubtful claim is no
// error. It prints no list when it can't compare every claims file. An
// interrupt or SIGTERM stops the reading of JavaScript files.
func runDocsDue(env *cli.Env) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	top, err := repoprofile.TopLevel(".")
	if err != nil {
		return err
	}
	// The toolsets foreman ships, never a workspace's: due needs none.
	toolsets, err := toolset.Shipped()
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(top)
	if err != nil {
		return err
	}
	defer root.Close()
	files, err := docsClaims(top)
	if err != nil {
		return fmt.Errorf("can't list the claims files: %w", err)
	}
	var saved []claims.Saved
	var faults []error
	for _, file := range files {
		s, err := claims.Read(root.FS(), file)
		if err != nil {
			faults = append(faults, err)
			continue
		}
		saved = append(saved, s)
	}
	if err := errors.Join(faults...); err != nil {
		return err
	}
	doubtful, err := claims.Due(ctx, saved, root.FS(), toolsets, tsread.Read)
	if err != nil {
		return err
	}
	for _, d := range doubtful {
		fmt.Fprintf(env.Stdout, "%s: %s\n", d.Page, symbols.OneLine(d.Claim.Text))
		for _, why := range d.Why {
			fmt.Fprintf(env.Stdout, "  %s\n", why)
		}
	}
	return nil
}
