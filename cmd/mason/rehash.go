package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/workspace"
)

var rehashCmd = &cli.Command{
	Name:    "rehash",
	Summary: "show how the source an artifact names changed since it was acknowledged, or with -m acknowledge the change, with the reason as evidence: a held file or an issue",
	Args:    []string{"artifact"},
	Setup: func(fs *flag.FlagSet) cli.Action {
		reason := fs.String("m", "", "why the change to the source (a held file or an issue) is acknowledged; writes the evidence and records the new checksum or fingerprint on the artifact. A blank reason is an error")
		return func(env *cli.Env, args []string) error {
			reasonSet := false
			fs.Visit(func(f *flag.Flag) { reasonSet = reasonSet || f.Name == "m" })
			if reasonSet && strings.TrimSpace(*reason) == "" {
				return cli.Usagef("-m needs a reason: say why the change to the source should be acknowledged")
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
			o, ok := n.Outside()
			if !ok || o.Artifact != n {
				if ok {
					return fmt.Errorf("%s follows %s's outside source; run mason rehash %s", n.ID, o.Artifact.ID, o.Artifact.ID)
				}
				return fmt.Errorf("%s names no outside source: it holds no file and no tracking link leads to it", n.ID)
			}
			if o.Kind == graph.TrackedSource {
				return rehashTracked(env, w, n, o, res.Broken(), *reason, reasonSet)
			}
			disk, closeDisk, err := openDisk(w)
			if err != nil {
				return err
			}
			defer closeDisk()
			var now string
			sum := func(h graph.HeldFile) (string, error) {
				s, err := disk.Sum(h)
				now = s
				return s, err
			}
			plan, err := pinning.Rehash(n, res.Broken(), sum, graph.Ref{})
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
			plan, err = pinning.Rehash(n, res.Broken(), func(graph.HeldFile) (string, error) { return now, nil }, graph.Ref{Name: ev.ID})
			if err == nil {
				err = pinning.Apply(w.Root, plan)
			}
			if err != nil {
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

// rehashTracked does rehash for an artifact whose source is an issue: it
// shows how the copy this checkout holds differs from the acknowledged one,
// and with a reason acknowledges that copy, writing the reason and the change
// as evidence. It reads only this checkout's cache; it asks the tracker
// nothing.
func rehashTracked(env *cli.Env, w *workspace.Workspace, n *graph.Node, o graph.Outside, broken pinning.Broken, reason string, reasonSet bool) error {
	if len(o.OldAcks) > 0 {
		return &pinning.OldAckError{Artifact: n, Holders: o.OldAcks}
	}
	url := o.URL
	p, err := newProvider(w)
	if err != nil {
		return err
	}
	d, err := p.Drift(url, o.Acked)
	if err != nil {
		return err
	}
	if d.Current.FP == o.Acked {
		fmt.Fprintf(env.Stdout, "the issue already matches its acknowledged fingerprint (%s)\n", o.Acked)
		return nil
	}
	var change bytes.Buffer
	printTrackedChange(&change, p, url, o.Acked)
	if !reasonSet {
		env.Stdout.Write(change.Bytes())
		return nil
	}
	if _, err := pinning.AcknowledgeChange(n, d.Current.FP, broken, graph.Ref{}); err != nil {
		return err
	}
	title := fmt.Sprintf("Rehash of %s: %s", n.ID, url)
	ev, madeActv, err := writeEvidence(env, w, title, n.ID, reason+"\n\n"+change.String(), time.Now().Truncate(time.Second))
	if err != nil {
		return err
	}
	path := w.File(ev.Path)
	plan, err := pinning.AcknowledgeChange(n, d.Current.FP, broken, graph.Ref{Name: ev.ID})
	if err == nil {
		err = pinning.Apply(w.Root, plan)
	}
	if err != nil {
		return withCleanup(err, errors.Join(os.Remove(path), removeIf(madeActv)))
	}
	fmt.Fprintln(env.Stdout, path)
	for _, a := range plan.Actions {
		fmt.Fprintln(env.Stdout, a)
	}
	fmt.Fprintf(env.Stdout, "the copy fetched %s\n", observe.Ago(d.Age))
	return nil
}
