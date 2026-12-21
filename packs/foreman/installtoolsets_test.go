package foreman

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
)

func TestInstallToolsetsGolden(t *testing.T) {
	const iot = "products:\n  iot: ../iot\n  web: ../web\ntoolsets:\n  iot:\n"
	cases := []struct {
		name   string
		config string
		fail   map[string]error
	}{
		{"installed", iot + "    - toolset: kit\n      paths: [server]\n  web:\n    - toolset: kit\n      paths: [site]\n", nil},
		{"missing", iot + "    - toolset: kit\n      paths: [server]\n    - toolset: nope\n      paths: [site]\n", map[string]error{"kit": errors.New("kit-install failed")}},
		{"badconfig", iot + "    - toolset: kit\n      paths: [server]\n      commands: {zzz: a, aaa: b}\n", nil},
		{"unknownfirst", iot + "    - toolset: nope\n      paths: [a]\n    - toolset: kit\n      paths: [server]\n      commands: {tests: x}\n", nil},
		{"unknownlast", iot + "    - toolset: kit\n      paths: [server]\n      commands: {tests: x}\n    - toolset: nope\n      paths: [a]\n", nil},
		{"none", "products:\n  iot: ../iot\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newStub(t, nil)
			s.catalogue = kitCatalogue(t)
			s.installer.Fail = c.fail
			s.config(t, c.config)
			code, out, errOut := s.run("install-toolsets")
			got := fmt.Sprintf("exit %d\n--- stdout\n%s--- stderr\n%s--- installer asked\n%v\n", code, out, errOut, s.installer.Installed)
			checkGolden(t, filepath.Join("testdata", "install-toolsets", c.name+".txt"), got)
		})
	}
}
