// Package mcpfilter lets an MCP client reach only the tools an allow list
// names on a server it starts, over newline-delimited JSON-RPC on stdio. It
// runs nothing: the command starts the server and hands its pipes to Pump.
package mcpfilter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
)

const (
	codeInvalidRequest = -32600
	codeInvalidParams  = -32602
)

// Filter decides which client lines reach the server and which server
// replies reach the client. Its methods are safe for concurrent use.
type Filter struct {
	allow map[string]bool

	mu      sync.Mutex
	pending map[string]bool // ids of tools/list requests not yet answered
}

// New returns a Filter that offers only the named tools. It fails when the
// list is empty or names a blank tool.
func New(allow []string) (*Filter, error) {
	if len(allow) == 0 {
		return nil, errors.New("the allow list is empty")
	}
	set := make(map[string]bool, len(allow))
	for i, name := range allow {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fmt.Errorf("the allow list has a blank name at %d", i)
		}
		set[name] = true
	}
	return &Filter{allow: set, pending: map[string]bool{}}, nil
}

// message is the JSON-RPC envelope; the parts a filter doesn't read stay raw.
type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type errorReply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Error   rpcError        `json:"error"`
}

type toolRef struct {
	Name string `json:"name"`
}

func encode(v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	// The values encoded here are typed structs and raw JSON that already
	// parsed, so encoding can't fail.
	_ = enc.Encode(v)
	return bytes.TrimRight(buf.Bytes(), "\n")
}

func errorLine(id json.RawMessage, code int, msg string) []byte {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return encode(errorReply{JSONRPC: "2.0", ID: id, Error: rpcError{Code: code, Message: msg}})
}

func idKey(id json.RawMessage) string {
	return strings.TrimSpace(string(id))
}

// FromClient handles one line from the client. It returns the line to send to
// the server (nil when the server shouldn't see it) and a reply for the client
// (nil when there is none).
func (f *Filter) FromClient(line []byte) (toServer, toClient []byte) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		return nil, errorLine(nil, codeInvalidRequest, "a batch isn't supported: send one JSON-RPC message per line")
	}
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		return nil, errorLine(nil, codeInvalidRequest, "not a JSON-RPC message")
	}
	switch m.Method {
	case "tools/call":
		var p toolRef
		_ = json.Unmarshal(m.Params, &p)
		if !f.allow[p.Name] {
			return nil, errorLine(m.ID, codeInvalidParams, "tool "+p.Name+" isn't offered")
		}
	case "tools/list":
		if len(m.ID) > 0 {
			f.mu.Lock()
			f.pending[idKey(m.ID)] = true
			f.mu.Unlock()
		}
	}
	return line, nil
}

// FromServer handles one line from the server and returns what the client
// should see: a tools/list reply keeps only the allowed tools, and every
// other line passes unchanged.
func (f *Filter) FromServer(line []byte) []byte {
	var m message
	if err := json.Unmarshal(line, &m); err != nil || len(m.ID) == 0 || m.Method != "" {
		return line
	}
	key := idKey(m.ID)
	f.mu.Lock()
	wasPending := f.pending[key]
	delete(f.pending, key)
	f.mu.Unlock()
	if !wasPending || len(m.Result) == 0 {
		return line
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(m.Result, &result); err != nil {
		return line
	}
	var tools []json.RawMessage
	if err := json.Unmarshal(result["tools"], &tools); err != nil {
		return line
	}
	kept := make([]json.RawMessage, 0, len(tools))
	for _, t := range tools {
		var ref toolRef
		if json.Unmarshal(t, &ref) == nil && f.allow[ref.Name] {
			kept = append(kept, t)
		}
	}
	result["tools"] = json.RawMessage(encode(kept))
	m.Result = json.RawMessage(encode(result))
	return encode(m)
}
