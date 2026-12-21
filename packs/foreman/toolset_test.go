package foreman

import (
	"path/filepath"
	"strings"
	"testing"
)

const kitConfig = "products:\n  iot: ../iot\ntoolsets:\n  iot:\n    - toolset: kit\n      paths: [server]\n      commands:\n        test: make test && echo done\n"

func TestToolsetGolden(t *testing.T) {
	cases := []struct {
		name  string
		cfg   string
		files []string
	}{
		{"covered", kitConfig, []string{"server/a.k", "docs/x.md"}},
		{"none", kitConfig, []string{"docs/x.md"}},
		{"measure", kitConfig + "      measure: kit-measure ./...\n", []string{"server/a.k"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newStub(t, nil)
			s.catalogue = kitCatalogue(t)
			s.config(t, c.cfg)
			code, out, errOut := s.run(append([]string{"toolset", "iot"}, c.files...)...)
			if code != 0 || errOut != "" {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			checkGolden(t, filepath.Join("testdata", "toolset", c.name+".json"), out)
		})
	}
}

func TestToolsetRefuses(t *testing.T) {
	cases := []struct {
		name  string
		cfg   string
		args  []string
		extra []string
		want  string
	}{
		{"product not configured", kitConfig, []string{"toolset", "web", "a.k"}, nil, "web isn't a product this workspace configures; the configured ones are iot"},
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
