package docscheck

import (
	"slices"
	"strings"
	"testing"
)

func TestCodeOn(t *testing.T) {
	for name, tt := range map[string]struct {
		page string
		want []codeLine
	}{
		"a span in a paragraph's second line": {
			"one\ntwo `a b` and `c`\n",
			[]codeLine{{"p.md", 2, "a b"}, {"p.md", 2, "c"}},
		},
		"a span in a list": {
			"- one\n- two\n  three `a`\n",
			[]codeLine{{"p.md", 3, "a"}},
		},
		"a span in a table row": {
			"| h |\n|---|\n| `a \\| b` |\n",
			[]codeLine{{"p.md", 3, "a | b"}},
		},
		"a span broken over two lines": {
			"x `mason new\ntask` y\n",
			[]codeLine{{"p.md", 1, "mason new task"}},
		},
		"a span that starts on the line after its backtick": {
			"x `\na` y\n",
			[]codeLine{{"p.md", 2, "a"}},
		},
		"an indented block": {
			"text\n\n    a\n    b\n",
			[]codeLine{{"p.md", 3, "a"}, {"p.md", 4, "b"}},
		},
		"a fence with no language": {
			"```\na\r\nb\n```\n",
			[]codeLine{{"p.md", 2, "a"}, {"p.md", 3, "b"}},
		},
		"a fence in a list": {
			"- x\n\n  ```sh\n  a\n  ```\n",
			[]codeLine{{"p.md", 4, "a"}},
		},
		"lines that end in a backslash": {
			"```sh\na \\\n  b \\\nc\nd \\\n```\n",
			[]codeLine{{"p.md", 2, "a   b c"}, {"p.md", 5, "d "}},
		},
		"blocks and spans in page order": {
			"`a`\n\n```\nb\n```\n\n`c`\n",
			[]codeLine{{"p.md", 1, "a"}, {"p.md", 4, "b"}, {"p.md", 7, "c"}},
		},
		"prose, comments and blocks in other languages": {
			"a/b c\n\n<!-- `a` -->\n\nx <!-- `b` --> y\n\n```go\nc\n```\n\n```mermaid\nd\n```\n",
			nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := codeOn(Page{Name: "p.md", Text: tt.page}); !slices.Equal(got, tt.want) {
				t.Errorf("codeOn(%q) = %+v, want %+v", tt.page, got, tt.want)
			}
		})
	}
}

func TestCodeOnReadsAShellsBlocks(t *testing.T) {
	for _, language := range strings.Fields("sh bash zsh shell console") {
		page := "```" + language + " title\na\n```\n"
		if got, want := codeOn(Page{Name: "p.md", Text: page}), []codeLine{{"p.md", 2, "a"}}; !slices.Equal(got, want) {
			t.Errorf("codeOn(%q) = %+v, want %+v", page, got, want)
		}
	}
}
