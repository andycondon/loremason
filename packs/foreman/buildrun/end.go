package buildrun

import (
	"path/filepath"
	"time"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/workspace"
)

const (
	listFile  = "end-of-run.md"
	statsFile = "build-stats.jsonl"
)

// Ending is what ending a run leaves.
type Ending struct {
	List     Path  `json:"list"`
	Stats    Stats `json:"stats"`
	Finished bool  `json:"finished"`
	// MissingPasses are the passes whose transcripts can't be read.
	MissingPasses []Path `json:"missingPasses"`
}

// mainCheckout is the workspace's folder in the main checkout: the run folder
// is its .loremason/runs/<run id>.
func (r *Run) mainCheckout() string {
	return filepath.Dir(filepath.Dir(filepath.Dir(string(r.Folder))))
}

// End brings the run log up to date, writes the end-of-run list and the run's
// line of stats, which git ignores, and marks the run over when every task is
// finished, so that starting again takes it up otherwise. Ending a run again
// adds nothing twice.
func (r *Run) End(records *graph.Graph, now time.Time) (Ending, error) {
	agents, missing, err := r.updateLog()
	if err != nil {
		return Ending{}, err
	}
	list, err := r.endList(records)
	if err != nil {
		return Ending{}, err
	}
	end := Ending{List: Path(filepath.Join(string(r.Folder), listFile)), MissingPasses: missing}
	if err := writeFile(string(end.List), []byte(list)); err != nil {
		return Ending{}, err
	}
	end.Stats = r.stats(agents, now)
	if err := r.addStats(end.Stats); err != nil {
		return Ending{}, err
	}
	finished, _, _ := r.count()
	end.Finished = finished > 0 && finished == len(r.Tasks)
	if end.Finished {
		err = write(filepath.Join(string(r.Folder), finishedFile), struct {
			Run     RunID     `json:"run"`
			EndedAt time.Time `json:"endedAt"`
		}{r.ID, end.Stats.EndedAt})
	}
	return end, err
}

// addStats writes the run's line to the main checkout's stats file, which git
// is told to ignore first. It holds the workspace's write lock, since other
// runs write the same file.
func (r *Run) addStats(s Stats) error {
	main := &workspace.Workspace{Root: r.mainCheckout()}
	unlock, err := main.Lock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := workspace.Ignore(main.Root); err != nil {
		return err
	}
	return saveStats(filepath.Join(main.Root, ".loremason", statsFile), s)
}
