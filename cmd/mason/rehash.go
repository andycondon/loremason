package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
)

var rehashCmd = &cli.Command{
	Name:    "rehash",
	Summary: "show a held file's recorded and current checksums, or with -m record the current one, with the reason as evidence",
	Args:    []string{"artifact"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		reason := fs.String("m", "", "why the file's current checksum should be recorded; writes the evidence and the checksum. A blank reason is an error")
		return func(env *cli.Env, args []string) error {
			reasonSet := false
			fs.Visit(func(f *flag.Flag) { reasonSet = reasonSet || f.Name == "m" })
			if reasonSet && strings.TrimSpace(*reason) == "" {
				return cli.Usagef("-m needs a reason: say why the file's current checksum should be recorded")
			}
			w, err := open(env)
			if err != nil {
				return err
			}
			if reasonSet {
				unlock, err := w.Lock()
				if err != nil {
					return err
				}
				defer unlock()
			}
			res, err := check.Run(w.Root, registry.Load(), w.Config.Allow)
			if err != nil {
				return err
			}
			if errs, _ := res.Diagnostics.Count(); errs > 0 {
				env.Warnf("the graph has %s; run mason validate", plural(errs, "error"))
			}
			n, err := res.Graph.Lookup(args[0])
			if err != nil {
				return err
			}
			disk, closeDisk, err := openDisk(w)
			if err != nil {
				return err
			}
			defer closeDisk()
			plan, err := pinning.Rehash(n, res.Broken(), disk.Sum)
			if errors.Is(err, pinning.ErrSameSum) {
				h, _ := n.HeldFile()
				fmt.Fprintf(env.Stdout, "%s already matches its recorded checksum\n", h.Path)
				return nil
			} else if err != nil {
				return err
			}
			if !reasonSet {
				for _, a := range plan.Actions {
					fmt.Fprintln(env.Stdout, a)
				}
				return nil
			}
			h, _ := n.HeldFile()
			title := fmt.Sprintf("Rehash of %s: %s", n.ID, h.Path)
			ev, madeActv, err := writeEvidence(env, w, title, n.ID, *reason, time.Now().Truncate(time.Second))
			if err != nil {
				return err
			}
			path := w.File(ev.Path)
			if err := pinning.Apply(w.Root, plan); err != nil {
				return withCleanup(err, errors.Join(os.Remove(path), removeIf(madeActv)))
			}
			fmt.Fprintln(env.Stdout, path)
			for _, a := range plan.Actions {
				fmt.Fprintln(env.Stdout, a)
			}
			return nil
		}
	},
}
