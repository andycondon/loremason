//go:build slow

package shell_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/andycondon/loremason/packs/foreman/toolset/shell"
	"github.com/andycondon/loremason/packs/foreman/toolset/toolsettest"
)

// helperEnv makes this test binary act as the helper program it names:
//   - "parent" starts a process in a group of its own and stops it on SIGTERM;
//   - "runner" runs commandEnv with a Runner, stops it on SIGTERM and exits.
const (
	helperEnv  = "SHELL_TEST_HELPER"
	commandEnv = "SHELL_TEST_COMMAND"
)

func TestMain(m *testing.M) {
	switch os.Getenv(helperEnv) {
	case "parent":
		os.Exit(parent())
	case "runner":
		os.Exit(runner())
	}
	os.Exit(m.Run())
}

// parent prints its child's process ID once it is ready for SIGTERM.
func parent() int {
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	child := exec.Command("sleep", "30")
	child.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := child.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(child.Process.Pid)
	<-term
	_ = child.Process.Kill()
	_ = child.Wait()
	return 0
}

// runner exits 0 when Run's error says the context ended. Exiting as soon as
// Run returns, as foreman does, takes with it anything Run left to do later.
func runner() int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	// An *os.File for output, so os/exec doesn't wait for what holds it.
	err := shell.Runner{Stdout: os.Stdout}.Run(ctx, toolset.Command(os.Getenv(commandEnv)))
	if !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// startHelper starts the named helper and returns it with the process ID on
// the first line of its output, which is killed when the test ends.
func startHelper(ctx context.Context, t *testing.T, name string, command toolset.Command) (*exec.Cmd, int) {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(os.Environ(), helperEnv+"="+name, commandEnv+"="+string(command))
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	line, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	require.NoError(t, err)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	return cmd, pid
}

// requireGone waits for the process to be gone: signalling it then fails. The
// bound only keeps a failure from hanging the run.
func requireGone(t *testing.T, pid int) {
	t.Helper()
	require.Eventually(t, func() bool { return syscall.Kill(pid, 0) != nil }, 5*time.Second, 10*time.Millisecond)
}

func TestInstallerMeetsTheInstallerContract(t *testing.T) {
	t.Parallel()
	in := shell.Installer{Dir: t.TempDir(), Stdout: io.Discard, Stderr: io.Discard}
	works := toolset.Toolset{Name: "works", Install: "true"}
	fails := toolset.Toolset{Name: "fails", Install: "exit 3"}
	toolsettest.InstallerContract(t, in, works, fails)
	err := in.Install(context.Background(), fails)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "its install command failed: exit status 3")
}

func TestInstallerRunsInDirAndStreamsOutput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	in := shell.Installer{Dir: dir, Stdout: &stdout, Stderr: &stderr}
	require.NoError(t, in.Install(context.Background(), toolset.Toolset{Name: "pwd", Install: "pwd; echo oops >&2"}))
	want, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	// sh's pwd may print the folder through a symlink (/var on macOS), so
	// resolve what it printed too.
	got, err := filepath.EvalSymlinks(strings.TrimSpace(stdout.String()))
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, "oops\n", stderr.String())
}

func TestRunnerMeetsTheRunnerContract(t *testing.T) {
	t.Parallel()
	toolsettest.RunnerContract(t, shell.Runner{Dir: t.TempDir()}, "sleep 30")
}

func TestRunnerStopsTheProcessGroup(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := shell.Runner{Dir: dir}.Run(ctx, "sleep 30 & echo $! > pid; wait")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	raw, err := os.ReadFile(filepath.Join(dir, "pid"))
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	require.NoError(t, err)
	// Wait on the event itself: the child is gone once signalling it fails.
	// The bound only keeps a failure from hanging the run.
	require.Eventually(t, func() bool { return syscall.Kill(pid, 0) != nil }, 5*time.Second, 10*time.Millisecond)
}

func TestRunnerLetsTheCommandStopWhatItStarted(t *testing.T) {
	t.Parallel()
	exe, err := os.Executable()
	require.NoError(t, err)
	out, in, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = out.Close(), in.Close() })
	// The "true" keeps sh running beside the program, so sh dies at SIGTERM
	// while the program is still stopping its child.
	r := shell.Runner{Env: append(os.Environ(), helperEnv+"=parent", "PARENT="+exe), Stdout: in}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx, `"$PARENT"; true`) }()
	// The deadline only keeps a failure from hanging the run.
	require.NoError(t, out.SetReadDeadline(time.Now().Add(10*time.Second)))
	line, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err)
	child, err := strconv.Atoi(strings.TrimSpace(line))
	require.NoError(t, err)
	t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })
	group, err := syscall.Getpgid(child)
	require.NoError(t, err)
	require.Equal(t, child, group, "the child leads a group of its own")
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
	requireGone(t, child)
}

func TestRunnerKillsWhatIgnoresSIGTERM(t *testing.T) {
	t.Parallel()
	// The bound only keeps a failure from hanging the run.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd, pid := startHelper(ctx, t, "runner", `sh -c 'trap "" TERM; echo $$; exec sleep 30' & wait`)
	require.NoError(t, cmd.Process.Signal(syscall.SIGTERM))
	require.NoError(t, cmd.Wait(), "Run's error wraps ctx.Err()")
	requireGone(t, pid)
}
