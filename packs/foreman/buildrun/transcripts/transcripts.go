// Package transcripts reads what a workflow's host keeps of one pass's
// agents: a folder holding journal.jsonl, whose "started" lines give each
// agent's ID and label, and a transcript agent-<id>.jsonl for each. It only
// reads.
//
// A turn is a distinct assistant message. A transcript may split one message
// across several lines that repeat its usage, so each message counts once,
// with the usage of its last line.
//
// An agent started at its first reply and ended at the last time a line names.
// The lines before that reply don't say when it started: a transcript can open
// with messages copied from before the agent was.
package transcripts

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Tokens are the tokens of one or more agents, by kind.
type Tokens struct {
	Input         int `json:"input"`
	CacheCreation int `json:"cacheCreation"`
	CacheRead     int `json:"cacheRead"`
	Output        int `json:"output"`
}

// Add returns the two together.
func (t Tokens) Add(u Tokens) Tokens {
	return Tokens{t.Input + u.Input, t.CacheCreation + u.CacheCreation, t.CacheRead + u.CacheRead, t.Output + u.Output}
}

// Total is all four kinds added up.
func (t Tokens) Total() int { return t.Input + t.CacheCreation + t.CacheRead + t.Output }

// Agent is one agent of a pass.
type Agent struct {
	ID    string
	Label string
	// Available is false when the agent's transcript is missing or can't be
	// read; the fields below are then zero.
	Available bool
	Turns     int
	Tokens    Tokens
	// Started is zero when the agent never replied, and Ended when no line
	// names a time.
	Started, Ended time.Time
}

// agentID is what an agent's ID may hold: it names a file.
var agentID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Read returns the agents the pass in folder started, in the order its journal
// names them. It fails when the journal can't be read.
func Read(folder string) ([]Agent, error) {
	var agents []Agent
	seen := map[string]bool{}
	err := lines(filepath.Join(folder, "journal.jsonl"), func(line []byte) {
		var l struct {
			Type    string `json:"type"`
			AgentID string `json:"agentId"`
			Label   string `json:"label"`
		}
		if json.Unmarshal(line, &l) != nil || l.Type != "started" || !agentID.MatchString(l.AgentID) || seen[l.AgentID] {
			return
		}
		seen[l.AgentID] = true
		agents = append(agents, Agent{ID: l.AgentID, Label: l.Label})
	})
	if err != nil {
		return nil, err
	}
	for i := range agents {
		agents[i].read(filepath.Join(folder, "agent-"+agents[i].ID+".jsonl"))
	}
	return agents, nil
}

type usage struct {
	Input         int `json:"input_tokens"`
	CacheCreation int `json:"cache_creation_input_tokens"`
	CacheRead     int `json:"cache_read_input_tokens"`
	Output        int `json:"output_tokens"`
}

// read fills in the agent's use from its transcript, and marks it available
// when the transcript can be read. A line that isn't JSON, such as one still
// being written, is passed over.
func (a *Agent) read(path string) {
	read := *a
	messages := map[string]usage{}
	err := lines(path, func(line []byte) {
		var l struct {
			Type      string          `json:"type"`
			Timestamp string          `json:"timestamp"`
			Message   json.RawMessage `json:"message"`
		}
		if json.Unmarshal(line, &l) != nil {
			return
		}
		if at, err := time.Parse(time.RFC3339, l.Timestamp); err == nil {
			if l.Type == "assistant" && (read.Started.IsZero() || at.Before(read.Started)) {
				read.Started = at
			}
			if at.After(read.Ended) {
				read.Ended = at
			}
		}
		var m struct {
			ID    string `json:"id"`
			Usage usage  `json:"usage"`
		}
		if l.Type == "assistant" && json.Unmarshal(l.Message, &m) == nil && m.ID != "" {
			messages[m.ID] = m.Usage
		}
	})
	if err != nil {
		return
	}
	read.Available, read.Turns = true, len(messages)
	for _, u := range messages {
		read.Tokens = read.Tokens.Add(Tokens(u))
	}
	*a = read
}

// lines calls with for each line of the file at path, however long.
func lines(path string, with func([]byte)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			with(line)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
