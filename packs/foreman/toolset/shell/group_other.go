//go:build !unix

package shell

import "os/exec"

// ownGroup does nothing here: there only sh is killed.
func ownGroup(*exec.Cmd) {}
