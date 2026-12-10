package testws

import (
	"testing"

	"github.com/andycondon/loremason/internal/testws/coretypes"
)

func TestNewHoldsTheCoreTypes(t *testing.T) {
	if New(t, nil).Reg() != coretypes.Registry() {
		t.Error("New should hold coretypes.Registry()")
	}
}

func TestNewWithLoadsWithItsRegistry(t *testing.T) {
	reg := RenamedRegistry(t)
	w := NewWith(t, reg, map[string]string{"belief/bel_7k3m9q.md": Belief})
	if w.Reg() != reg {
		t.Error("Reg should be the registry given")
	}
	ty, err := reg.Find("belief")
	if err != nil {
		t.Fatal(err)
	}
	if got := w.Node("bel_7k3m9q").Kind; got != &ty.Kind {
		t.Error("the node's kind should be the given registry's")
	}
}
