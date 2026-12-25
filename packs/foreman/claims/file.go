package claims

import (
	"os"
	"path/filepath"
	"strings"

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
	file = strings.TrimSuffix(s.Page, ".md") + ".claims.yaml"
	if err := writeFile(filepath.Join(top, filepath.FromSlash(file)), append([]byte(header), data...)); err != nil {
		return "", err
	}
	return file, nil
}

// document is s as YAML nodes, with the keys that the types' tags name. Built
// by hand to choose how each string is written: see text.
func document(s Saved) *yaml.Node {
	claims := &yaml.Node{Kind: yaml.SequenceNode}
	for _, c := range s.Claims {
		proofs := &yaml.Node{Kind: yaml.SequenceNode}
		for _, p := range c.Proofs {
			proof := mapping("file", text(p.File))
			for _, f := range []struct{ key, value string }{{"name", p.Name}, {"lines", p.Lines}, {"hash", p.Hash}} {
				if f.value != "" {
					proof.Content = append(proof.Content, text(f.key), text(f.value))
				}
			}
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
