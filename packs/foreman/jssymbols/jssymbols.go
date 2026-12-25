// Package jssymbols is the javascript toolset's symbol producer, over what was
// read of JavaScript files. It reads no disk, runs nothing and parses no
// JavaScript: tsread reads the files and passes them in.
package jssymbols

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/andycondon/loremason/internal/symbols"
)

// Source is a file to read. Its name is a path with / between folders.
type Source struct{ Name, Text string }

// Ref is a Decl that is used, by its file's Name and its own.
type Ref struct{ File, Name string }

// Decl is one top-level declaration. Kind is function, class, const, let or
// var. Signature and Text are as written in the file.
//
// First and Last are the lines of the file the declaration takes up, counted
// from 1, both included, a line ending at each line feed. They take in the
// comments directly above its statement, when it is the statement's first, so
// they may cover more than Text does.
type Decl struct {
	Name, Kind, Signature, Text string
	First, Last                 int
	Uses                        []Ref
}

// Outside is a file's top-level code that is in no Decl. An empty Text means
// there is none.
type Outside struct {
	Text string
	Uses []Ref
}

// File is one file as read, its Decls in file order.
type File struct {
	Name    string
	Decls   []Decl
	Outside Outside
}

// Build returns the symbol table of files, keeping their order: for each file,
// its outside code, when it has any, then its declarations in order.
//
// A declaration is a symbol named <file>#<name> of its own Kind, its signature
// made one line. The outside code is a symbol named by the file alone, of kind
// module with the signature module <file>. A symbol's source hash is the first
// 16 hex digits of the SHA-256 of its text. A name declared twice in one file,
// as JavaScript allows for var and function, is one symbol: the first one's
// kind and signature, a hash over all their texts and the callers of them all.
//
// Callers are the names of the symbols whose Uses point at this one, sorted,
// each once. The outside code is a caller under its file's name, and a
// recursive function is among its own callers. A Ref to something not in
// files is ignored.
func Build(files []File) *symbols.Table {
	var syms []symbols.Symbol
	var texts [][]string // of each symbol
	decls := map[Ref]int{}
	uses := map[Ref][]string{} // the names of the symbols that use each Ref

	add := func(name, kind, signature, text string, refs []Ref) {
		syms = append(syms, symbols.Symbol{Name: name, Kind: kind, Signature: signature})
		texts = append(texts, []string{text})
		for _, r := range refs {
			uses[r] = append(uses[r], name)
		}
	}

	for _, f := range files {
		if f.Outside.Text != "" {
			add(f.Name, "module", symbols.OneLine("module "+f.Name), f.Outside.Text, f.Outside.Uses)
		}
		for _, d := range f.Decls {
			name, key := f.Name+"#"+d.Name, Ref{f.Name, d.Name}
			if i, seen := decls[key]; seen {
				texts[i] = append(texts[i], d.Text)
				for _, r := range d.Uses {
					uses[r] = append(uses[r], name)
				}
				continue
			}
			decls[key] = len(syms)
			add(name, d.Kind, symbols.OneLine(d.Signature), d.Text, d.Uses)
		}
	}

	for i := range syms {
		// A NUL keeps the texts of a name declared twice apart.
		sum := sha256.Sum256([]byte(strings.Join(texts[i], "\x00")))
		syms[i].SourceHash = hex.EncodeToString(sum[:])[:16]
	}
	for key, i := range decls {
		callers := uses[key]
		slices.Sort(callers)
		syms[i].Callers = slices.Compact(callers)
	}
	return &symbols.Table{Language: "javascript", Symbols: syms}
}
