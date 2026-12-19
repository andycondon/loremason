package main

import (
	"strings"
	"testing"
)

func TestEnvironmentErrorsExitTwoWithoutAPointerToHelp(t *testing.T) {
	twoInitiatives(t)
	t.Setenv("LOREMASON_SESSION", "a\nb")
	for _, args := range [][]string{{"session"}, {"where"}, {"new", "finding", "--title", "X"}, {"new", "initiative", "--title", "Y"}} {
		code, _, errOut := mason(args...)
		if code != 2 || strings.Contains(errOut, "--help") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
}
