package buildrun

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/andycondon/loremason/packs/foreman/buildrun/transcripts"
)

// logFile is the run log: one line of JSON for each agent.
const logFile = "log.jsonl"

// LogLine is what the run log holds of one agent.
type LogLine struct {
	Agent string `json:"agent"`
	Pass  Path   `json:"pass"`
	// Part, Task and Brief come from the agent's label, `<part>: <task>` or
	// `<part>: <task>/<brief>`, or the part alone.
	Part      string             `json:"part"`
	Task      RecordID           `json:"task,omitempty"`
	Brief     BriefID            `json:"brief,omitempty"`
	Available bool               `json:"available"` // false when its use couldn't be read
	Turns     int                `json:"turns"`
	Tokens    transcripts.Tokens `json:"tokens"`
	Started   *time.Time         `json:"started,omitempty"`
	Ended     *time.Time         `json:"ended,omitempty"`
}

// bookkeeping is the one part whose agents don't think: they run a command of
// the run.
const bookkeeping = "mason"

func logLine(pass Path, a transcripts.Agent) LogLine {
	part, about, _ := strings.Cut(a.Label, ": ")
	task, brief, _ := strings.Cut(about, "/")
	l := LogLine{
		Agent: a.ID, Pass: pass, Part: part, Task: RecordID(task), Brief: BriefID(brief),
		Available: a.Available, Turns: a.Turns, Tokens: a.Tokens,
	}
	if !a.Started.IsZero() {
		l.Started, l.Ended = &a.Started, &a.Ended
	}
	return l
}

// runLog is the run log as its file holds it: each line's text, and what it
// says when it is a LogLine.
type runLog struct {
	text  [][]byte
	lines []*LogLine // nil for a line that can't be read, which is kept as it is
	at    map[string]int
}

func readLog(path string) (*runLog, error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	log := &runLog{at: map[string]int{}}
	for _, text := range bytes.Split(data, []byte("\n")) {
		if len(bytes.TrimSpace(text)) == 0 {
			continue
		}
		var l LogLine
		if json.Unmarshal(text, &l) != nil || l.Agent == "" {
			log.text, log.lines = append(log.text, text), append(log.lines, nil)
			continue
		}
		log.at[l.Agent] = len(log.lines)
		log.text, log.lines = append(log.text, text), append(log.lines, &l)
	}
	return log, nil
}

// add puts an agent's line in the log. An agent it has, such as one logged
// while still running, is updated in place, unless its use can no longer be
// read.
func (log *runLog) add(l LogLine) error {
	i, have := log.at[l.Agent]
	if have {
		if !l.Available {
			return nil
		}
		l.Pass = log.lines[i].Pass
	}
	text, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if !have {
		i = len(log.lines)
		log.at[l.Agent] = i
		log.text, log.lines = append(log.text, nil), append(log.lines, nil)
	}
	log.text[i], log.lines[i] = text, &l
	return nil
}

// agents lists the lines that can be read.
func (log *runLog) agents() []LogLine {
	var out []LogLine
	for _, l := range log.lines {
		if l != nil {
			out = append(out, *l)
		}
	}
	return out
}

// updateLog brings the run log up to date with every pass's transcripts, and
// returns its agents and the passes whose folder can't be read.
func (r *Run) updateLog() ([]LogLine, []Path, error) {
	path := filepath.Join(string(r.Folder), logFile)
	log, err := readLog(path)
	if err != nil {
		return nil, nil, err
	}
	missing := []Path{}
	for _, pass := range r.Passes {
		agents, err := transcripts.Read(string(pass))
		if err != nil {
			missing = append(missing, pass)
			continue
		}
		for _, a := range agents {
			if err := log.add(logLine(pass, a)); err != nil {
				return nil, nil, err
			}
		}
	}
	var data []byte
	for _, text := range log.text {
		data = append(append(data, text...), '\n')
	}
	return log.agents(), missing, writeFile(path, data)
}

// LogPass adds a pass's transcript folder to the run, once, and saves it.
func (r *Run) LogPass(folder Path) error {
	folder = Path(filepath.Clean(string(folder)))
	if slices.Contains(r.Passes, folder) {
		return nil
	}
	r.Passes = append(r.Passes, folder)
	return r.store().SaveRun(r)
}
