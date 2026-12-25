// Package tsread reads JavaScript files with the TypeScript compiler, by
// running node on the script read.js, for jssymbols.
package tsread

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/andycondon/loremason/packs/foreman/jssymbols"
)

//go:embed read.js
var script string

// install puts the compiler this package reads with on the machine. The
// javascript toolset's install command, internal/slowtest/typescript.go and
// .github/workflows/docs.yml pin the same version: change all four together.
const install = "npm install -g typescript@6.0.3"

// Read returns one File per source, in the order given. The texts are the
// sources': no source file is read from disk. It needs node, and tsc on the
// PATH with the library typescript.js beside it, which TypeScript 7 dropped. It
// looks for the compiler even when there are no sources.
//
// A file's Decls are its top-level functions, classes and variables, and its
// Outside is every other top-level statement. A use is any reference to a
// Decl, within its file or through an import from another of sources; naming
// it in an import or export list isn't one. Uses through require or import()
// aren't followed.
//
// Read fills each Decl's First and Last. A function or class takes up its whole
// statement, and so does a variable declared alone; one of several in a
// statement takes up its own part, and the names of one destructured
// declaration share their lines. A comment directly above a statement, with no
// blank line between, counts to the lines of its first declaration.
//
// A syntax error doesn't fail Read: it returns what the compiler could read.
func Read(ctx context.Context, sources []jssymbols.Source) ([]jssymbols.File, error) {
	library, err := compiler()
	if err != nil {
		return nil, err
	}
	in, err := json.Marshal(sources)
	if err != nil {
		return nil, fmt.Errorf("can't pass the JavaScript files to node: %w", err)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "node", "-e", script, "--", library)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(in), &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if printed := strings.TrimSpace(stderr.String()); printed != "" {
			return nil, fmt.Errorf("can't read the JavaScript files with node: %w\n%s", err, printed)
		}
		return nil, fmt.Errorf("can't read the JavaScript files with node: %w", err)
	}
	var files []jssymbols.File
	if err := json.Unmarshal(stdout.Bytes(), &files); err != nil {
		return nil, fmt.Errorf("can't read what node printed about the JavaScript files: %w", err)
	}
	return files, nil
}

// compiler returns the path of the TypeScript compiler's library, found from
// the tsc on the PATH.
func compiler() (string, error) {
	tsc, err := exec.LookPath("tsc")
	if err != nil {
		return "", fmt.Errorf("the TypeScript compiler is missing: no tsc on the PATH; install it with %s", install)
	}
	resolved, err := filepath.EvalSymlinks(tsc)
	if err != nil {
		return "", fmt.Errorf("can't find the TypeScript compiler behind %s: %w", tsc, err)
	}
	library := filepath.Join(filepath.Dir(resolved), "..", "lib", "typescript.js")
	if _, err := os.Stat(library); errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("the TypeScript compiler at %s can't be used: it has no lib/typescript.js, "+
			"which TypeScript 7 dropped; install one that has it with %s", tsc, install)
	} else if err != nil {
		return "", fmt.Errorf("can't find the TypeScript compiler's library: %w", err)
	}
	return filepath.Abs(library)
}
