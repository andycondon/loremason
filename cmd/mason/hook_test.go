package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runHook runs hooks/session-start with stdin and a PATH holding only sh's
// tools (plus mason when withMason is set). It returns stdout and the text
// written to the env file ("" when nothing was written).
func runHook(t *testing.T, stdin string, withMason, setEnvFile bool, extraEnv ...string) (string, string) {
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
	tools := []string{"cat", "tr", "sed", "printf"}
	if withMason {
		tools = append(tools, "mason")
	}
	for _, name := range tools {
		target, err := exec.LookPath(name)
		if name == "mason" {
			target, err = exec.LookPath("true")
		}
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
	out, _ = runHook(t, `{"session_id":"abc"}`, true, true, "LOREMASON_INITIATIVE=my-init")
	if !strings.Contains(out, "initiative is my-init") || strings.Count(out, "\n") != 1 {
		t.Errorf("inherited initiative: %q", out)
	}
	out, _ = runHook(t, `{"session_id":"abc"}`, true, true)
	if !strings.Contains(out, "--initiative <slug>") || strings.Count(out, "\n") != 1 {
		t.Errorf("no initiative: %q", out)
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
	out, _ := runHook(t, `{}`, true, false, `LOREMASON_INITIATIVE=x\c`)
	if want := "loremason: this session's initiative is x\\c.\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
}
