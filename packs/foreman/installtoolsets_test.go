package foreman

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInstallToolsetsInstallsEachListedToolset(t *testing.T) {
	s := newStub(t, nil)
	s.catalogue = kitCatalogue(t)
	s.config(t, "products:\n  iot: ../iot\n  web: ../web\ntoolsets:\n  iot:\n    - toolset: kit\n      paths: [server]\n  web:\n    - toolset: kit\n      paths: [site]\n")
	code, out, errOut := s.run("install-toolsets")
	if code != 0 || out != "installed kit\n" || errOut != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if want := []string{"kit"}; !reflect.DeepEqual(s.installer.Installed, want) {
		t.Errorf("installed %v, want %v", s.installer.Installed, want)
	}
}

func TestInstallToolsetsNamesEachMissingToolset(t *testing.T) {
	s := newStub(t, nil)
	s.catalogue = kitCatalogue(t)
	s.installer.Fail = map[string]error{"kit": errors.New("kit-install failed")}
	s.config(t, "products:\n  iot: ../iot\ntoolsets:\n  iot:\n    - toolset: kit\n      paths: [server]\n    - toolset: nope\n      paths: [site]\n")
	code, _, errOut := s.run("install-toolsets")
	if code != 1 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"toolsets missing:\n", "kit-install failed", "(listed by iot)\n", "foreman ships no toolset named nope; it ships: kit (listed by iot)\n"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut)
		}
	}
}

func TestInstallToolsetsRefusesAConfigTheBuildWouldRefuse(t *testing.T) {
	s := newStub(t, nil)
	s.catalogue = kitCatalogue(t)
	s.config(t, "products:\n  iot: ../iot\ntoolsets:\n  iot:\n    - toolset: kit\n      paths: [server]\n      commands: {zzz: a, aaa: b}\n")
	code, out, errOut := s.run("install-toolsets")
	if code != 1 || out != "" || !strings.Contains(errOut, "toolsets.iot[0].commands.aaa: kit has no tool named aaa") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if len(s.installer.Installed) != 0 {
		t.Errorf("installed %v, want none", s.installer.Installed)
	}
}

func TestInstallToolsetsGolden(t *testing.T) {
	cases := []struct {
		name   string
		config string
		fail   map[string]error
	}{
		{"installed", "products:\n  iot: ../iot\ntoolsets:\n  iot:\n    - toolset: kit\n      paths: [server]\n", nil},
		{"missing", "products:\n  iot: ../iot\ntoolsets:\n  iot:\n    - toolset: kit\n      paths: [server]\n    - toolset: nope\n      paths: [site]\n", map[string]error{"kit": errors.New("kit-install failed")}},
		{"badconfig", "products:\n  iot: ../iot\ntoolsets:\n  iot:\n    - toolset: kit\n      paths: [server]\n      commands: {zzz: a, aaa: b}\n", nil},
		{"none", "products:\n  iot: ../iot\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newStub(t, nil)
			s.catalogue = kitCatalogue(t)
			s.installer.Fail = c.fail
			s.config(t, c.config)
			code, out, errOut := s.run("install-toolsets")
			got := fmt.Sprintf("exit %d\n--- stdout\n%s--- stderr\n%s", code, out, errOut)
			checkGolden(t, filepath.Join("testdata", "install-toolsets", c.name+".txt"), got)
		})
	}
}
