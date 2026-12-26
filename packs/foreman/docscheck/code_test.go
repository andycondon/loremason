package docscheck

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func typed(line int, text string) codeLine { return codeLine{page: "p.md", line: line, text: text} }

func printed(line int, text string) codeLine {
	return codeLine{page: "p.md", line: line, text: text, output: true}
}

func TestCodeOn(t *testing.T) {
	for name, tt := range map[string]struct {
		page string
		want []codeLine
	}{
		"a span in a paragraph's second line": {
			"one\ntwo `a b` and `c`\n",
			[]codeLine{typed(2, "a b"), typed(2, "c")},
		},
		"a span in a list": {
			"- one\n- two\n  three `a`\n",
			[]codeLine{typed(3, "a")},
		},
		"a span in a table row": {
			"| h |\n|---|\n| `a \\| b` |\n",
			[]codeLine{typed(3, "a | b")},
		},
		"a span broken over two lines": {
			"x `mason new\ntask` y\n",
			[]codeLine{typed(1, "mason new task")},
		},
		"a span that starts on the line after its backtick": {
			"x `\na` y\n",
			[]codeLine{typed(2, "a")},
		},
		"an indented block": {
			"text\n\n    a\n    b\n",
			[]codeLine{typed(3, "a"), typed(4, "b")},
		},
		"a fence with no language": {
			"```\na\r\nb\n```\n",
			[]codeLine{typed(2, "a"), typed(3, "b")},
		},
		"a fence in a list": {
			"- x\n\n  ```sh\n  a\n  ```\n",
			[]codeLine{typed(4, "a")},
		},
		"lines that end in a backslash": {
			"```sh\na \\\n  b \\\nc\nd \\\n```\n",
			[]codeLine{typed(2, "a   b c"), typed(5, "d ")},
		},
		"blocks and spans in page order": {
			"`a`\n\n```\nb\n```\n\n`c`\n",
			[]codeLine{typed(1, "a"), typed(4, "b"), typed(7, "c")},
		},
		"a block with a prompt": {
			"```sh\nx\n  $ a \\\nb\nc \\\n$ d\n```\n\n```\ne\n```\n",
			[]codeLine{printed(2, "x"), typed(3, "  $ a b"), printed(5, "c "), typed(6, "$ d"), typed(10, "e")},
		},
		"prose, comments and blocks in other languages": {
			"a/b c\n\n<!-- `a` -->\n\nx <!-- `b` --> y\n\n```go\nc\n```\n\n```mermaid\nd\n```\n",
			nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, codeOn(Page{Name: "p.md", Text: tt.page}), tt.page)
		})
	}
}

func TestCodeOnReadsAShellsBlocks(t *testing.T) {
	for _, language := range strings.Fields("sh bash zsh shell console") {
		page := "```" + language + " title\na\n```\n"
		assert.Equal(t, []codeLine{typed(2, "a")}, codeOn(Page{Name: "p.md", Text: page}), page)
	}
}
