package claims

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/andycondon/loremason/internal/symbols"
	"go.yaml.in/yaml/v3"
)

// Given is a claim as a caller gives it, before its lines are copied.
type Given struct {
	Text, Basis string
	Proofs      []Place
}

// Place says where one proof of a given claim is: the lines First to Last of
// File, or the whole of it.
type Place struct {
	File        string
	First, Last int
	Whole       bool
}

type given struct {
	// Claims is a pointer so that a missing or blank key differs from an
	// empty list.
	Claims *[]*givenClaim `yaml:"claims"`
}

type givenClaim struct {
	Text   string        `yaml:"text"`
	Basis  string        `yaml:"basis"`
	Proofs []*givenPlace `yaml:"proofs"`
}

type givenPlace struct {
	File  string    `yaml:"file"`
	Lines yaml.Node `yaml:"lines"` // a node, so that the error for a wrong value can name the claim
	Whole bool      `yaml:"whole"`
}

// ParseGiven reads the claims a caller gives, as YAML or JSON. A claim with no
// text, proof or basis, or an unknown basis, and lines that a file doesn't have
// are not refused here. Nor is a blank claim or proof: it keeps its place in its
// list, as an empty Given or Place.
func ParseGiven(data []byte) ([]Given, error) {
	var g given
	if err := decodeGiven(data, &g, whatKeysTake); err != nil {
		return nil, err
	}
	if g.Claims == nil {
		return nil, errors.New("`claims` is missing or blank; write `claims: []` for no claims")
	}
	return givenClaims(*g.Claims)
}

// ParseUpdate reads the change a caller gives to a page's saved claims, as YAML
// or JSON: claims to put in, read as ParseGiven reads them, and drop, the
// sentences whose claims to take out. Either key may be left out, but one of
// them has to hold something.
func ParseUpdate(data []byte) (given []Given, drop []string, err error) {
	var u update
	if err := decodeGiven(data, &u, whatUpdateKeysTake); err != nil {
		return nil, nil, err
	}
	if u.Claims != nil {
		if given, err = givenClaims(*u.Claims); err != nil {
			return nil, nil, err
		}
	}
	if len(given) == 0 && len(u.Drop) == 0 {
		return nil, nil, errors.New("there is nothing to change; give `claims` to put in or `drop` to take out")
	}
	return given, u.Drop, nil
}

// update is what ParseUpdate reads.
type update struct {
	Claims *[]*givenClaim `yaml:"claims"`
	Drop   []string       `yaml:"drop"`
}

// decodeGiven reads the one document a caller gives into the value into points
// to, refusing a key it doesn't have. keysTake says what its keys take.
func decodeGiven(data []byte, into any, keysTake string) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(into); err != nil && err != io.EOF {
		return plain(err, keysTake)
	}
	if err := dec.Decode(new(yaml.Node)); err != io.EOF {
		return errors.New("the claims are one document; remove the second one")
	}
	return nil
}

// givenClaims is the claims of a caller's list.
func givenClaims(list []*givenClaim) ([]Given, error) {
	out := make([]Given, len(list))
	for i, c := range list {
		if c == nil {
			continue
		}
		out[i] = Given{Text: c.Text, Basis: c.Basis}
		for _, p := range c.Proofs {
			if p == nil {
				out[i].Proofs = append(out[i].Proofs, Place{})
				continue
			}
			place, err := p.place()
			if err != nil {
				return nil, fmt.Errorf("claim %d (%q), %s: %w", i+1, symbols.OneLine(c.Text), p.File, err)
			}
			out[i].Proofs = append(out[i].Proofs, place)
		}
	}
	return out, nil
}

// lineRange is one line number, or two with a hyphen between them.
var lineRange = regexp.MustCompile(`^([0-9]+)(?:-([0-9]+))?$`)

const howToWriteLines = "write a line number, such as `lines: 12`, or two, such as `lines: 12-20`"

func (p givenPlace) place() (Place, error) {
	n := p.Lines
	if n.Kind == yaml.AliasNode {
		n = *n.Alias
	}
	has := n.Kind != 0 && n.ShortTag() != "!!null"
	switch {
	case has && p.Whole:
		return Place{}, errors.New("a proof has `lines` or `whole: true`, not both")
	case p.Whole:
		return Place{File: p.File, Whole: true}, nil
	case !has:
		return Place{}, errors.New("the proof has neither `lines` nor `whole: true`; " + howToWriteLines + ", or `whole: true` for the whole file")
	}
	m := lineRange.FindStringSubmatch(n.Value) // a list or a map has no value
	if m == nil {
		return Place{}, errors.New("`lines` isn't a line number or two; " + howToWriteLines)
	}
	first, err := strconv.Atoi(m[1])
	last := first
	if err == nil && m[2] != "" {
		last, err = strconv.Atoi(m[2])
	}
	if err != nil {
		return Place{}, errors.New("`lines` has a number too large to be a line; " + howToWriteLines)
	}
	return Place{File: p.File, First: first, Last: last}, nil
}

// The library's messages can hold a line break, from a key or from the start of
// a value, so both patterns let . match one.
var (
	unknownKey = regexp.MustCompile(`(?s)^(line \d+): field (.*) not found in type \S+$`)
	wrongShape = regexp.MustCompile(`(?s)^(line \d+): cannot unmarshal .* into \S+$`)
)

const whatKeysTake = "`claims` is a list of claims and `proofs` a list of proofs, each written as keys and values; " +
	"`text`, `basis` and `file` are text; `whole` is true or false"

const whatUpdateKeysTake = whatKeysTake + "; `drop` is a list of sentences"

// plain rewords the YAML library's messages about an unknown key and a value of
// the wrong shape, which name Go types, keeping their line numbers. The latter
// says whatKeysTake, what the keys of the document read take. Other errors come
// back as they are.
func plain(err error, whatKeysTake string) error {
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		return err
	}
	faults := make([]string, len(te.Errors))
	for i, f := range te.Errors {
		f = unknownKey.ReplaceAllString(f, "$1: unknown key $2")
		faults[i] = wrongShape.ReplaceAllString(f, "$1: a value of the wrong shape: "+whatKeysTake)
	}
	return errors.New(strings.Join(faults, "\n"))
}
