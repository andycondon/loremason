package issues

import (
	"errors"
	"fmt"

	"github.com/andycondon/loremason/internal/check"
	"github.com/andycondon/loremason/internal/pinning"
	"github.com/andycondon/loremason/internal/registry"
	"github.com/andycondon/loremason/internal/workspace"
)

// RecordFirstAcks records each first acknowledgement in its task, under the
// workspace lock, from a fresh load of the graph. It skips a task that already
// records one or that isn't in the graph, and, before taking the lock, one that
// is no longer in force (FirstAck.Gone): a read command doesn't edit a rejected
// or superseded record. It returns the
// acknowledgements it recorded. A task it couldn't record is left out and
// named in the joined error; the others are still recorded.
func RecordFirstAcks(w *workspace.Workspace, acks []FirstAck) (recorded []FirstAck, err error) {
	var live []FirstAck
	for _, ack := range acks {
		if !ack.Gone {
			live = append(live, ack)
		}
	}
	if len(live) == 0 {
		return nil, nil
	}
	acks = live
	unlock, err := w.Lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	res, err := check.Run(w.Root, registry.Load(), w.Config.Allow)
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, ack := range acks {
		n := res.Graph.Node(ack.Task)
		if n == nil || !n.InForce() {
			continue
		}
		p, err := pinning.Acknowledge(n, ack.FP, res.Broken())
		if errors.Is(err, pinning.ErrAlreadyAcknowledged) {
			continue
		}
		if err == nil {
			err = pinning.Apply(w.Root, p)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ack.Task, err))
			continue
		}
		recorded = append(recorded, ack)
	}
	return recorded, errors.Join(errs...)
}
