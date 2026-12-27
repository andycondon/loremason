package kicad_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/andycondon/loremason/packs/sparky/circuit"
	"github.com/andycondon/loremason/packs/sparky/kicad"
	"github.com/andycondon/loremason/packs/sparky/sparkytest"
)

// export is a netlist as KiCad writes it, with the given comps and nets.
func export(comps, nets string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<export version="E"><components>` + comps + `</components><nets>` + nets + `</nets></export>`
}

func read(t *testing.T, netlist string) circuit.Drawing {
	t.Helper()
	sparkytest.FakeKiCad(t, netlist)
	d, err := kicad.Read(context.Background(), "board.kicad_sch")
	require.NoError(t, err)
	return d
}

// script puts a kicad-cli with the given shell body first on the PATH.
func script(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "kicad-cli"), []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func pin(part, number string) circuit.DrawnPin {
	return circuit.DrawnPin{Part: part, Number: number}
}

const (
	comps = `<comp ref="U1"><units><unit name="A"/><unit name="B"/></units></comp><comp ref="R1"/>`
	nets  = `<net code="1" name="/A"><node ref="U1" pin="2"/><node ref="R1" pin="1"/></net>` +
		`<net code="2" name="unconnected-(U1-Pad3)"><node ref="U1" pin="3"/></net>` +
		`<net code="3" name="GND"><node ref="U1" pin="1"/><node ref="R1" pin="2"/></net>`
)

var drawn = circuit.Drawing{
	Parts: []circuit.DrawnPart{{Ref: "R1"}, {Ref: "U1"}},
	Nets: [][]circuit.DrawnPin{
		{pin("R1", "1"), pin("U1", "2")},
		{pin("R1", "2"), pin("U1", "1")},
		{pin("U1", "3")},
	},
}

func TestReadGivesPartsAndNets(t *testing.T) {
	assert.Equal(t, drawn, read(t, export(comps, nets)))
}

func TestReadKeepsNoNetNameCodeOrOrder(t *testing.T) {
	other := export(`<comp ref="R1"/><comp ref="U1"/>`,
		`<net code="7" name="x"><node ref="R1" pin="2"/><node ref="U1" pin="1"/></net>`+
			`<net code="8" name="y"><node ref="U1" pin="3"/></net>`+
			`<net code="9" name="z"><node ref="R1" pin="1"/><node ref="U1" pin="2"/></net>`)
	assert.Equal(t, drawn, read(t, other))
}

func TestReadListsAPartOnce(t *testing.T) {
	assert.Equal(t, []circuit.DrawnPart{{Ref: "U1"}}, read(t, export(`<comp ref="U1"/><comp ref="U1"/>`, "")).Parts)
}

func TestReadGivesWhatEachPartSaysAboutItself(t *testing.T) {
	const footprint, sheet = "Package_SO:TSSOP-14_4.4x5mm_P0.65mm", "https://example.com/zz100.pdf"
	for name, c := range map[string]struct {
		comp string
		want circuit.DrawnPart
	}{
		"all three": {
			`<value>5V in</value><footprint>` + footprint + `</footprint><datasheet>` + sheet + `</datasheet>` +
				`<fields><field name="Maker">Acme</field><field name="MPN">ZZ100PWR</field></fields>`,
			circuit.DrawnPart{Ref: "U1", PartNumber: "ZZ100PWR", Footprint: footprint, Datasheet: sheet, Value: "5V in"},
		},
		"space around them": {
			"<footprint>\n  " + footprint + " </footprint><datasheet> " + sheet + "\n</datasheet>" +
				`<fields><field name="MPN">  ZZ100PWR </field></fields>`,
			circuit.DrawnPart{Ref: "U1", PartNumber: "ZZ100PWR", Footprint: footprint, Datasheet: sheet},
		},
		"none of them": {``, circuit.DrawnPart{Ref: "U1"}},
		"empty": {
			`<footprint></footprint><datasheet> </datasheet><fields><field name="MPN"/></fields>`,
			circuit.DrawnPart{Ref: "U1"},
		},
		"a tilde": {
			`<footprint>~</footprint><datasheet> ~ </datasheet><fields><field name="MPN">~</field></fields>`,
			circuit.DrawnPart{Ref: "U1"},
		},
		"only a value like a part number": {
			`<value>ZZ100PWR</value><fields><field name="Value">ZZ100PWR</field></fields>`,
			circuit.DrawnPart{Ref: "U1", Value: "ZZ100PWR"},
		},
		"a value with space around it": {"<value>\n  10k </value>", circuit.DrawnPart{Ref: "U1", Value: "10k"}},
		"an empty value":               {`<value></value>`, circuit.DrawnPart{Ref: "U1"}},
		"a tilde for a value":          {`<value> ~ </value>`, circuit.DrawnPart{Ref: "U1"}},
	} {
		t.Run(name, func(t *testing.T) {
			d := read(t, export(`<comp ref="U1">`+c.comp+`</comp>`, ""))
			assert.Equal(t, []circuit.DrawnPart{c.want}, d.Parts)
		})
	}
}

func TestReadRunsKiCadOnTheSchematic(t *testing.T) {
	record := filepath.Join(t.TempDir(), "args")
	script(t, `printf '%s\n' "$@" > '`+record+`'
printf '<export/>' > "$7"`)
	_, err := kicad.Read(context.Background(), filepath.Join("boards", "board.kicad_sch"))
	require.NoError(t, err)

	data, err := os.ReadFile(record)
	require.NoError(t, err)
	args := strings.Split(strings.TrimSpace(string(data)), "\n")
	require.Len(t, args, 8)
	abs, err := filepath.Abs(filepath.Join("boards", "board.kicad_sch"))
	require.NoError(t, err)
	assert.Equal(t, []string{"sch", "export", "netlist", "--format", "kicadxml", "--output"}, args[:6])
	assert.Equal(t, abs, args[7])
	assert.NoDirExists(t, filepath.Dir(args[6]), "the netlist's folder is removed")
}

func TestReadNeedsKiCad(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := kicad.Read(context.Background(), "board.kicad_sch")
	assert.ErrorContains(t, err, "needs KiCad's command-line program, kicad-cli")
	assert.ErrorContains(t, err, "on the PATH")
}

func TestReadFails(t *testing.T) {
	for name, c := range map[string]struct {
		body string
		want []string
	}{
		"the run fails":     {"echo Failed to load schematic >&2; exit 3", []string{"Failed to load schematic"}},
		"there is no file":  {"echo nothing to do", []string{"wrote no netlist", "nothing to do"}},
		"the file is empty": {`: > "$7"`, []string{"isn't a KiCad netlist"}},
		"it is other XML":   {`printf '<html/>' > "$7"`, []string{"isn't a KiCad netlist"}},
		"it is cut off":     {`printf '<export><components>' > "$7"`, []string{"isn't a KiCad netlist"}},
	} {
		t.Run(name, func(t *testing.T) {
			script(t, c.body)
			d, err := kicad.Read(context.Background(), "board.kicad_sch")
			require.Error(t, err)
			assert.Zero(t, d)
			assert.ErrorContains(t, err, "board.kicad_sch")
			for _, want := range c.want {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}

func TestReadHeedsOnlyKiCadsAnnotationWarning(t *testing.T) {
	const annotation = "Warning: schematic has annotation errors, please use the schematic editor to fix them"
	// printing is a kicad-cli that prints the line and still writes a good netlist.
	printing := func(t *testing.T, line string) (circuit.Drawing, error) {
		t.Helper()
		script(t, "echo '"+line+"'\ncat > \"$7\" <<'END'\n"+export(comps, nets)+"\nEND")
		return kicad.Read(context.Background(), "board.kicad_sch")
	}

	t.Run("annotation errors", func(t *testing.T) {
		d, err := printing(t, annotation)
		require.Error(t, err)
		assert.Zero(t, d)
		assert.ErrorContains(t, err, "board.kicad_sch")
		assert.ErrorContains(t, err, "share a reference or have none")
		assert.ErrorContains(t, err, "in KiCad")
		assert.ErrorContains(t, err, annotation)
	})
	t.Run("another warning", func(t *testing.T) {
		d, err := printing(t, "Warning: a symbol library is not configured")
		require.NoError(t, err)
		assert.Equal(t, drawn, d)
	})
}
