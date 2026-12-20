package main

import (
	"flag"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
)

var progressCmd = &cli.Command{
	Name:     "progress",
	Summary:  "set the progress of one or more records whose type has progress (tasks)",
	Args:     []string{"progress", "record ID"},
	Variadic: true,
	Setup: func(fs *flag.FlagSet) cli.Action {
		return func(env *cli.Env, args []string) error {
			return setRecords(env, func(reg *registry.Registry, before *check.Result, judge pinning.Judge) (*pinning.StatusPlan, error) {
				return pinning.SetProgress(before.Graph, args[1:], args[0], reg.ProgressTypes(), before.Broken(), judge)
			})
		}
	},
}
