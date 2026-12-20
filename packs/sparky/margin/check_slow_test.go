//go:build slow

package margin

import (
	"testing"

	"github.com/andycondon/loremason/internal/slowtest"
)

func TestCheckReadsOnlyRecords(t *testing.T) {
	t.Parallel()
	deps := slowtest.GoDeps(t)
	if len(deps) == 0 {
		t.Fatal("go list printed no packages")
	}
	forbidden := map[string]bool{
		"net": true, "net/http": true, "os/exec": true,
		"github.com/andycondon/loremason/packs/foreman":            true,
		"github.com/andycondon/loremason/packs/foreman/tracker":    true,
		"github.com/andycondon/loremason/packs/foreman/issues":     true,
		"github.com/andycondon/loremason/packs/foreman/issuecache": true,
		"github.com/andycondon/loremason/internal/index":           true,
	}
	for _, d := range deps {
		if forbidden[d] {
			t.Errorf("packs/sparky/margin depends on %s", d)
		}
	}
}
