package graph

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/record"
)

// TestLinkStateRoundTrip reads each link form with readLink and writes it
// back with Out; key order is fixed: to, rev, fp, acked, via.
func TestLinkStateRoundTrip(t *testing.T) {
	const fp = `"fp1:536221e3130c"`
	for _, c := range []struct {
		name, in, want string
		pinned         bool
	}{
		{"bare", `old/B-1`, `old/B-1`, false},
		{"to alone", `{to: old/B-1}`, `old/B-1`, false},
		{"pin", `{to: old/B-1, rev: 2, fp: ` + fp + `}`, `{to: old/B-1, rev: 2, fp: ` + fp + `}`, true},
		{"pin and via", `{to: old/B-1, rev: 2, fp: ` + fp + `, via: ev_m3q8vb}`, `{to: old/B-1, rev: 2, fp: ` + fp + `, via: ev_m3q8vb}`, true},
		{"acked", `{to: old/B-1, acked: ` + fp + `}`, `{to: old/B-1, acked: ` + fp + `}`, false},
		{"acked and via", `{to: old/B-1, acked: ` + fp + `, via: ev_m3q8vb}`, `{to: old/B-1, acked: ` + fp + `, via: ev_m3q8vb}`, false},
		{"pin, acked and via", `{to: old/B-1, rev: 2, fp: ` + fp + `, via: ev_m3q8vb, acked: ` + fp + `}`, `{to: old/B-1, rev: 2, fp: ` + fp + `, acked: ` + fp + `, via: ev_m3q8vb}`, true},
		{"via alone", `{to: old/B-1, via: ev_m3q8vb}`, `old/B-1`, false},
		{"bad via is dropped", `{to: old/B-1, rev: 2, fp: ` + fp + `, via: not a ref}`, `{to: old/B-1, rev: 2, fp: ` + fp + `}`, true},
		{"rev alone", `{to: old/B-1, rev: 2}`, `{to: old/B-1, rev: 2, fp: "` + fingerprint.FP{}.String() + `"}`, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := load(t,
				file("bel_7k3m9q"),
				file("ev_m3q8vb"),
				file("task_9w4hzd", "relies_on:", "  - "+strings.ReplaceAll(c.in, "old/B-1", "bel_7k3m9q")),
			)
			var s LinkState
			for _, e := range g.Edges {
				if e.Name == "relies_on" {
					s = e.State
				}
			}
			if (s.Pin != nil) != c.pinned {
				t.Errorf("pin set = %v, want %v", s.Pin != nil, c.pinned)
			}
			if got := record.Render("x", s.Out("old/B-1")); got != "x: "+c.want+"\n" {
				t.Errorf("got %q, want %q", got, "x: "+c.want+"\n")
			}
		})
	}
}
