// Package kicad reads a KiCad drawing by running KiCad's own command-line
// program, which has to be on the PATH as kicad-cli. It is an adapter: the
// command uses it, and domain code takes the circuit.Drawing it returns.
//
// Its tests of reading and of errors are fast ones over a stand-in kicad-cli
// (sparkytest.FakeKiCad), though a test that runs a program is otherwise slow:
// CI has no KiCad. The slow tests run the real one, where it is installed.
package kicad

import (
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/andycondon/loremason/packs/sparky/circuit"
)

// netlist is what is read of KiCad's netlist in XML.
type netlist struct {
	XMLName    xml.Name    `xml:"export"`
	Components []component `xml:"components>comp"`
	Nets       []struct {
		Nodes []struct {
			Ref string `xml:"ref,attr"`
			Pin string `xml:"pin,attr"`
		} `xml:"node"`
	} `xml:"nets>net"`
}

// component is one part of the netlist.
type component struct {
	Ref       string `xml:"ref,attr"`
	Value     string `xml:"value"`
	Footprint string `xml:"footprint"`
	Datasheet string `xml:"datasheet"`
	Fields    []struct {
		Name string `xml:"name,attr"`
		Text string `xml:",chardata"`
	} `xml:"fields>field"`
}

func (c component) part() circuit.DrawnPart {
	p := circuit.DrawnPart{Ref: c.Ref, Footprint: given(c.Footprint), Datasheet: given(c.Datasheet), Value: given(c.Value)}
	for _, f := range c.Fields {
		if f.Name == "MPN" {
			p.PartNumber = given(f.Text)
		}
	}
	return p
}

// given is a text of the netlist without the space around it, or "" for the
// `~` that KiCad writes for nothing.
func given(text string) string {
	text = strings.TrimSpace(text)
	if text == "~" {
		return ""
	}
	return text
}

// Read returns the parts and connections of the drawing in the schematic file.
// Parts are sorted, each once, the pins of a net are sorted and the nets are in
// the order of their first pins, so KiCad's names and codes of the nets don't
// show. It writes nothing beside the schematic itself, but kicad-cli may leave
// its own settings file (.kicad_prl) beside a board that has a project file.
//
// It is also an error when kicad-cli succeeds but reports annotation errors:
// parts that share a reference or have none are left out of or merged in its
// netlist. Other warnings, which may be about how a board is drawn, don't fail
// the read.
func Read(ctx context.Context, schematic string) (circuit.Drawing, error) {
	var none circuit.Drawing
	path, err := filepath.Abs(schematic)
	if err != nil {
		return none, err
	}
	dir, err := os.MkdirTemp("", "sparky-netlist-")
	if err != nil {
		return none, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "netlist.xml")
	cmd := exec.CommandContext(ctx, "kicad-cli", "sch", "export", "netlist", "--format", "kicadxml", "--output", out, path)
	said, err := cmd.CombinedOutput()
	said = bytes.TrimSpace(said)
	if errors.Is(err, exec.ErrNotFound) {
		return none, errors.New("sparky needs KiCad's command-line program, kicad-cli, to read the drawing: it comes with KiCad and has to be on the PATH")
	}
	if err != nil {
		return none, fmt.Errorf("%s: kicad-cli couldn't read the drawing: %w: %s", schematic, err, said)
	}
	// KiCad exits 0 and writes a netlist all the same, so only its words show it.
	if bytes.Contains(said, []byte("schematic has annotation errors")) {
		return none, fmt.Errorf("%s: parts in the drawing share a reference or have none, so the netlist can't be relied on: put this right in KiCad. kicad-cli said: %s", schematic, said)
	}
	data, err := os.ReadFile(out)
	if errors.Is(err, os.ErrNotExist) {
		return none, fmt.Errorf("%s: kicad-cli wrote no netlist: %s", schematic, said)
	}
	if err != nil {
		return none, err
	}
	var read netlist
	if err := xml.Unmarshal(data, &read); err != nil {
		return none, fmt.Errorf("%s: what kicad-cli wrote isn't a KiCad netlist: %w", schematic, err)
	}
	return drawing(read), nil
}

// drawing puts what was read in Drawing's one order.
func drawing(read netlist) circuit.Drawing {
	var d circuit.Drawing
	for _, c := range read.Components {
		d.Parts = append(d.Parts, c.part())
	}
	slices.SortStableFunc(d.Parts, func(a, b circuit.DrawnPart) int { return cmp.Compare(a.Ref, b.Ref) })
	d.Parts = slices.CompactFunc(d.Parts, func(a, b circuit.DrawnPart) bool { return a.Ref == b.Ref })
	for _, net := range read.Nets {
		var pins []circuit.DrawnPin
		for _, n := range net.Nodes {
			pins = append(pins, circuit.DrawnPin{Part: n.Ref, Number: n.Pin})
		}
		if len(pins) == 0 {
			continue
		}
		slices.SortFunc(pins, comparePins)
		d.Nets = append(d.Nets, pins)
	}
	slices.SortFunc(d.Nets, func(a, b []circuit.DrawnPin) int { return comparePins(a[0], b[0]) })
	return d
}

func comparePins(a, b circuit.DrawnPin) int {
	return cmp.Or(cmp.Compare(a.Part, b.Part), cmp.Compare(a.Number, b.Number))
}
