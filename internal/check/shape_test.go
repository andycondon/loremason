package check

import (
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/andycondon/loremason/internal/record"
)

// No shipped schema has a list with a minimum above one, so the wording for
// a list short of its minimum, and a maximum above one, is pinned here.
func TestExplainListLengths(t *testing.T) {
	at := failure{at: record.Path{"part_of"}}
	for _, c := range []struct {
		kind jsonschema.ErrorKind
		want string
	}{
		{&kind.MinItems{Got: 0, Want: 1}, "`part_of` is empty; it needs at least 1 item"},
		{&kind.MinItems{Got: 0, Want: 2}, "`part_of` is empty; it needs at least 2 items"},
		{&kind.MinItems{Got: 1, Want: 2}, "`part_of` has 1 item; it needs at least 2 items"},
		{&kind.MaxItems{Got: 2, Want: 1}, "`part_of` has 2 items; it takes at most 1 item"},
		{&kind.MaxItems{Got: 4, Want: 3}, "`part_of` has 4 items; it takes at most 3 items"},
	} {
		if got := explain(at, c.kind); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
