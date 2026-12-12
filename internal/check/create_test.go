package check

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/record"
	"github.com/andycondon/loremason/internal/testws"
	"github.com/andycondon/loremason/internal/testws/coretypes"
)

// Titles that YAML could misread, plus one long enough to tempt it to wrap.
var titles = []string{
	"X", "日本語 one", "日本語 two", "!!!", "42", "true", "2026-11-22", "a: b", "# not a comment", `"quoted" and 'single'`,
	"[list]", "{title} {today}", "日本語", "- dash", "@at", strings.Repeat("long title ", 30) + "end",
}

// A record of every type, made by graph.Create, passes every check. A type
// whose part_of can be an initiative is given one, as mason new always gives
// it: some types (an idea) need it.
func TestNewRecordsPassEveryCheck(t *testing.T) {
	w := testws.New(t, nil)
	reg := coretypes.Registry()
	iniType := reg.Types["initiative"]
	ini, err := graph.Create(w.Root, iniType, "Home", time.Now(), graph.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range reg.Names() {
		typ := reg.Types[name]
		var opts graph.CreateOptions
		if e, ok := typ.Edges["part_of"]; ok && e.Allows(&iniType.Kind) {
			opts.Links = map[string][]string{"part_of": {ini.ID}}
		}
		for _, title := range titles {
			created, err := graph.Create(w.Root, typ, title, time.Now(), opts)
			rel := created.Path
			if err != nil {
				t.Fatalf("%s %q: %v", name, title, err)
			}
			if !regexp.MustCompile(`^graph/` + typ.Folder() + `/` + typ.Prefix + `_[0-9a-z]{6}\.md$`).MatchString(rel) {
				t.Errorf("%s was written to %s", name, rel)
			}
			r, errs := record.Parse([]byte(w.Read(strings.TrimPrefix(rel, "graph/"))))
			if len(errs) > 0 || r.Data["title"] != title {
				t.Fatalf("%s %q: %v", name, title, errs)
			}
		}
	}
	// Evidence has no fingerprint yet: its body is written after `mason new`,
	// so `mason sync` records it. That is the one thing left to say, and it
	// says to write the body first.
	_, got := run(t, w.Root)
	var rest []string
	for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
		if !(strings.HasPrefix(line, "graph/evidence/") && strings.Contains(line, "isn't written down yet; write ev_") && strings.HasSuffix(line, ", which is still the template `mason new` wrote, then run `mason sync`")) {
			rest = append(rest, line)
		}
	}
	if left := strings.TrimSpace(strings.Join(rest, "\n")); left != "" {
		t.Errorf("new records aren't valid:\n%s", left)
	}
}
