package buildrun

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/andycondon/loremason/packs/foreman/buildrun/transcripts"
)

// Stats is a run's line in build-stats.jsonl, for comparing runs and versions
// of loremason.
type Stats struct {
	Run       RunID     `json:"run"`
	PRD       RecordID  `json:"prd"`
	Product   ProductID `json:"product"`
	Loremason Version   `json:"loremason"`
	StartedAt time.Time `json:"startedAt"`
	EndedAt   time.Time `json:"endedAt"`
	// Minutes is how long the passes' agents ran, the gaps between passes left
	// out.
	Minutes float64     `json:"minutes"`
	Tokens  StatsTokens `json:"tokens"`
	Agents  StatsAgents `json:"agents"`
	Tasks   StatsTasks  `json:"tasks"`
	// Briefs are those that have been checked, fix briefs included.
	Briefs             int      `json:"briefs"`
	BriefsFirstTime    int      `json:"briefsFirstTime"`
	FirstTimeShare     *float64 `json:"firstTimeShare"` // nil with no briefs
	CodeReviewFindings int      `json:"codeReviewFindings"`
	Stops              int      `json:"stops"` // every time a task stopped
}

// StatsTokens are the tokens of a run's agents.
type StatsTokens struct {
	transcripts.Tokens
	Total int `json:"total"`
}

// StatsAgents counts a run's agents. NotAvailable are those of the two whose
// use couldn't be read.
type StatsAgents struct {
	Thinking     int `json:"thinking"`
	Bookkeeping  int `json:"bookkeeping"`
	NotAvailable int `json:"notAvailable"`
}

// StatsTasks counts a run's tasks. NotBuilt are those neither finished nor
// stopped.
type StatsTasks struct {
	Finished int `json:"finished"`
	Stopped  int `json:"stopped"`
	NotBuilt int `json:"notBuilt"`
}

func (r *Run) count() (finished, stopped, notBuilt int) {
	for _, t := range r.Tasks {
		switch t.Status {
		case Finished:
			finished++
		case Stopped:
			stopped++
		default:
			notBuilt++
		}
	}
	return finished, stopped, notBuilt
}

// stats sums the run's tasks and the agents of its log. now stands in for the
// times no agent gives.
func (r *Run) stats(agents []LogLine, now time.Time) Stats {
	s := Stats{Run: r.ID, PRD: r.PRD, Product: r.Product, Loremason: r.Loremason}
	s.Tasks.Finished, s.Tasks.Stopped, s.Tasks.NotBuilt = r.count()

	type span struct{ from, to time.Time }
	passes := map[Path]span{}
	var first, last time.Time
	for _, a := range agents {
		s.Tokens.Tokens = s.Tokens.Add(a.Tokens)
		if a.Part == bookkeeping {
			s.Agents.Bookkeeping++
		} else {
			s.Agents.Thinking++
		}
		if !a.Available {
			s.Agents.NotAvailable++
		}
		if a.Started == nil || a.Ended == nil {
			continue
		}
		p, seen := passes[a.Pass]
		if !seen || a.Started.Before(p.from) {
			p.from = *a.Started
		}
		if a.Ended.After(p.to) {
			p.to = *a.Ended
		}
		passes[a.Pass] = p
		if first.IsZero() || a.Started.Before(first) {
			first = *a.Started
		}
		if a.Ended.After(last) {
			last = *a.Ended
		}
	}
	s.Tokens.Total = s.Tokens.Tokens.Total()
	var ran time.Duration
	for _, p := range passes {
		ran += p.to.Sub(p.from)
	}
	s.Minutes = math.Round(ran.Minutes()*100) / 100

	// A run's ID ends in the time it was started.
	if at, err := time.Parse(runTime, string(r.ID)[strings.LastIndex(string(r.ID), "-")+1:]); err == nil {
		first = at
	}
	if first.IsZero() {
		first = now
	}
	if last.IsZero() {
		last = now
	}
	s.StartedAt, s.EndedAt = first.UTC(), last.UTC()

	for _, t := range r.Tasks {
		s.Stops += t.Stops
		if t.Review != nil {
			s.CodeReviewFindings += t.Review.Findings
		}
		for _, b := range t.Briefs {
			if b.Tries == 0 {
				continue
			}
			s.Briefs++
			if b.Passed && b.Tries == 1 && !slices.Contains(t.Retried, b.Brief) {
				s.BriefsFirstTime++
			}
		}
	}
	if s.Briefs > 0 {
		share := math.Round(float64(s.BriefsFirstTime)/float64(s.Briefs)*1000) / 1000
		s.FirstTimeShare = &share
	}
	return s
}

// saveStats writes the run's line to the stats file at path, in place of the
// line it had. Every other line is kept as it is.
func saveStats(path string, s Stats) error {
	line, err := json.Marshal(s)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var out [][]byte
	placed := false
	for _, have := range bytes.Split(data, []byte("\n")) {
		if len(have) == 0 {
			continue
		}
		var of struct {
			Run RunID `json:"run"`
		}
		switch {
		case json.Unmarshal(have, &of) != nil || of.Run != s.Run:
			out = append(out, have)
		case !placed:
			out, placed = append(out, line), true
		}
	}
	if !placed {
		out = append(out, line)
	}
	return writeFile(path, append(bytes.Join(out, []byte("\n")), '\n'))
}
