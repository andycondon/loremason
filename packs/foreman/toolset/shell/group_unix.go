//go:build unix

package shell

import (
	"errors"
	"os/exec"
	"syscall"
	"time"
)

// ownGroup puts the command in its own process group and makes cancelling it
// send the whole group SIGTERM, so the command can stop what it started, then
// SIGKILL what is left of the group after grace. A process in another group
// stops only if its parent stops it.
//
// The caller calls the function it returns once cmd has run: after a
// cancellation it returns when the group is gone or has been sent SIGKILL,
// and otherwise at once, signalling nothing.
func ownGroup(cmd *exec.Cmd) (wait func()) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// stopped is set by Cancel, which os/exec finishes before cmd.Wait returns.
	var stopped chan struct{}
	cmd.Cancel = func() error {
		group := -cmd.Process.Pid
		err := syscall.Kill(group, syscall.SIGTERM)
		stopped = make(chan struct{})
		// Not left to wait: cmd.Wait can be held up by what the group's
		// processes keep open, and the SIGKILL mustn't wait for it.
		go killAfterGrace(group, stopped)
		return err
	}
	return func() {
		if stopped != nil {
			<-stopped
		}
	}
}

// killAfterGrace closes done once the process group is gone, or once grace has
// passed and it has sent the group SIGKILL.
func killAfterGrace(group int, done chan<- struct{}) {
	defer close(done)
	expired := time.After(grace)
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for !errors.Is(syscall.Kill(group, 0), syscall.ESRCH) {
		select {
		case <-expired:
			_ = syscall.Kill(group, syscall.SIGKILL) // it may have just gone
			return
		case <-poll.C:
		}
	}
}
