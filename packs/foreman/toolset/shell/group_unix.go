//go:build unix

package shell

import (
	"os/exec"
	"syscall"
)

// ownGroup puts the command in its own process group and makes cancelling it
// kill the whole group, so the processes the command started stop too.
func ownGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
