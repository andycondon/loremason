package graph

import (
	"reflect"
	"testing"
)

func TestUnportableLinks(t *testing.T) {
	g := load(t,
		file("task_p1p1p1"),
		file("task_p2p2p2"),
	)
	body := func(text string) *Node {
		t.Helper()
		return taskWithBody(t, text)
	}
	for _, c := range []struct {
		name string
		body string
		want []string
	}{
		{"nothing", "Plain words.\n", nil},
		{"a record ID in the graph", "See task_p2p2p2, and task_p2p2p2 again.\n", []string{"record ID task_p2p2p2"}},
		{"an ID the graph doesn't have", "See task_zzzzzz.\n", nil},
		{"an ID inside punctuation", "(task_p1p1p1).\n", []string{"record ID task_p1p1p1"}},
		{"a relative link", "[the doc](docs/a.md)\n", []string{"relative link docs/a.md"}},
		{"an https link", "[the doc](https://example.com/a)\n", nil},
		{"an anchor", "[up](#intent)\n", nil},
		{"a mailto link", "[me](mailto:a@b.c)\n", nil},
		{"an ID inside an https target", "[x](https://example.com/task_p2p2p2)\n", nil},
		{"an ID inside a protocol-relative target", "[x](//example.com/task_p2p2p2)\n", nil},
		{"an ID inside a relative target", "[x](docs/task_p2p2p2.md)\n", []string{"record ID task_p2p2p2", "relative link docs/task_p2p2p2.md"}},
		{"a target in angle brackets with spaces", "[x](<docs/my file.md>)\n", []string{"relative link docs/my file.md"}},
		{"an https target in angle brackets with spaces", "[x](<https://example.com/a b>)\n", nil},
		{"a reference definition", "[r]: docs/a.md\n", []string{"relative link docs/a.md"}},
		{"an indented reference definition in angle brackets", "  [r]: <docs/a b.md> \"Title\"\n", []string{"relative link docs/a b.md"}},
		{"an https reference definition", "[r]: https://example.com/task_p2p2p2\n", nil},
		{"a reference anchor", "[r]: #intent\n", nil},
		{"an ID and a link", "task_p2p2p2 [x](a/b.md)\n", []string{"record ID task_p2p2p2", "relative link a/b.md"}},
	} {
		if got := body(c.body).UnportableLinks(g); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
