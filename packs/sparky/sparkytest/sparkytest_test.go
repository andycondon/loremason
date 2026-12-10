package sparkytest

import (
	"testing"

	"github.com/andycondon/loremason/internal/testws/coretypes"
)

func TestRegistryHoldsChainAndTheCore(t *testing.T) {
	reg := Registry(t)
	chain, ok := reg.Types["chain"]
	if !ok || chain.Origin.Pack != "sparky" {
		t.Fatalf("chain = %+v, want a type from the sparky pack", chain)
	}
	core := coretypes.Registry()
	for _, name := range core.Names() {
		typ, ok := reg.Types[name]
		if !ok || !typ.Origin.Core() {
			t.Errorf("%s: want a core type, got %+v", name, typ)
		}
	}
	if len(reg.Types) != len(core.Types)+1 {
		t.Errorf("%d types, want the core's %d and chain", len(reg.Types), len(core.Types))
	}
}
