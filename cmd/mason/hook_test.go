package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/testws"
)

// runHook runs hooks/session-start with stdin and a PATH holding only sh's
// tools (plus mason when withMason is set). It returns stdout and the text
// written to the env file ("" when nothing was written).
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
	script, err := filepath.Abs("../../hooks/session-start")
	if err != nil {
		t.Fatal(err)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	// A PATH of one directory: symlinks to the tools the script uses, and mason only if asked.
	bin := t.TempDir()
	if stub != "" {
		if err := os.WriteFile(filepath.Join(bin, "mason"), []byte("#!"+sh+"\n"+stub+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"cat", "tr", "sed", "printf", "env"} {
		target, err := exec.LookPath(name)
		if err != nil {
			continue // printf is a shell builtin on some systems
		}
		if err := os.Symlink(target, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	envFile := filepath.Join(t.TempDir(), "env")
	cmd := exec.Command(sh, script)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append([]string{"PATH=" + bin}, extraEnv...)
	if setEnvFile {
		cmd.Env = append(cmd.Env, "CLAUDE_ENV_FILE="+envFile)
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("hook failed (must always exit 0): %v", err)
	}
	written, _ := os.ReadFile(envFile)
	return string(out), string(written)
}

func TestHookWritesValidSessionID(t *testing.T) {
	_, got := runHook(t, `{"session_id":"abc-123_DEF","source":"startup"}`, true, true)
	if want := "export LOREMASON_SESSION=abc-123_DEF\n"; got != want {
		t.Errorf("env file = %q, want %q", got, want)
	}
}

func TestHookReadsPrettyPrintedJSON(t *testing.T) {
	_, got := runHook(t, "{\n  \"session_id\": \"abc-123_DEF\",\n  \"source\": \"startup\"\n}\n", true, true)
	if want := "export LOREMASON_SESSION=abc-123_DEF\n"; got != want {
		t.Errorf("env file = %q, want %q", got, want)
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
			_, got := runHook(t, stdin, true, true)
			if got != "" {
				t.Errorf("env file = %q, want nothing written", got)
			}
		})
	}
}

func TestHookWithoutEnvFileWritesNothing(t *testing.T) {
	out, got := runHook(t, `{"session_id":"abc"}`, true, false)
	if got != "" {
		t.Errorf("env file = %q, want nothing", got)
	}
	if out == "" {
		t.Error("the context line should still print")
	}
}

func TestHookContextLine(t *testing.T) {
	out, _ := runHook(t, `{"session_id":"abc"}`, false, true)
	if !strings.Contains(out, "not on PATH") || !strings.Contains(out, "go install github.com/andycondon/loremason/cmd/mason@latest") {
		t.Errorf("mason missing: %q", out)
	}
	const hint = "loremason: no initiative for this session yet; name one with mason session <slug>.\n"
	out, _ = runHook(t, `{"session_id":"abc"}`, true, true)
	if out != hint {
		t.Errorf("no initiative: %q", out)
	}
	// mason is asked about this session, by id, and its answer is named.
	out, _ = runHookWith(t, `{"session_id":"abc"}`, `[ "$1" = session ] && [ "$LOREMASON_SESSION" = abc ] && echo "my-init  (activity)"`, true)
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
	_, got := runHook(t, `{"session_id":"abc","nested":{"session_id":"evil"}}`, true, true)
	if want := "export LOREMASON_SESSION=abc\n"; got != want {
		t.Errorf("env file = %q, want %q", got, want)
	}
}

func TestHookRefusesNonASCIIInAnyLocale(t *testing.T) {
	for _, loc := range []string{"LC_ALL=en_US.UTF-8", "LC_ALL=C", "LANG=en_US.UTF-8"} {
		_, got := runHook(t, `{"session_id":"abcé"}`, true, true, loc)
		if got != "" {
			t.Errorf("%s: wrote %q", loc, got)
		}
	}
}

func TestHookContextLineIsOneLineWhateverTheInitiative(t *testing.T) {
	out, _ := runHookWith(t, `{}`, `printf '%s\n%s\n' 'x\c  (activity)' 'second line'`, false)
	if want := "loremason: this session's initiative is x\\c.\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
}

// TestHookNamesTheInitiativeEndToEnd runs the hook against the real mason,
// built here, in workspaces of its own: a bound activity, the variable alone
// with no usable session id, and neither.
func TestHookNamesTheInitiativeEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go")
	}
	script, err := filepath.Abs("../../hooks/session-start")
	if err != nil {
		t.Fatal(err)
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	bin := t.TempDir()
	mason := filepath.Join(bin, "mason")
	build := exec.Command("go", "build", "-ldflags", "-X main.Version="+testws.Version, "-o", mason, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, name := range []string{"cat", "tr", "sed", "printf", "env"} {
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
		if got := hook(t, w.Root, `{}`, "LOREMASON_SESSION=abc"); got != none {
			t.Errorf("got %q, want %q", got, none)
		}
	})
	t.Run("variable only", func(t *testing.T) {
		w := newWorkspace(t, records)
		if got := hook(t, w.Root, `{}`, "LOREMASON_INITIATIVE=search"); got != named {
			t.Errorf("got %q, want %q", got, named)
		}
	})
	t.Run("none", func(t *testing.T) {
		w := newWorkspace(t, records)
		if got := hook(t, w.Root, `{}`); got != none {
			t.Errorf("got %q, want %q", got, none)
		}
	})
}

// A session ID inherited from the parent shell is not this session's: with no
// usable ID in the input, mason runs with LOREMASON_SESSION unset.
func TestHookIgnoresAnInheritedSessionWithoutAnID(t *testing.T) {
	stub := `[ -z "${LOREMASON_SESSION+set}" ] && echo "my-init  (LOREMASON_INITIATIVE)"`
	want := "loremason: this session's initiative is my-init.\n"
	if out, _ := runHookWith(t, `{}`, stub, false, "LOREMASON_SESSION=stale"); out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
	if out, _ := runHookWith(t, `{"session_id":"bad id"}`, stub, false, "LOREMASON_SESSION=stale"); out != want {
		t.Errorf("unsafe id: out = %q, want %q", out, want)
	}
}
