package record

import (
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/splice"
)

func TestRewriteKeepsComments(t *testing.T) {
	r, errs := Parse([]byte(`---
flow: [a, b]   # on a flow list
single: a   # on a single value
block:   # on a block list
  # before an item
  - a   # after an item
---
`))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for field, want := range map[string]string{
		"flow":   "flow: # on a flow list\n  - a\n  - b\n",
		"single": "single:\n  - a # on a single value\n",
		"block":  "block: # on a block list\n  # before an item\n  - a # after an item\n",
	} {
		v, _ := r.Header.Get(field)
		var items []Out
		for _, item := range v.Items() {
			items = append(items, item.Out())
		}
		if got := v.Rewrite(List(items...)); got != want {
			t.Errorf("%s: got %q, want %q", field, got, want)
		}
	}
}

func TestRenderAndQuote(t *testing.T) {
	got := Render("revisions", List(BlockMap(KV{"rev", Int(1)}, KV{"date", Date("2026-11-22")}, KV{"fp", Quoted("fp1:3a9c0e1b77d2")}, KV{"claim", Str("it's: odd")})))
	want := "revisions:\n  - rev: 1\n    date: 2026-11-22\n    fp: \"fp1:3a9c0e1b77d2\"\n    claim: 'it''s: odd'\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	for in, want := range map[string]string{"plain": "plain", "a: b": "'a: b'", "2026-11-22": `"2026-11-22"`, "true": `"true"`} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
}

// A comment above or below a rewritten field stays in the file where it is,
// so the rewrite must not write it again.
func TestRewriteLeavesCommentsOutsideTheField(t *testing.T) {
	for name, field := range map[string]struct{ src, key string }{
		"above":                              {"# above\nsingle: a\nother: b\n", "single"},
		"below":                              {"single: a\n# below\n\nother: b\n", "single"},
		"below a flow list":                  {"flow: [a, b]\n# below\n\nother: b\n", "flow"},
		"below a block list":                 {"block:\n  - a\n  - b\n# below\n\nother: b\n", "block"},
		"indented below a list":              {"block:\n  - a\n  # below\n\nother: b\n", "block"},
		"below a list of maps, indented":     {"block:\n  - to: a\n    rev: 1\n    # below\nother: b\n", "block"},
		"below a list of two maps, indented": {"block:\n  - to: a\n  - to: b\n    rev: 1\n    # below\nother: b\n", "block"},
		"at the end of the file":             {"other: b\nblock:\n  - a\n  # below\n", "block"},
	} {
		t.Run(name, func(t *testing.T) {
			text := "---\n" + field.src + "---\n"
			r, errs := Parse([]byte(text))
			if len(errs) > 0 {
				t.Fatal(errs)
			}
			v, _ := r.Header.Get(field.key)
			var items []Out
			for _, item := range v.Items() {
				items = append(items, item.Out())
			}
			rewritten := v.Rewrite(List(items...))
			if len(items) == 1 {
				rewritten = v.Rewrite(items[0])
			}
			h, err := splice.Edit([]byte(text))
			if err != nil {
				t.Fatal(err)
			}
			h.Set(field.key, rewritten)
			got := string(h.Bytes())
			if n := strings.Count(got, "below"); n > 1 || n != strings.Count(text, "below") {
				t.Errorf("below appears %d times:\n%s", n, got)
			}
			if n := strings.Count(got, "# above"); n != strings.Count(text, "# above") {
				t.Errorf("above appears %d times:\n%s", n, got)
			}
		})
	}
}
