// Package toolsettest is a stand-in Installer for tests, which records each
// toolset it installs and fails on demand, so no test runs an install command.
// It also holds the contract every Installer meets. Only tests import it.
package toolsettest

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// Installer installs from memory: it fails a toolset named in Fail and
// records each other one in Installed.
type Installer struct {
	// Fail holds, by toolset name, the error that install gives.
	Fail map[string]error
	// Installed are the names of the toolsets installed, in call order.
	Installed []string
}

// Install fails with the toolset's name and its Fail error, or records it.
func (i *Installer) Install(_ context.Context, t toolset.Toolset) error {
	if err, ok := i.Fail[t.Name]; ok {
		return fmt.Errorf("%s: %w", t.Name, err)
	}
	i.Installed = append(i.Installed, t.Name)
	return nil
}

// InstallerContract is the test every Installer meets: it installs the
// toolset that works, and fails the one that fails with an error naming it.
func InstallerContract(t *testing.T, in toolset.Installer, works, fails toolset.Toolset) {
	t.Helper()
	require.NoError(t, in.Install(context.Background(), works))
	err := in.Install(context.Background(), fails)
	require.Error(t, err)
	assert.Contains(t, err.Error(), fails.Name)
}
