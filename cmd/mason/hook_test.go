package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
	"github.com/stretchr/testify/assert"
)

// runHook runs the core plugin's hooks/session-start with stdin and a PATH
// holding only sh's tools (plus mason when withMason is set). It returns
// stdout and the text written to the env file ("" when nothing was written).
func runHook(t *testing.T, stdin string, withMason, setEnvFile bool, extraEnv ...string) (string, string) {
	t.Helper()
	stub := ""
	if withMason {
		stub = "exit 0" // a mason that prints nothing: the session has no initiative
	}
	return runHookWith(t, stdin, stub, setEnvFile, extraEnv...)
}

// runHookWith is runHook with a mason that runs the shell script stub, or no
// mason when stub is "".
func runHookWith(t *testing.T, stdin, stub string, setEnvFile bool, extraEnv ...string) (string, string) {
	t.Helper()
	return hookRun{stdin: stdin, mason: stub, envFile: setEnvFile, env: extraEnv}.run(t)
}

// hookRun is one run of the session-start hook. mason and claude are shell
// script stubs put on PATH; "" leaves the command off it. The hook runs in a
// temp folder with LOREMASON_WORKSPACE set to workspace (or an empty temp
// folder), so mason never walks up into a workspace around this checkout.
type hookRun struct {
	stdin     string
	mason     string
	claude    string
	workspace string
	envFile   bool
	env       []string
}

// hookTools are linked onto the hook's PATH: the commands it runs, and
// mktemp, sleep and rm, which reading claude's plugin list would need, so
// TestHookNamesNoPackPlugin can't pass for want of them.
var hookTools = []string{"cat", "tr", "sed", "head", "printf", "env", "mktemp", "sleep", "rm"}

// run runs the hook and returns its stdout and the text written to the env
// file ("" when nothing was written).
func (h hookRun) run(t *testing.T) (string, string) {
	t.Helper()
	script, err := filepath.Abs("../../plugins/core/hooks/session-start")
	if err != nil {
		t.Fatal(err)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	// A PATH of one directory: symlinks to the tools the script uses, and the stubs asked for.
	bin := t.TempDir()
	for name, stub := range map[string]string{"mason": h.mason, "claude": h.claude} {
		if stub == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!"+sh+"\n"+stub+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range hookTools {
		target, err := exec.LookPath(name)
		if err != nil {
			continue // printf is a shell builtin on some systems
		}
		if err := os.Symlink(target, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	ws := h.workspace
	if ws == "" {
		ws = t.TempDir()
	}
	dir := t.TempDir()
	envFile := filepath.Join(t.TempDir(), "env")
	cmd := exec.Command(sh, script)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(h.stdin)
	cmd.Env = append([]string{"PATH=" + bin, "PWD=" + dir, "LOREMASON_WORKSPACE=" + ws}, h.env...)
	if h.envFile {
		cmd.Env = append(cmd.Env, "CLAUDE_ENV_FILE="+envFile)
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("hook failed (must always exit 0): %v", err)
	}
	written, _ := os.ReadFile(envFile)
	return string(out), string(written)
}

const noID = "loremason: no session ID, so pass --part-of <slug> to mason new.\n"

// markedMason is a mason stub that records that it ran, in the file at marker.
func markedMason(marker string) string { return "echo ran >>" + marker }

func TestHookNeverWritesToTheEnvFile(t *testing.T) {
	out, got := runHook(t, `{"session_id":"abc-123_DEF","source":"startup"}`, true, true)
	if got != "" {
		t.Errorf("env file = %q, want nothing", got)
	}
	if want := "loremason: no initiative for this session yet; name one with mason session <slug>.\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
}

func TestHookReadsPrettyPrintedJSON(t *testing.T) {
	out, _ := runHookWith(t, "{\n  \"session_id\": \"abc-123_DEF\",\n  \"source\": \"startup\"\n}\n", `[ "$LOREMASON_SESSION" = abc-123_DEF ] && echo my-init`, true)
	if want := "loremason: this session's initiative is my-init.\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
}

func TestHookRefusesUnsafeSessionID(t *testing.T) {
	for name, stdin := range map[string]string{
		"newline":    "{\"session_id\":\"abc\ndef\"}",
		"escaped nl": `{"session_id":"abc\ndef"}`,
		"semicolon":  `{"session_id":"abc;rm -rf x"}`,
		"subshell":   `{"session_id":"abc$(id)"}`,
		"space":      `{"session_id":"abc def"}`,
		"empty":      `{"session_id":""}`,
		"missing":    `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "ran")
			out, _ := runHookWith(t, stdin, markedMason(marker), false)
			if out != noID {
				t.Errorf("out = %q, want %q", out, noID)
			}
			if _, err := os.Stat(marker); err == nil {
				t.Error("mason ran for an unusable session ID")
			}
		})
	}
}

func TestHookContextLine(t *testing.T) {
	out, _ := runHook(t, `{"session_id":"abc"}`, false, true)
	if !strings.Contains(out, "not on PATH") || !strings.Contains(out, "go install github.com/andycondon/loremason/cmd/...@latest") {
		t.Errorf("mason missing: %q", out)
	}
	const hint = "loremason: no initiative for this session yet; name one with mason session <slug>.\n"
	out, _ = runHook(t, `{"session_id":"abc"}`, true, true)
	if out != hint {
		t.Errorf("no initiative: %q", out)
	}
	// mason is asked about this session, by id, and its answer is named.
	out, _ = runHookWith(t, `{"session_id":"abc"}`, `[ "$1" = session ] && [ "$LOREMASON_SESSION" = abc ] && echo my-init`, true)
	if want := "loremason: this session's initiative is my-init.\n"; out != want {
		t.Errorf("initiative: %q, want %q", out, want)
	}
	// A mason that fails, even after printing, falls back to the hint.
	out, _ = runHookWith(t, `{"session_id":"abc"}`, "echo stray; echo oops >&2; exit 2", true)
	if out != hint {
		t.Errorf("failing mason: %q", out)
	}
}

func TestHookTakesTheFirstSessionID(t *testing.T) {
	out, _ := runHookWith(t, `{"session_id":"abc","nested":{"session_id":"evil"}}`, `[ "$LOREMASON_SESSION" = abc ] && echo my-init`, true)
	if want := "loremason: this session's initiative is my-init.\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
}

func TestHookRefusesNonASCIIInAnyLocale(t *testing.T) {
	for _, loc := range []string{"LC_ALL=en_US.UTF-8", "LC_ALL=C", "LANG=en_US.UTF-8"} {
		marker := filepath.Join(t.TempDir(), "ran")
		out, _ := runHookWith(t, `{"session_id":"abc\u00e9"}`, markedMason(marker), false, loc)
		if out != noID {
			t.Errorf("%s: out = %q, want %q", loc, out, noID)
		}
		out, _ = runHookWith(t, "{\"session_id\":\"abc\xc3\xa9\"}", markedMason(marker), false, loc)
		if out != noID {
			t.Errorf("%s: raw bytes: out = %q, want %q", loc, out, noID)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Errorf("%s: mason ran for a non-ASCII session ID", loc)
		}
	}
}

// The hook reports the session mason will use: LOREMASON_SESSION from the
// shell, else the input's ID, else CLAUDE_CODE_SESSION_ID.
func TestHookNamesTheSessionMasonWillUse(t *testing.T) {
	// Print the session the hook asks about, as the initiative.
	stub := `echo "$LOREMASON_SESSION"`
	const override = "loremason: LOREMASON_SESSION from the shell (old) overrides this Claude session; unset it to use this session.\n"
	out, _ := runHookWith(t, `{"session_id":"abc"}`, stub, false, "LOREMASON_SESSION=old")
	if want := override + "loremason: this session's initiative is old.\n"; out != want {
		t.Errorf("inherited differs: %q, want %q", out, want)
	}
	out, _ = runHookWith(t, `{"session_id":"abc"}`, stub, false, "LOREMASON_SESSION=abc")
	if want := "loremason: this session's initiative is abc.\n"; out != want {
		t.Errorf("inherited equals input: %q, want %q", out, want)
	}
	out, _ = runHookWith(t, `{}`, stub, false, "CLAUDE_CODE_SESSION_ID=fromenv")
	if want := "loremason: this session's initiative is fromenv.\n"; out != want {
		t.Errorf("no input ID: %q, want %q", out, want)
	}
	out, _ = runHookWith(t, `{"session_id":"abc"}`, stub, false, "CLAUDE_CODE_SESSION_ID=fromenv")
	if want := "loremason: this session's initiative is abc.\n"; out != want {
		t.Errorf("input ID wins over CLAUDE_CODE_SESSION_ID: %q, want %q", out, want)
	}
	out, _ = runHookWith(t, `{"session_id":"abc"}`, stub, false, "LOREMASON_SESSION=  ")
	if want := "loremason: this session's initiative is abc.\n"; out != want {
		t.Errorf("blank inherited: %q, want %q", out, want)
	}
	out, _ = runHookWith(t, `{}`, stub, false, "CLAUDE_CODE_SESSION_ID=bad id")
	if out != noID {
		t.Errorf("unsafe CLAUDE_CODE_SESSION_ID: %q, want %q", out, noID)
	}
	out, _ = runHookWith(t, `{"session_id":"abc"}`, stub, false, "LOREMASON_SESSION=bad id")
	if want := "loremason: LOREMASON_SESSION from the shell isn't a usable session ID, and mason will use it anyway; unset it to use this session.\n"; out != want {
		t.Errorf("unsafe inherited: %q, want %q", out, want)
	}
}

func TestHookContextLineIsOneLineWhateverTheInitiative(t *testing.T) {
	out, _ := runHookWith(t, `{"session_id":"abc"}`, `printf '%s\n%s\n' 'x\c' 'second line'`, false)
	if want := "loremason: this session's initiative is x\\c.\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
}

// TestHookNamesTheInitiativeEndToEnd runs the hook against the real mason,
// built here, in workspaces of its own: a bound activity, another session, and
// no usable session id.
func TestHookNamesTheInitiativeEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go")
	}
	script, err := filepath.Abs("../../plugins/core/hooks/session-start")
	if err != nil {
		t.Fatal(err)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	bin := t.TempDir()
	mason := filepath.Join(bin, "mason")
	build := exec.Command("go", "build", "-ldflags", "-X github.com/andycondon/loremason/internal/version.Loremason="+testws.Version, "-o", mason, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, name := range []string{"cat", "tr", "sed", "head", "printf", "env"} {
		if target, err := exec.LookPath(name); err == nil {
			if err := os.Symlink(target, filepath.Join(bin, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	hook := func(t *testing.T, root, stdin string, env ...string) string {
		t.Helper()
		cmd := exec.Command(sh, script)
		cmd.Stdin = strings.NewReader(stdin)
		cmd.Env = append([]string{"PATH=" + bin, "LOREMASON_WORKSPACE=" + root}, env...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("hook failed (must always exit 0): %v", err)
		}
		return string(out)
	}
	records := map[string]string{
		"initiative/" + sessionIni + ".md": "---\nid: " + sessionIni + "\ntitle: Search\nslug: search\nstatus: active\ncreated: 2026-11-22\n---\n\nBody.\n",
	}
	const none = "loremason: no initiative for this session yet; name one with mason session <slug>.\n"
	const named = "loremason: this session's initiative is search.\n"

	t.Run("bound activity", func(t *testing.T) {
		w := newWorkspace(t, records)
		bind := exec.Command(mason, "session", "search")
		bind.Env = []string{"LOREMASON_WORKSPACE=" + w.Root, "LOREMASON_SESSION=abc"}
		if out, err := bind.CombinedOutput(); err != nil {
			t.Fatalf("mason session: %v\n%s", err, out)
		}
		if got := hook(t, w.Root, `{"session_id":"abc"}`); got != named {
			t.Errorf("got %q, want %q", got, named)
		}
		if got := hook(t, w.Root, `{"session_id":"xyz"}`); got != none {
			t.Errorf("another session: got %q, want %q", got, none)
		}
	})
	t.Run("inherited session", func(t *testing.T) {
		w := newWorkspace(t, records)
		bind := exec.Command(mason, "session", "search")
		bind.Env = []string{"LOREMASON_WORKSPACE=" + w.Root, "LOREMASON_SESSION=abc"}
		if out, err := bind.CombinedOutput(); err != nil {
			t.Fatalf("mason session: %v\n%s", err, out)
		}
		// No ID in the input: the inherited session is the one mason uses.
		if got := hook(t, w.Root, `{}`, "LOREMASON_SESSION=abc"); got != named {
			t.Errorf("got %q, want %q", got, named)
		}
	})
	t.Run("session from CLAUDE_CODE_SESSION_ID", func(t *testing.T) {
		w := newWorkspace(t, records)
		bind := exec.Command(mason, "session", "search")
		bind.Env = []string{"LOREMASON_WORKSPACE=" + w.Root, "CLAUDE_CODE_SESSION_ID=abc"}
		if out, err := bind.CombinedOutput(); err != nil {
			t.Fatalf("mason session: %v\n%s", err, out)
		}
		if got := hook(t, w.Root, `{"session_id":"abc"}`); got != named {
			t.Errorf("got %q, want %q", got, named)
		}
	})
	t.Run("no session ID", func(t *testing.T) {
		w := newWorkspace(t, records)
		if got := hook(t, w.Root, `{}`); got != noID {
			t.Errorf("got %q, want %q", got, noID)
		}
	})
}

// taskWorkspace makes a folder marked as a workspace, holding a task record.
func taskWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".loremason"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "graph", "task"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "graph", "task", "task_abc123.md"), []byte("---\nid: task_abc123\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestHookNamesNoPackPlugin runs the hook where it once named the foreman and
// sparky plugins: a workspace with a task record, and a claude whose plugin
// list holds the core alone. The hook prints only its own line, with mason on
// PATH or without it.
func TestHookNamesNoPackPlugin(t *testing.T) {
	const noInitiative = "loremason: no initiative for this session yet; name one with mason session <slug>.\n"
	const missingMason = "loremason: the mason command is not on PATH; install mason and sparky with: go install github.com/andycondon/loremason/cmd/...@latest\n"
	const coreAlone = `echo '[{"id":"loremason@loremason","scope":"user","enabled":true}]'`
	for _, tc := range []struct {
		name  string
		mason string
		want  string
	}{
		{"mason on PATH", "exit 0", noInitiative},
		{"mason missing", "", missingMason},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, _ := hookRun{stdin: `{"session_id":"abc"}`, mason: tc.mason, claude: coreAlone, workspace: taskWorkspace(t)}.run(t)
			assert.Equal(t, tc.want, out)
			assert.NotContains(t, out, "foreman@")
			assert.NotContains(t, out, "sparky@")
		})
	}
}
