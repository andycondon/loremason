package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/session"
)

// initEnv isolates an init test from the caller's environment.
func initEnv(t *testing.T) {
	t.Helper()
	useVersion(t, "test")
	for _, v := range append([]string{"LOREMASON_WORKSPACE"}, session.EnvVars...) {
		t.Setenv(v, "")
	}
}

func TestInitHere(t *testing.T) {
	initEnv(t)
	t.Chdir(t.TempDir())
	code, out, errOut := mason("init")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.HasPrefix(out, "created a workspace in ") || !strings.HasSuffix(out, "next: mason new initiative --title \"…\", then mason sync\n") || strings.Contains(out, "cd ") {
		t.Errorf("stdout %q", out)
	}
	cfg, err := os.ReadFile(".loremason/config.yaml")
	if err != nil || string(cfg) != "version: test\n" {
		t.Errorf("config %q, %v", cfg, err)
	}
	code, out, errOut = mason("validate")
	if code != 0 || out != "0 records: 0 errors, 0 warnings\n" {
		t.Errorf("validate: exit %d, stdout %q, stderr %q", code, out, errOut)
	}

	t.Chdir(t.TempDir())
	code, out, _ = mason("init", ".")
	if code != 0 || strings.Contains(out, "cd ") {
		t.Errorf("init .: exit %d, stdout %q", code, out)
	}
}

func TestInitNamedFolder(t *testing.T) {
	initEnv(t)
	t.Chdir(t.TempDir())
	t.Setenv("LOREMASON_WORKSPACE", "/nowhere")
	code, out, errOut := mason("init", "a/new")
	if code != 0 || !strings.Contains(errOut, "LOREMASON_WORKSPACE is set to /nowhere") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "next: cd a/new && mason new initiative") {
		t.Errorf("stdout %q", out)
	}
	if _, err := os.Stat("a/new/.loremason/config.yaml"); err != nil {
		t.Error(err)
	}
}

func TestInitRefusesAWorkspace(t *testing.T) {
	w := newWorkspace(t, nil)
	useVersion(t, "test")
	path := filepath.Join(w.Root, ".loremason", "config.yaml")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := mason("init", w.Root)
	if code != 2 || out != "" {
		t.Errorf("exit %d, stdout %q", code, out)
	}
	for _, want := range []string{w.Root, "already a workspace", "see `mason init --help`"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr %q lacks %q", errOut, want)
		}
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(before) {
		t.Errorf("config changed to %q", after)
	}
}

func TestInitInsideAWorkspace(t *testing.T) {
	w := newWorkspace(t, nil)
	useVersion(t, "test")
	inner := filepath.Join(w.Root, "sub")
	code, _, errOut := mason("init", inner)
	if code != 2 || !strings.Contains(errOut, w.Root) || !strings.Contains(errOut, "pass --nested to create it anyway") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if _, err := os.Stat(inner); !os.IsNotExist(err) {
		t.Errorf("inner exists: %v", err)
	}
	code, _, errOut = mason("init", inner, "--nested")
	if code != 0 {
		t.Errorf("--nested: exit %d, stderr %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(inner, ".loremason", "config.yaml")); err != nil {
		t.Error(err)
	}
}

func TestInitAroundAWorkspace(t *testing.T) {
	initEnv(t)
	useVersion(t, "test")
	dir := t.TempDir()
	in := filepath.Join(dir, "sub")
	os.MkdirAll(filepath.Join(in, ".loremason"), 0o755)
	code, _, errOut := mason("init", dir)
	if code != 2 || !strings.Contains(errOut, in) || !strings.Contains(errOut, "pass --nested to create it anyway") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	code, _, errOut = mason("init", dir, "--nested")
	if code != 0 {
		t.Errorf("--nested: exit %d, stderr %q", code, errOut)
	}
}

func TestInitRefusesAnEmptyFolder(t *testing.T) {
	initEnv(t)
	t.Chdir(t.TempDir())
	code, out, errOut := mason("init", "")
	if code != 2 || out != "" || !strings.Contains(errOut, "the folder can't be empty") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if got, _ := os.ReadDir("."); len(got) != 0 {
		t.Errorf("something was written: %v", got)
	}
}

func TestInitHintQuotesAndCleans(t *testing.T) {
	initEnv(t)
	t.Chdir(t.TempDir())
	code, out, errOut := mason("init", "my ws")
	if code != 0 || !strings.Contains(out, "cd 'my ws' && ") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	code, out, errOut = mason("init", "it's")
	if code != 0 || !strings.Contains(out, `cd 'it'\''s' && `) {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	code, out, errOut = mason("init", "h/i/../j")
	if code != 0 || !strings.Contains(out, "cd h/j && ") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestInitRefusesAFileInTheWay(t *testing.T) {
	initEnv(t)
	t.Chdir(t.TempDir())
	os.WriteFile("f", []byte("x"), 0o644)
	code, out, errOut := mason("init", "f")
	if code != 2 || out != "" || !strings.Contains(errOut, "not a folder") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if data, _ := os.ReadFile("f"); string(data) != "x" {
		t.Errorf("file changed to %q", data)
	}
}

func TestInitWarnsWhenTheEnvPointsElsewhere(t *testing.T) {
	initEnv(t)
	t.Chdir(t.TempDir())
	other := t.TempDir()
	t.Setenv("LOREMASON_WORKSPACE", other)
	code, _, errOut := mason("init", "ws")
	want := "LOREMASON_WORKSPACE is set to " + other + ", so other commands will use that workspace, not this one"
	if code != 0 || !strings.Contains(errOut, want) {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	// Set to the new root itself: no warning.
	root, _ := filepath.Abs("same")
	t.Setenv("LOREMASON_WORKSPACE", root)
	code, _, errOut = mason("init", "same")
	if code != 0 || errOut != "" {
		t.Errorf("same root: exit %d, stderr %q", code, errOut)
	}
	// Unset: no warning (TestInitHere also checks this).
	t.Setenv("LOREMASON_WORKSPACE", "")
	code, _, errOut = mason("init", "unset")
	if code != 0 || errOut != "" {
		t.Errorf("unset: exit %d, stderr %q", code, errOut)
	}
}
