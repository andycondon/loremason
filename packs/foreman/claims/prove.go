package claims

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/andycondon/loremason/internal/symbols"
	"github.com/andycondon/loremason/packs/foreman/gosymbols"
	"github.com/andycondon/loremason/packs/foreman/jssymbols"
	"github.com/andycondon/loremason/packs/foreman/mdsymbols"
	"github.com/andycondon/loremason/packs/foreman/toolset"
)

// ReadJavaScript reads JavaScript files, returning one File per source.
type ReadJavaScript func(ctx context.Context, sources []jssymbols.Source) ([]jssymbols.File, error)

// Prove turns the claims given for a page into claims with their proof,
// keeping the order of the claims and of their proofs. The page, which must be
// an existing .md file, and every proof's file are paths from the top of repo,
// with slashes.
//
// A proof by lines holds them byte for byte, without the last one's line break,
// and the name of the function or heading around them, when a toolset's symbols
// find one, and in Copies how many places have those lines under that name,
// when more than one. A proof by a whole file holds the file's hash. readJS is called
// once, with the JavaScript files that need a name, or not at all.
//
// The faults of all the claims come back in one error, each naming its claim.
func Prove(ctx context.Context, page string, given []Given, repo fs.FS, toolsets toolset.Catalogue, readJS ReadJavaScript) (Saved, error) {
	p := prover{repo: repo, files: map[string]file{}}
	if _, err := p.read(page); err != nil {
		return Saved{}, fmt.Errorf("page %s: %w", page, err)
	}
	if path.Ext(page) != ".md" {
		return Saved{}, fmt.Errorf("page %s: isn't a .md file", page)
	}

	saved := Saved{Page: page, Claims: make([]Claim, len(given))}
	var toName []unnamed
	var runs []run // of toName, in its order
	var faults []error
	for i, g := range given {
		claim := Claim{Text: g.Text, Basis: Basis(g.Basis)}
		fault := func(format string, args ...any) {
			faults = append(faults, fmt.Errorf("claim %d (%q)"+format,
				append([]any{i + 1, symbols.OneLine(g.Text)}, args...)...))
		}
		if strings.TrimSpace(g.Text) == "" {
			fault(": the claim has no text")
		}
		switch claim.Basis {
		case Enforced, Told, Observed:
		default:
			fault(": the basis is %q; write %s, %s or %s", g.Basis, Enforced, Told, Observed)
		}
		if len(g.Proofs) == 0 {
			fault(": the claim has no proof")
		}
		for _, place := range g.Proofs {
			proof, first, last, err := p.prove(place)
			switch {
			case err != nil && place.File == "":
				fault(": %w", err)
			case err != nil:
				fault(", %s: %w", place.File, err)
			case !place.Whole:
				r := run{file: place.File, first: first, last: last}
				toName = append(toName, unnamed{claim: i, proof: len(claim.Proofs), run: r})
				runs = append(runs, r)
			}
			claim.Proofs = append(claim.Proofs, proof)
		}
		saved.Claims[i] = claim
	}
	if len(faults) > 0 {
		return Saved{}, errors.Join(faults...)
	}

	spans, err := p.spans(ctx, runs, toolsets, readJS)
	if err != nil {
		return Saved{}, err
	}
	for _, u := range toName {
		proof := &saved.Claims[u.claim].Proofs[u.proof]
		proof.Name = symbols.Around(spans[u.file], u.first, u.last)
		// The lines were just copied from the file, so they are there.
		same, _ := p.find(*proof)
		if n := (found{proof: *proof, runs: same}).places(spans[u.file]); n > 1 {
			proof.Copies = n
		}
	}
	return saved, nil
}

// unnamed is a proof by lines that has yet to be named: where it is in the
// claims, and its lines.
type unnamed struct {
	claim, proof int
	run
}

// run is a run of lines of a file, to look around for a name, blank ones at
// either end left off.
type run struct {
	file        string
	first, last int
}

// file is what was read of a file of the repo.
type file struct {
	data  []byte
	lines []string // each with its line break
}

type prover struct {
	repo  fs.FS
	files map[string]file // those read, by name
}

// read returns the file of the repo named name, reading it once.
func (p prover) read(name string) (file, error) {
	if f, ok := p.files[name]; ok {
		return f, nil
	}
	if !fs.ValidPath(name) {
		return file{}, errors.New("isn't a path inside the repo; write it from the repo's top level, with / between folders")
	}
	info, err := fs.Stat(p.repo, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return file{}, errors.New("the file isn't there")
	case err != nil:
		return file{}, err
	case info.IsDir():
		return file{}, errors.New("is a folder, not a file")
	case !info.Mode().IsRegular():
		return file{}, errors.New("isn't a regular file")
	}
	data, err := fs.ReadFile(p.repo, name)
	if err != nil {
		return file{}, err
	}
	f := file{data: data, lines: strings.SplitAfter(string(data), "\n")}
	if f.lines[len(f.lines)-1] == "" {
		f.lines = f.lines[:len(f.lines)-1]
	}
	p.files[name] = f
	return f, nil
}

// prove returns the proof at place, without its name. For a proof by lines,
// first and last are its first and last line that isn't blank.
func (p prover) prove(place Place) (proof Proof, first, last int, err error) {
	proof.File = place.File
	if place.File == "" {
		return proof, 0, 0, errors.New("a proof names no file")
	}
	f, err := p.read(place.File)
	if err != nil {
		return proof, 0, 0, err
	}
	if place.Whole {
		sum := sha256.Sum256(f.data)
		proof.Hash = hex.EncodeToString(sum[:])[:16]
		return proof, 0, 0, nil
	}
	first, last = place.First, place.Last
	switch {
	case last < first:
		return proof, 0, 0, fmt.Errorf("lines %d-%d are reversed", first, last)
	case first < 1 || last > len(f.lines):
		return proof, 0, 0, fmt.Errorf("it doesn't have lines %d-%d; its lines count from 1 to %d", first, last, len(f.lines))
	}
	text := strings.Join(f.lines[first-1:last], "")
	if strings.TrimSpace(text) == "" {
		return proof, 0, 0, fmt.Errorf("lines %d-%d are all blank", first, last)
	}
	if cut, ok := strings.CutSuffix(text, "\n"); ok {
		text = strings.TrimSuffix(cut, "\r")
	}
	proof.Lines = text
	for strings.TrimSpace(f.lines[first-1]) == "" {
		first++
	}
	for strings.TrimSpace(f.lines[last-1]) == "" {
		last--
	}
	return proof, first, last, nil
}

// spans returns the named places of each file of the runs that a toolset
// covers, reading all the JavaScript ones in one call.
func (p prover) spans(ctx context.Context, runs []run, toolsets toolset.Catalogue, readJS ReadJavaScript) (map[string][]symbols.Span, error) {
	spans := map[string][]symbols.Span{}
	seen := map[string]bool{}
	var sources []jssymbols.Source
	for _, u := range runs {
		if seen[u.file] {
			continue
		}
		seen[u.file] = true
		ts, ok := toolsets.ForFile(u.file)
		if !ok {
			continue
		}
		text := string(p.files[u.file].data)
		switch ts.Name {
		case "go":
			// The toolset covers go.mod and go.sum too, which aren't Go code.
			if path.Ext(u.file) == ".go" {
				spans[u.file] = gosymbols.Spans(text)
			}
		case "markdown":
			spans[u.file] = mdsymbols.Spans(text)
		case "javascript":
			sources = append(sources, jssymbols.Source{Name: u.file, Text: text})
		}
	}
	if len(sources) == 0 {
		return spans, nil
	}
	files, err := readJS(ctx, sources)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		for _, d := range f.Decls {
			spans[f.Name] = append(spans[f.Name], symbols.Span{Name: d.Name, First: d.First, Last: d.Last})
		}
	}
	return spans, nil
}
