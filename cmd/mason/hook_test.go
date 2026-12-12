package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/testws"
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
// mason when stub is "". It has no claude, so the plugin list can't be read
// and the hook prints no pack line.
func runHookWith(t *testing.T, stdin, stub string, setEnvFile bool, extraEnv ...string) (string, string) {
	t.Helper()
	out, written, _ := hookRun{stdin: stdin, mason: stub, envFile: setEnvFile, env: extraEnv}.run(t)
	return out, written
}

// hookRun is one run of the session-start hook. mason and claude are shell
// script stubs put on PATH; "" leaves the command off it. The hook runs in a
// temp folder (or dir) with LOREMASON_WORKSPACE set to workspace (or an empty
// temp folder), so it never walks up into a workspace around this checkout.
// shell is the shell that runs the hook (sh when ""), and stderr, when set,
// gets what the hook writes there.
type hookRun struct {
	stdin     string
	mason     string
	claude    string
	workspace string
	dir       string
	envFile   bool
	env       []string
	shell     string
	stderr    *strings.Builder
}

// hookTools are the commands the hook runs, linked onto its PATH.
var hookTools = []string{"cat", "tr", "sed", "head", "printf", "env", "mktemp", "sleep", "rm"}

// run runs the hook and returns its stdout, the text written to the env file
// ("" when nothing was written) and how long it took.
func (h hookRun) run(t *testing.T) (string, string, time.Duration) {
	t.Helper()
	script, err := filepath.Abs("../../plugins/core/hooks/session-start")
	if err != nil {
		t.Fatal(err)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	shell := sh
	if h.shell != "" {
		if shell, err = exec.LookPath(h.shell); err != nil {
			t.Skipf("no %s", h.shell)
		}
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
	dir := h.dir
	if dir == "" {
		dir = t.TempDir()
	}
	envFile := filepath.Join(t.TempDir(), "env")
	cmd := exec.Command(shell, script)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(h.stdin)
	cmd.Env = append([]string{"PATH=" + bin, "PWD=" + dir, "LOREMASON_WORKSPACE=" + ws}, h.env...)
	if h.envFile {
		cmd.Env = append(cmd.Env, "CLAUDE_ENV_FILE="+envFile)
	}
	if h.stderr != nil {
		cmd.Stderr = h.stderr
	}
	start := time.Now()
	out, err := cmd.Output()
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("hook failed (must always exit 0): %v", err)
	}
	written, _ := os.ReadFile(envFile)
	return string(out), string(written), elapsed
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

const packLine = "loremason: the task drafter, planner and implementer are in the foreman plugin now, and the design lens in sparky. To get them: claude plugin marketplace update loremason, then claude plugin install foreman@loremason (and sparky@loremason).\n"

// hookWorkspace makes a folder marked as a workspace, with a task record when
// withTask is set.
func hookWorkspace(t *testing.T, withTask bool) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".loremason"), 0o755); err != nil {
		t.Fatal(err)
	}
	if withTask {
		if err := os.MkdirAll(filepath.Join(root, "graph", "task"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "graph", "task", "task_abc123.md"), []byte("---\nid: task_abc123\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestHookNamesThePackPlugins runs the hook with a fake claude whose plugin
// list names the plugins installed.
func TestHookNamesThePackPlugins(t *testing.T) {
	const noInitiative = "loremason: no initiative for this session yet; name one with mason session <slug>.\n"
	const missingMason = "loremason: the mason command is not on PATH; install mason and sparky with: go install github.com/andycondon/loremason/cmd/...@latest\n"
	list := func(ids ...string) string {
		var items []string
		for _, id := range ids {
			items = append(items, `{"id": "`+id+`", "scope": "user", "enabled": true}`)
		}
		return "cat <<'JSON'\n[\n  " + strings.Join(items, ",\n  ") + "\n]\nJSON"
	}
	coreAlone := list("loremason@loremason")
	for _, tc := range []struct {
		name     string
		claude   string
		withTask bool
		mason    string
		want     string
	}{
		{"core alone", coreAlone, true, "exit 0", noInitiative + packLine},
		{"no tasks", coreAlone, false, "exit 0", noInitiative},
		{"foreman in", list("loremason@loremason", "foreman@loremason"), true, "exit 0", noInitiative},
		{"sparky in", list("sparky@loremason", "loremason@loremason"), true, "exit 0", noInitiative},
		{"list fails", "echo '[]'; exit 1", true, "exit 0", noInitiative},
		{"list isn't an array", "echo 'Error: not logged in'", true, "exit 0", noInitiative},
		{"no claude", "", true, "exit 0", noInitiative},
		{"mason missing", coreAlone, true, "", missingMason + packLine},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, _, _ := hookRun{stdin: `{"session_id":"abc"}`, mason: tc.mason, claude: tc.claude, workspace: hookWorkspace(t, tc.withTask)}.run(t)
			if out != tc.want {
				t.Errorf("out = %q, want %q", out, tc.want)
			}
		})
	}
}

// The pack line comes after every other line the hook can print, including
// the ones that end it early.
func TestHookPrintsThePackLineOnEveryPath(t *testing.T) {
	ws := hookWorkspace(t, true)
	claude := `echo '[{"id":"loremason@loremason"}]'`
	for name, env := range map[string][]string{
		"no session ID":      nil,
		"unusable inherited": {"LOREMASON_SESSION=bad id"},
	} {
		t.Run(name, func(t *testing.T) {
			stdin := `{}`
			if env != nil {
				stdin = `{"session_id":"abc"}`
			}
			out, _, _ := hookRun{stdin: stdin, mason: "exit 0", claude: claude, workspace: ws, env: env}.run(t)
			if !strings.HasSuffix(out, packLine) || strings.Count(out, "\n") != 2 {
				t.Errorf("out = %q, want one line and then the pack line", out)
			}
		})
	}
}

// With LOREMASON_WORKSPACE unset, the hook finds the workspace above the
// folder it runs in, as mason does.
func TestHookFindsTheWorkspaceAboveIt(t *testing.T) {
	ws := hookWorkspace(t, true)
	dir := filepath.Join(ws, "graph", "task")
	out, _, _ := hookRun{stdin: `{"session_id":"abc"}`, mason: "exit 0", claude: `echo '[{"id":"loremason@loremason"}]'`, workspace: ws, dir: dir, env: []string{"LOREMASON_WORKSPACE="}}.run(t)
	if !strings.HasSuffix(out, packLine) {
		t.Errorf("out = %q, want the pack line", out)
	}
	out, _, _ = hookRun{stdin: `{"session_id":"abc"}`, mason: "exit 0", claude: `echo '[{"id":"loremason@loremason"}]'`, workspace: ws, dir: t.TempDir(), env: []string{"LOREMASON_WORKSPACE="}}.run(t)
	if strings.Contains(out, packLine) {
		t.Errorf("outside any workspace: out = %q, want no pack line", out)
	}
}

// A plugin list that never finishes is given up on within the budget: no pack
// line, nothing on stderr, and the hook returns within a second, under each
// shell that may be /bin/sh (dash reports a killed job on stderr). The plain
// stub runs sleep as a child (no exec), so killing the stub leaves the sleep
// behind, holding the list's output open: a pipe there would keep the hook
// from returning. The others ignore SIGTERM, or take their time over it.
func TestHookGivesUpOnAHangingPluginList(t *testing.T) {
	const want = "loremason: no initiative for this session yet; name one with mason session <slug>.\n"
	for _, shell := range []string{"sh", "dash", "bash"} {
		for _, stub := range []string{
			"sleep 5",
			"trap '' TERM; sleep 5",
			"trap 'sleep 5; exit 1' TERM; sleep 10 & wait",
		} {
			t.Run(shell+"/"+stub, func(t *testing.T) {
				var stderr strings.Builder
				out, _, elapsed := hookRun{stdin: `{"session_id":"abc"}`, mason: "exit 0", claude: stub, workspace: hookWorkspace(t, true), shell: shell, stderr: &stderr}.run(t)
				if out != want {
					t.Errorf("out = %q, want %q", out, want)
				}
				if stderr.Len() > 0 {
					t.Errorf("stderr = %q, want nothing", stderr.String())
				}
				if elapsed >= time.Second {
					t.Errorf("the hook took %v, want under a second", elapsed)
				}
			})
		}
	}
}
