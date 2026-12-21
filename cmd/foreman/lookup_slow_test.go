//go:build slow

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLookupAnswersSymbolReferences(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls is not installed")
	}
	pkgDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(pkgDir, "testdata", "gomod"))); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	old := stdin
	stdin = inR
	t.Cleanup(func() { stdin = old })

	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		code := run([]string{"lookup", "--allow", "go_search,go_symbol_references,go_package_api,go_diagnostics", "--", "gopls", "mcp"}, outW, &stderr)
		outW.Close()
		done <- code
	}()

	out := bufio.NewReader(outR)
	send := func(line string) {
		t.Helper()
		if _, err := io.WriteString(inW, line+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	// call sends a request and returns the reply with the same id.
	call := func(id int, line string) map[string]any {
		t.Helper()
		send(line)
		for {
			b, err := out.ReadBytes('\n')
			if err != nil {
				t.Fatalf("reading reply %d: %v (stderr: %s)", id, err, stderr.String())
			}
			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatalf("reply %q: %v", b, err)
			}
			if got, ok := m["id"].(float64); ok && int(got) == id {
				return m
			}
		}
	}

	call(1, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`)
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)

	list := call(2, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	var names []string
	for _, tool := range list["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	slices.Sort(names)
	if want := []string{"go_diagnostics", "go_package_api", "go_search", "go_symbol_references"}; !slices.Equal(names, want) {
		t.Errorf("tools = %v, want %v", names, want)
	}

	file := filepath.Join(dir, "p", "p.go")
	args, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "go_symbol_references", "arguments": map[string]any{"file": file, "symbol": "step"}},
	})
	reply := call(3, string(args))
	text, _ := json.Marshal(reply["result"])
	// gopls names a place as "Located in the file: .../p.go" and "on line 6".
	if !strings.Contains(string(text), "p.go") || !strings.Contains(string(text), "on line 6,") {
		t.Errorf("references reply does not name p.go line 6: %s", text)
	}

	inW.Close()
	go io.Copy(io.Discard, outR)
	if code := <-done; code != 0 {
		t.Errorf("exit %d: %s", code, stderr.String())
	}
}

// runLookupWith runs `foreman lookup --allow go_search -- <server>` with
// input as the client's side, and returns the exit code, stdout and stderr.
func runLookupWith(t *testing.T, input string, server ...string) (int, string, string) {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(input)
	t.Cleanup(func() { stdin = old })
	var stdout, stderr bytes.Buffer
	code := run(append([]string{"lookup", "--allow", "go_search", "--"}, server...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestLookupReportsAServerThatStopsAtOnce(t *testing.T) {
	// The server's output ends while the client's input stays open.
	old := stdin
	r, w := io.Pipe()
	stdin = r
	t.Cleanup(func() { stdin = old; w.Close() })
	var stdout, stderr bytes.Buffer
	code := run([]string{"lookup", "--allow", "go_search", "--", "sh", "-c", "exit 3"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "the lookup server stopped: exit status 3") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestLookupReportsAServerThatCannotStart(t *testing.T) {
	code, _, stderr := runLookupWith(t, "", "no-such-server-binary")
	if code != 1 || !strings.Contains(stderr, "can't start no-such-server-binary") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

func TestLookupDeliversRepliesThatComeAfterTheClientClosed(t *testing.T) {
	reply := `{"jsonrpc":"2.0","id":1,"result":{}}`
	code, stdout, stderr := runLookupWith(t, `{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n",
		"sh", "-c", `read l; sleep 0.2; echo '`+reply+`'`)
	if code != 0 || strings.TrimSpace(stdout) != reply {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
