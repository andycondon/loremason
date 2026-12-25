package claims

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/andycondon/loremason/internal/symbols"
	"go.yaml.in/yaml/v3"
)

// header is the comment line a claims file starts with.
const header = "# foreman docs save writes this file; don't edit it by hand.\n"

// Write writes s to the claims file of its page, in the repo whose top level is
// top: beside the page, named after it with .claims.yaml in place of .md. file
// is that file relative to top, with slashes. The file is replaced whole or not
// at all.
func Write(top string, s Saved) (file string, err error) {
	data, err := yaml.Marshal(document(s))
	if err != nil {
		return "", err
	}
	file = FileOf(s.Page)
	if err := writeFile(filepath.Join(top, filepath.FromSlash(file)), append([]byte(header), data...)); err != nil {
		return "", err
	}
	return file, nil
}

// FileOf is the claims file of page: beside it, named after it with
// .claims.yaml in place of .md.
func FileOf(page string) string {
	return strings.TrimSuffix(page, ".md") + ".claims.yaml"
}

// onDisk is a claims file as it is read. Its pointers tell a missing or blank
// key, claim or proof from an empty one.
type onDisk struct {
	Page   string          `yaml:"page"`
	Claims *[]*onDiskClaim `yaml:"claims"`
}

type onDiskClaim struct {
	Text   string   `yaml:"text"`
	Basis  Basis    `yaml:"basis"`
	Proofs []*Proof `yaml:"proofs"`
}

const whatSavedKeysTake = "`claims` is a list of claims and `proofs` a list of proofs, each written as keys and values; " +
	"`copies` is a number and the other keys take text"

// Read reads the claims file named file, a path from the top of repo, with
// slashes. It refuses a file that could lose a claim or a proof unseen. Each
// error starts with the file's name.
func Read(repo fs.FS, file string) (Saved, error) {
	s, err := read(repo, file)
	if err != nil {
		return Saved{}, fmt.Errorf("%s: %w", file, err)
	}
	return s, nil
}

// read is Read, with errors that don't name the file.
func read(repo fs.FS, name string) (Saved, error) {
	f, err := prover{repo: repo, files: map[string]file{}}.read(name)
	if err != nil {
		return Saved{}, err
	}
	var d onDisk
	dec := yaml.NewDecoder(bytes.NewReader(f.data))
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil && err != io.EOF {
		return Saved{}, plain(err, whatSavedKeysTake)
	}
	if err := dec.Decode(new(onDisk)); err != io.EOF {
		return Saved{}, errors.New("a claims file is one document; remove the second one")
	}
	if strings.TrimSpace(d.Page) == "" {
		return Saved{}, errors.New("`page` is missing or blank")
	}
	if d.Claims == nil {
		return Saved{}, errors.New("`claims` is missing or blank")
	}
	s := Saved{Page: d.Page, Claims: make([]Claim, len(*d.Claims))}
	for i, c := range *d.Claims {
		if c == nil {
			return Saved{}, fmt.Errorf("claim %d is blank", i+1)
		}
		fault := func(what string) (Saved, error) {
			return Saved{}, fmt.Errorf("claim %d (%q): %s", i+1, symbols.OneLine(c.Text), what)
		}
		if strings.TrimSpace(c.Text) == "" {
			return fault("the claim has no text")
		}
		if len(c.Proofs) == 0 {
			return fault("the claim has no proof")
		}
		claim := Claim{Text: c.Text, Basis: c.Basis}
		for _, p := range c.Proofs {
			switch {
			case p == nil || p.File == "":
				return fault("a proof names no file")
			case (p.Lines == "") == (p.Hash == ""):
				return fault("a proof has either `lines` or `hash`")
			}
			claim.Proofs = append(claim.Proofs, *p)
		}
		s.Claims[i] = claim
	}
	return s, nil
}

// document is s as YAML nodes, with the keys that the types' tags name. Built
// by hand to choose how each string is written: see text.
func document(s Saved) *yaml.Node {
	claims := &yaml.Node{Kind: yaml.SequenceNode}
	for _, c := range s.Claims {
		proofs := &yaml.Node{Kind: yaml.SequenceNode}
		for _, p := range c.Proofs {
			proof := mapping("file", text(p.File))
			add := func(key, value string) {
				if value != "" {
					proof.Content = append(proof.Content, text(key), text(value))
				}
			}
			add("name", p.Name)
			add("lines", p.Lines)
			if p.Copies != 0 {
				number := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(p.Copies)}
				proof.Content = append(proof.Content, text("copies"), number)
			}
			add("hash", p.Hash)
			proofs.Content = append(proofs.Content, proof)
		}
		claim := mapping("text", text(c.Text))
		claim.Content = append(claim.Content, text("basis"), text(string(c.Basis)), text("proofs"), proofs)
		claims.Content = append(claims.Content, claim)
	}
	doc := mapping("page", text(s.Page))
	doc.Content = append(doc.Content, text("claims"), claims)
	return doc
}

// mapping is a mapping node that starts with one key and its value.
func mapping(key string, value *yaml.Node) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{text(key), value}}
}

// text is the node of a string. The YAML library writes a string of several
// lines as a block, which it can't read back when the string starts with white
// space or holds one of Unicode's own line breaks; those are quoted instead.
func text(s string) *yaml.Node {
	n := new(yaml.Node)
	n.SetString(s) // bytes that aren't UTF-8 become !!binary
	if strings.Contains(s, "\n") && (strings.ContainsAny(s[:1], " \t\r\n") || strings.ContainsAny(s, "\u0085\u2028\u2029")) {
		n.Style = yaml.DoubleQuotedStyle
	}
	return n
}

// writeFile writes data to path by writing a temporary file beside it and
// renaming that over it.
func writeFile(path string, data []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(0o644)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
