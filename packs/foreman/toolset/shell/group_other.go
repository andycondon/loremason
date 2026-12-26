//go:build !unix

package shell

import "os/exec"

// ownGroup does nothing here: there only sh is killed, without a grace period,
// and the function it returns has nothing to wait for.
func ownGroup(*exec.Cmd) (wait func()) { return func() {} }
