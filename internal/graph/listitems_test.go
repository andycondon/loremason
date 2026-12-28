package graph

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestListItems(t *testing.T) {
	for name, c := range map[string]struct {
		body string // what the section holds
		want []string
	}{
		"each marker":                      {"- one\n* two\n+ three\n", []string{"one", "two", "three"}},
		"wrapped lines, indented or not":   {"- one\n  two\nthree\n", []string{"one two three"}},
		"a marker with its text below":     {"- \n  one\n", []string{"one"}},
		"a nested bullet":                  {"- one\n      - two\n        three\n", []string{"one", "two three"}},
		"a blank line ends an item":        {"- one\n\ntwo\n", []string{"one"}},
		"a table line ends an item":        {"- one\n| a |\ntwo\n", []string{"one"}},
		"a heading ends an item":           {"- one\n### Deeper\ntwo\n", []string{"one"}},
		"fenced code ends an item":         {"- one\n```\n- hidden\n```\ntwo\n", []string{"one"}},
		"a longer fence holds a short one": {"````\n```\n- hidden\n````\n- shown\n", []string{"shown"}},
		"a tilde fence":                    {"~~~\n- hidden\n~~~\n- shown\n", []string{"shown"}},
		"a comment of several lines":       {"- one\n<!--\n- hidden\n-->\ntwo\n- shown\n", []string{"one", "shown"}},
		"no marker without a space":        {"-one\n**two**\n", nil},
		"no bullets":                       {"Text.\n", nil},
	} {
		body := "## List\n\n" + c.body + "\n## Other\n\n- elsewhere\n"
		for _, eol := range []string{"\n", "\r\n"} {
			t.Run(name+" "+strings.ReplaceAll(eol, "\r", "CR"), func(t *testing.T) {
				n := taskWithBody(t, strings.ReplaceAll(body, "\n", eol))
				assert.Equal(t, c.want, n.ListItems("List"))
			})
		}
	}
}

func TestListItemsOfAMissingSection(t *testing.T) {
	assert.Nil(t, taskWithBody(t, "## List\n\n- one\n").ListItems("Missing"))
}
