package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"syscall"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/packs/foreman/claims"
	"github.com/andycondon/loremason/packs/foreman/ctags"
	"github.com/andycondon/loremason/packs/foreman/repoprofile"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// runDocsSave saves the claims given on stdin as the claims of page, a path
// from the top level of the repo that holds the current folder. With keep, stdin
// gives a change to the claims the page has: only the claims it gives are
// proved, and the others stay as they were. It reads no file through a symlink
// that leads out of the repo. It writes nothing when it fails. An interrupt or
// SIGTERM stops ctags.
func runDocsSave(env *cli.Env, page string, keep bool) error {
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
	var given []claims.Given
	var drop []string
	if keep {
		given, drop, err = claims.ParseUpdate(data)
	} else {
		given, err = claims.ParseGiven(data)
	}
	if err != nil {
		return fmt.Errorf("the claims on standard input: %w", err)
	}
	// The toolsets foreman ships, never a workspace's: save needs none.
	toolsets, err := toolset.Shipped()
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(top)
	if err != nil {
		return err
	}
	defer root.Close()
	saved, err := claims.Prove(ctx, page, given, root.FS(), toolsets, placesIn(top))
	if err != nil {
		return err
	}
	if keep {
		if saved, err = updateSaved(root.FS(), saved, drop); err != nil {
			return err
		}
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

// placesIn reads the named places of files of the repo whose top level is top.
func placesIn(top string) claims.ReadPlaces {
	return func(ctx context.Context, names []string) (map[string][]symbols.Span, error) {
		return ctags.Spans(ctx, top, names)
	}
}

// updateSaved is the claims file of fresh's page, with the claims of the
// sentences in drop taken out and fresh's claims put in.
func updateSaved(repo fs.FS, fresh claims.Saved, drop []string) (claims.Saved, error) {
	file := claims.FileOf(fresh.Page)
	if _, err := fs.Stat(repo, file); errors.Is(err, fs.ErrNotExist) {
		return claims.Saved{}, fmt.Errorf("page %s has no claims file, %s: save without `--keep`", fresh.Page, file)
	}
	old, err := claims.Read(repo, file)
	if err != nil {
		return claims.Saved{}, err
	}
	old.Page = fresh.Page // the file is written beside the page asked for
	updated, err := claims.Update(old, fresh.Claims, drop)
	if err != nil {
		return claims.Saved{}, fmt.Errorf("%s: %w", file, err)
	}
	return updated, nil
}
