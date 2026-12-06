package mdlink

import (
	"net/url"
	"strings"
	"testing"
)

func TestPathCharactersRoundTrip(t *testing.T) {
	for _, c := range []string{" ", "%", "#", "?", "'", `"`, "[", "]", "(", ")", "<", ">", "`", `\`, "é", "日本", "\n"} {
		name := "a" + c + "b"
		abs := "/my dir/" + name + "/f.md"
		got := FileURL(abs)
		if strings.ContainsAny(got, " ()[]<>`\\\"'\n") {
			t.Errorf("%q: address %q has a character that can end or change a Markdown link", c, got)
		}
		u, err := url.Parse(got)
		if err != nil || u.Scheme != "file" || u.Path != abs || u.Fragment != "" || u.RawQuery != "" {
			t.Errorf("%q: %q parses to %+v, %v; want path %q", c, got, u, err, abs)
		}
		rel := Path("x/" + name)
		if r, err := url.PathUnescape(rel); err != nil || r != "x/"+name {
			t.Errorf("%q: %q unescapes to %q, %v", c, rel, r, err)
		}
	}
}

func TestRel(t *testing.T) {
	if got := Rel("initiatives/a", "graph/my tasks/t.md"); got != "../../graph/my%20tasks/t.md" {
		t.Errorf("got %q", got)
	}
}

func TestText(t *testing.T) {
	if got := Text("a [b] `c`"); got != "a \\[b\\] \\`c\\`" {
		t.Errorf("got %q", got)
	}
}
