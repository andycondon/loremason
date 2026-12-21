package toolset_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/internal/workspace"
	"github.com/andycondon/loremason/packs/foreman/toolset"
	"github.com/andycondon/loremason/packs/foreman/toolset/toolsettest"
)

func listing(names ...string) []workspace.ToolsetUse {
	var out []workspace.ToolsetUse
	for _, n := range names {
		out = append(out, workspace.ToolsetUse{Toolset: n, Paths: []string{"."}})
	}
	return out
}

// resolved resolves each product's listing against c, ignoring faults.
func resolved(c toolset.Catalogue, listed map[string][]workspace.ToolsetUse) []toolset.Product {
	var out []toolset.Product
	for _, id := range slices.Sorted(maps.Keys(listed)) {
		p, _ := toolset.Resolve(id, listed[id], c)
		out = append(out, p)
	}
	return out
}

func TestInstallAllInstallsEachListedToolset(t *testing.T) {
	c := catalogue(t, kit(t, "alpha"), kit(t, "beta"))
	fake := &toolsettest.Installer{}
	r := toolset.InstallAll(context.Background(), resolved(c, map[string][]workspace.ToolsetUse{"iot": listing("alpha"), "web": listing("beta")}), c, fake)
	assert.Equal(t, []string{"alpha", "beta"}, fake.Installed)
	assert.Equal(t, []string{"alpha", "beta"}, r.Installed)
	assert.True(t, r.OK())
}

func TestInstallAllNamesAToolsetItCannotInstallAndKeepsTheOthers(t *testing.T) {
	c := catalogue(t, kit(t, "alpha"), kit(t, "beta"))
	fake := &toolsettest.Installer{Fail: map[string]error{"alpha": errors.New("no network")}}
	r := toolset.InstallAll(context.Background(), resolved(c, map[string][]workspace.ToolsetUse{"web": listing("alpha", "beta"), "iot": listing("alpha")}), c, fake)
	require.Len(t, r.Missing, 1)
	m := r.Missing[0]
	assert.Equal(t, "alpha", m.Toolset)
	assert.Equal(t, []string{"iot", "web"}, m.Products)
	assert.Equal(t, "alpha: no network", m.Reason)
	assert.Equal(t, "alpha: no network (listed by iot, web)", m.String())
	assert.Equal(t, []string{"beta"}, r.Installed)
	assert.False(t, r.OK())
}

func TestInstallAllNamesEveryMissingToolset(t *testing.T) {
	c := catalogue(t, kit(t, "alpha"))
	fake := &toolsettest.Installer{Fail: map[string]error{"alpha": errors.New("boom")}}
	r := toolset.InstallAll(context.Background(), resolved(c, map[string][]workspace.ToolsetUse{"iot": listing("nope", "alpha")}), c, fake)
	require.Len(t, r.Missing, 2)
	assert.Equal(t, "alpha", r.Missing[0].Toolset)
	assert.Equal(t, "nope", r.Missing[1].Toolset)
	assert.Contains(t, r.Missing[1].Reason, "foreman ships no toolset named nope; it ships:")
	assert.NotContains(t, fake.Installed, "nope")
	assert.False(t, r.OK())
}
