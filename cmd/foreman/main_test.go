package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/version"
)

// This is foreman's own help, which is part of its documentation.
const help = "foreman holds the go toolset's symbol producer and code lookup filter and the markdown and javascript toolsets' symbol producers, and checks a repo's docs, saves their claims and lists the doubtful ones.\n" +
	"\n" +
	"Usage:\n" +
	"  foreman <command> [arguments]\n" +
	"\n" +
	"Commands:\n" +
	"  go-symbols           write the symbol table of the Go packages the patterns match to stdout, as JSON\n" +
	"  markdown-symbols     write the headings of the Markdown pages below the current folder to stdout, as a JSON symbol table\n" +
	"  javascript-symbols   write the top-level names of the JavaScript files below the current folder to stdout, as a JSON symbol table\n" +
	"  lookup               run an MCP server on stdio, offering only the tools --allow names\n" +
	"  docs                 check a repo's docs as its .loremason.yaml says, save a page's claims, list the doubtful ones or record a recheck\n" +
	"\n" +
	"Run `foreman <command> --help` for a command's arguments and flags.\n" +
	"\n" +
	"Flags:\n" +
	"  --version   print the version and exit\n" +
	"  --help      show this help\n"

var update = flag.Bool("update", false, "rewrite the golden files with what foreman prints")

func foreman(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestHelp(t *testing.T) {
	if code, out, _ := foreman("--help"); code != 0 || out != help {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestVersion(t *testing.T) {
	if code, out, _ := foreman("--version"); code != 0 || out != "foreman "+version.Loremason+"\n" {
		t.Errorf("exit %d: %q", code, out)
	}
}

func TestGoSymbolsNeedsAPattern(t *testing.T) {
	code, _, stderr := foreman("go-symbols")
	if code != 2 || !strings.Contains(stderr, "go-symbols takes one or more pattern") {
		t.Errorf("exit %d: %q", code, stderr)
	}
}

func TestLookupNeedsACommand(t *testing.T) {
	code, _, stderr := foreman("lookup", "--allow", "go_search")
	if code != 2 || !strings.Contains(stderr, "lookup takes one or more command") {
		t.Errorf("exit %d: %q", code, stderr)
	}
}

func TestLookupNeedsAllow(t *testing.T) {
	code, _, stderr := foreman("lookup", "--", "gopls", "mcp")
	if code != 2 || !strings.Contains(stderr, "lookup needs --allow: the tools the server may offer") {
		t.Errorf("exit %d: %q", code, stderr)
	}
}
