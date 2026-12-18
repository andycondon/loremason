package main

import (
	"os"
	"strings"
	"testing"
)

// initEnv isolates an init test from the caller's environment.
func initEnv(t *testing.T) {
	t.Helper()
	useVersion(t, "test")
	for _, v := range append([]string{"LOREMASON_WORKSPACE"}, sessionEnvVars...) {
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
