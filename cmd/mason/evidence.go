package main

import (
	"time"

	"github.com/andycondon/loremason/internal/cli"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/workspace"
)

// writeEvidence writes an evidence record titled title, about the record
// about, with reason as its body, attached to the session's activity. It
// returns what graph.Create made for the evidence, and the activity's path
// when it had to make one, so a caller whose own write fails can remove both. When it fails, it leaves
// nothing behind.
func writeEvidence(env *cli.Env, w *workspace.Workspace, title, about, reason string, now time.Time) (ev graph.Created, madeActv string, err error) {
	typ, err := registry.Load().Find("evidence")
	if err != nil {
		return graph.Created{}, "", err
	}
	sess, err := sessionFromEnv()
	if err != nil {
		return graph.Created{}, "", err
	}
	actv, madeActv, err := attachSession(env, w, typ, "", false, initiativeHint(sess, ""), now)
	if err != nil {
		return graph.Created{}, "", err
	}
	created, err := graph.Create(w.Root, typ, title, now, graph.CreateOptions{GeneratedBy: actv, Links: map[string][]string{"about": {about}}, Body: reason})
	if err != nil {
		return graph.Created{}, "", withCleanup(err, removeIf(madeActv))
	}
	return created, madeActv, nil
}
