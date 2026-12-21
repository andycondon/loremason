package toolsettest_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/andycondon/loremason/packs/foreman/toolset/toolsettest"
)

func TestFakeMeetsTheInstallerContract(t *testing.T) {
	fake := &toolsettest.Installer{Fail: map[string]error{"bad": errors.New("no")}}
	toolsettest.InstallerContract(t, fake, toolset.Toolset{Name: "good"}, toolset.Toolset{Name: "bad"})
	assert.Equal(t, []string{"good"}, fake.Installed)
}

func TestFakeMeetsTheRunnerContract(t *testing.T) {
	fake := &toolsettest.Runner{Block: true}
	toolsettest.RunnerContract(t, fake, "sleep 30")
	assert.Equal(t, []toolset.Command{"sleep 30"}, fake.Ran)
}
