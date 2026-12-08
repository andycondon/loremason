package main

import (
	"flag"
	"fmt"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/diag"
	"github.com/andycondon/loremason/internal/page"
	"github.com/andycondon/loremason/internal/registry"
)

var validateCmd = &cli.Command{
	Name:     "validate",
	Summary:  "check every record in the workspace, or only the one named",
	Args:     []string{"record"},
	Optional: true,
	Setup:    func(*flag.FlagSet) cli.Action { return validate },
}

// validate prints what the check found, and what is wrong with the generated
// pages, and fails when it found errors. With a record's ID or alias it
// reports only that record's file, skips the page checks, and fails only if
// that file has errors.
func validate(env *cli.Env, args []string) error {
	w, err := open(env)
	if err != nil {
		return err
	}
	res, x, err := load(w.Root, w.Config.Allow)
	if err != nil {
		return err
	}
	defer x.Close()
	warnCache(env, x)
	disk, closeDisk, err := openDisk(w)
	if err != nil {
		return err
	}
	defer closeDisk()
	if len(args) == 1 {
		return validateRecord(env, res, disk, args[0])
	}
	_, pageProblems, err := page.Plan(w.Root, x)
	if err != nil {
		return err
	}
	all := append(diag.List{}, res.Diagnostics...)
	all = append(all, pageProblems...)
	all = append(all, check.HeldFilesOnDisk(disk, res.Graph)...)
	all.Sort()
	for _, d := range all {
		fmt.Fprintln(env.Stdout, d)
	}
	errs, warnings := all.Count()
	fmt.Fprintf(env.Stdout, "%s: %s, %s\n", plural(res.Records, "record"), plural(errs, "error"), plural(warnings, "warning"))
	if errs > 0 {
		return cli.ErrFailed
	}
	return nil
}

// validateRecord prints the diagnostics at one record's file, held files
// included, and fails when it has errors.
func validateRecord(env *cli.Env, res *check.Result, disk check.Disk, name string) error {
	path, all, err := res.About(registry.Load(), name)
	if err != nil {
		return err
	}
	for _, d := range check.HeldFilesOnDisk(disk, res.Graph) {
		if d.Path == path {
			all = append(all, d)
		}
	}
	all.Sort()
	for _, d := range all {
		fmt.Fprintln(env.Stdout, d)
	}
	errs, warnings := all.Count()
	fmt.Fprintf(env.Stdout, "%s: %s, %s\n", path, plural(errs, "error"), plural(warnings, "warning"))
	if errs > 0 {
		return cli.ErrFailed
	}
	return nil
}
