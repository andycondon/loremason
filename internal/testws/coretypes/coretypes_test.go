package coretypes

import "testing"

func TestRegistryIsTheCoreAlone(t *testing.T) {
	reg := Registry()
	if reg != Registry() {
		t.Error("Registry should parse once")
	}
	if _, err := reg.Find("task"); err != nil {
		t.Fatal(err)
	}
	if len(reg.Types) == 0 {
		t.Fatal("no types")
	}
	for name, ty := range reg.Types {
		if !ty.Origin.Core() {
			t.Errorf("type %s is from %s, not the core", name, ty.Origin)
		}
	}
}
