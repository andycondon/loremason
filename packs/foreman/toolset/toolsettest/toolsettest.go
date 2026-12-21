// Package toolsettest is a stand-in toolset.Installer for tests, so no test
// runs an install command, and the contract every Installer meets. Only tests
// import it.
package toolsettest

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// Installer is a toolset.Installer that records what it installs and fails on
// demand. Set Fail before the calls; read Installed after they return.
type Installer struct {
	Fail      map[string]error // by toolset name, the error that install fails with
	Installed []string         // the names installed, in the order asked
}

// Install fails, naming the toolset, when Fail holds its name; otherwise it
// records the name.
func (i *Installer) Install(_ context.Context, t toolset.Toolset) error {
	if err, ok := i.Fail[t.Name]; ok {
		return fmt.Errorf("%s: %w", t.Name, err)
	}
	i.Installed = append(i.Installed, t.Name)
	return nil
}

// InstallerContract checks what every toolset.Installer does: installs a
// toolset it can, and fails with an error naming one it can't.
func InstallerContract(t *testing.T, in toolset.Installer, works, fails toolset.Toolset) {
	t.Helper()
	require.NoError(t, in.Install(context.Background(), works))
	err := in.Install(context.Background(), fails)
	require.Error(t, err)
	assert.Contains(t, err.Error(), fails.Name)
}
