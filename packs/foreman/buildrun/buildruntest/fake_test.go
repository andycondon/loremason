package buildruntest_test

import (
	"testing"

	"github.com/andycondon/loremason/packs/foreman/buildrun"
	"github.com/andycondon/loremason/packs/foreman/buildrun/buildruntest"
)

func TestFakeMeetsTheContract(t *testing.T) {
	buildruntest.Contract(t, func(t *testing.T) (buildruntest.Repo, buildrun.Path) {
		f := buildruntest.NewFake(buildrun.Path(t.TempDir()))
		f.Ignored = []string{"ignored.log"}
		return f, f.Root
	})
}
