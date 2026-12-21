package foreman

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

const kitConfig = "products:\n  iot: ../iot\ntoolsets:\n  iot:\n    - toolset: kit\n      paths: [server]\n      commands:\n        test: make test && echo done\n"

func TestToolsetPrintsTheCoveringToolset(t *testing.T) {
	s := newStub(t, nil)
	s.catalogue = kitCatalogue(t)
	s.config(t, kitConfig)
	code, out, errOut := s.run("toolset", "iot", "server/a.k", "docs/x.md")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var got struct {
		Product string
		Toolset *string
		Tools   []struct{ Name, Command, From string }
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v: %q", err, out)
	}
	if got.Toolset == nil || *got.Toolset != "kit" {
		t.Fatalf("toolset = %v", got.Toolset)
	}
	found := false
	for _, tl := range got.Tools {
		if tl.Name == "test" {
			found = true
			if tl.Command != "make test && echo done" || tl.From != "config" {
				t.Errorf("test tool = %+v", tl)
			}
		}
	}
	if !found {
		t.Errorf("no test tool in %s", out)
	}
	if !strings.Contains(out, "make test && echo done") {
		t.Errorf("command escaped in %s", out)
	}
}

func TestToolsetGolden(t *testing.T) {
	cases := []struct {
		name  string
		files []string
	}{
		{"covered", []string{"server/a.k", "docs/x.md"}},
		{"none", []string{"docs/x.md"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newStub(t, nil)
			s.catalogue = kitCatalogue(t)
			s.config(t, kitConfig)
			code, out, errOut := s.run(append([]string{"toolset", "iot"}, c.files...)...)
			if code != 0 || errOut != "" {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			checkGolden(t, filepath.Join("testdata", "toolset", c.name+".json"), out)
		})
	}
}

func TestToolsetRefuses(t *testing.T) {
	two := "products:\n  iot: ../iot\ntoolsets:\n  iot:\n    - toolset: kit\n      paths: [server]\n    - toolset: rig\n      paths: [fw]\n"
	cases := []struct {
		name  string
		cfg   string
		args  []string
		extra []string
		want  string
	}{
		{"product not configured", kitConfig, []string{"toolset", "web", "a.k"}, nil, "web isn't a product this workspace configures; the configured ones are iot"},
		{"overlap", two, []string{"toolset", "iot", "server/a.k", "fw/b.k"}, []string{"rig"}, "cover these files"},
		{"file outside the checkout", kitConfig, []string{"toolset", "iot", "/tmp/x.k"}, nil, "/tmp/x.k isn't a path inside"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newStub(t, nil)
			s.catalogue = kitCatalogue(t, c.extra...)
			s.config(t, c.cfg)
			code, out, errOut := s.run(c.args...)
			if code != 1 || out != "" || !strings.Contains(errOut, c.want) {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 1 and %q", code, out, errOut, c.want)
			}
		})
	}
}
