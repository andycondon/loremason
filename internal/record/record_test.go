package record

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		src := strings.ReplaceAll("---\nid: bel_7k3m9q\ncreated: 2026-11-22\nsupport:\n  - {id: s1}\n  - id: s2\n    rev: 2\n---\n\nBody\n---\nmore\n", "\n", eol)
		r, errs := Parse([]byte(src))
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		if r.Data["created"] != "2026-11-22" {
			t.Errorf("created is %#v", r.Data["created"])
		}
		if want := strings.ReplaceAll("\nBody\n---\nmore\n", "\n", eol); r.Body != want {
			t.Errorf("body is %q", r.Body)
		}
		if r.BodyLine != 9 {
			t.Errorf("body starts on line %d", r.BodyLine)
		}
		if got := r.Header.LineOf(Path{"support", "1", "rev"}); got != 7 {
			t.Errorf("rev is on line %d", got)
		}
		if got := r.Header.LineOf(Path{"support", "1", "nope"}); got != 6 {
			t.Errorf("a missing field points at line %d", got)
		}
	}
}

func TestParseBodyLine(t *testing.T) {
	for src, want := range map[string]int{
		"\ufeff---\nid: x\n---\n":         4,
		"---\nid: x\n---\n":               4,
		"---\nid: x\na: 1\n---\n\nText\n": 5,
	} {
		r, errs := Parse([]byte(src))
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		if r.BodyLine != want {
			t.Errorf("%q: body starts on line %d, want %d", src, r.BodyLine, want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for src, want := range map[string]string{
		"":                           "line 1: the file must start",
		"---\nid: x\n":               "line 1: the file must start",
		"hello\n---\n---\n":          "line 1: the file must start",
		"---\n---\n":                 "line 1: the header must be",
		"---\n- a\n---\n":            "line 1: the header must be",
		"---\na: 1\nb: [\n---\n":     "the header isn't valid YAML",
		"---\na: 1\na: 2\n---\n":     "line 3: `a` appears twice",
		"---\na: &x 1\nb: *x\n---\n": "line 2: YAML anchors",
		"---\na: 1\nb: \xff\n---\n":  "line 3: the file isn't valid UTF-8",
	} {
		_, errs := Parse([]byte(src))
		if len(errs) == 0 || !strings.Contains(errs[0].Error(), want) {
			t.Errorf("%q: got %v, want %q", src, errs, want)
		}
	}
}

func TestSplit(t *testing.T) {
	for _, c := range []struct {
		src, header, body string
		line              int
		ok                bool
	}{
		{"---\nname: x\n---\nBody\n", "name: x\n", "Body\n", 4, true},
		{"\ufeff---\nname: x\n---\nBody\n", "name: x\n", "Body\n", 4, true},
		{"---\r\nname: x\r\n---\r\nBody\r\n", "name: x\r\n", "Body\r\n", 4, true},
		{"---\nname: a: b\n---\n\nBody\n", "name: a: b\n", "\nBody\n", 4, true},
		{"Body only\n", "", "Body only\n", 1, false},
		{"---\nname: x\n", "", "---\nname: x\n", 1, false},
		{"", "", "", 1, false},
	} {
		header, body, line, ok := Split([]byte(c.src))
		if string(header) != c.header || string(body) != c.body || line != c.line || ok != c.ok {
			t.Errorf("Split(%q) = %q, %q, %d, %v; want %q, %q, %d, %v", c.src, header, body, line, ok, c.header, c.body, c.line, c.ok)
		}
	}
}

func TestFields(t *testing.T) {
	r, errs := Parse([]byte("---\nid: bel_7k3m9q\nrelies_on: bel_x\nsupport:\n  - {id: s1}\n  - plain\n  - id: s2\n---\n"))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	h := r.Header
	if h.Text("id") != "bel_7k3m9q" || h.Text("nope") != "" || h.KeyLine("support") != 4 || h.KeyLine("nope") != 1 {
		t.Error("field lookups are wrong")
	}
	single, _ := h.Get("relies_on")
	if items := single.Items(); len(items) != 1 || items[0].Path.String() != "relies_on" {
		t.Errorf("a single value is its own item: %v", items)
	}
	entries := h.Entries("support")
	if len(entries) != 2 || entries[1].Text("id") != "s2" || entries[1].Path.String() != "support[2]" || entries[1].Line() != 7 {
		t.Errorf("entries: %+v", entries)
	}
	if (Map{}).Text("id") != "" || len((Map{}).Entries("support")) != 0 {
		t.Error("the zero Map isn't empty")
	}
	if got := (Path{"options", "0", "for", "1"}).String(); got != "options[0].for[1]" {
		t.Errorf("path prints as %s", got)
	}
}

func TestParseFields(t *testing.T) {
	kvs, err := ParseFields("url: \"\"\ngoals: []\nb: 1\n")
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, kv := range kvs {
		keys = append(keys, kv.Key)
	}
	if strings.Join(keys, ",") != "url,goals,b" {
		t.Errorf("keys = %v", keys)
	}
	if got := Render(kvs[0].Key, kvs[0].Val); got != "url: \"\"\n" {
		t.Errorf("url rendered %q", got)
	}
	if got := Render(kvs[1].Key, kvs[1].Val); got != "goals: []\n" {
		t.Errorf("goals rendered %q", got)
	}
	if kvs, err := ParseFields(""); kvs != nil || err != nil {
		t.Errorf("empty: %v, %v", kvs, err)
	}
	for text, want := range map[string]string{
		"- a\n":        "line 1: must be a list of `field: value` lines",
		"a: 1\na: 2\n": "line 2: `a` appears twice",
	} {
		if _, err := ParseFields(text); err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %q", text, err, want)
		}
	}
	if _, err := ParseFields("a: [\n"); err == nil {
		t.Error("bad YAML gave no error")
	}
}

func TestParseDocument(t *testing.T) {
	m, data, errs := ParseDocument([]byte("a: 1\nb: [x, y]\nm:\n  q: 1\n  p: 2\n"))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if got := m.Fields(); !slices.Equal(got, []string{"a", "b", "m"}) {
		t.Errorf("fields = %v", got)
	}
	want := map[string]any{"a": 1, "b": []any{"x", "y"}, "m": map[string]any{"q": 1, "p": 2}}
	if !reflect.DeepEqual(data, want) {
		t.Errorf("data = %#v", data)
	}
	if m.KeyLine("b") != 2 || m.LineOf(Path{"b", "1"}) != 2 || m.LineOf(Path{"m", "p"}) != 5 {
		t.Error("lines are wrong")
	}
	v, _ := m.Get("m")
	nm, _ := v.Map()
	if got := nm.Fields(); !slices.Equal(got, []string{"q", "p"}) {
		t.Errorf("nested fields = %v", got)
	}
	for _, text := range []string{"", "# only a comment\n"} {
		m, data, errs := ParseDocument([]byte(text))
		if len(m.Fields()) != 0 || data != nil || len(errs) != 0 {
			t.Errorf("%q: %v, %v, %v", text, m.Fields(), data, errs)
		}
	}
	for _, c := range []struct {
		text, want string
		line, n    int
	}{
		{"- a\n", "", 1, 1},
		{"a: [\n", "isn't valid YAML", 0, 1},
		{"a: 1\na: 2\n", "appears twice", 2, 0},
		{"a: &x 1\nb: *x\n", "anchors", 1, 0},
	} {
		_, _, errs := ParseDocument([]byte(c.text))
		if len(errs) == 0 || (c.n > 0 && len(errs) != c.n) {
			t.Errorf("%q: errors = %v", c.text, errs)
			continue
		}
		if c.line > 0 && errs[0].Line != c.line {
			t.Errorf("%q: line %d, want %d", c.text, errs[0].Line, c.line)
		}
		if !strings.Contains(errs[0].Msg, c.want) {
			t.Errorf("%q: %q lacks %q", c.text, errs[0].Msg, c.want)
		}
	}
}

func TestMapFields(t *testing.T) {
	if len((Map{}).Fields()) != 0 {
		t.Error("the zero Map has fields")
	}
}

func TestScalar(t *testing.T) {
	r, errs := Parse([]byte("---\nid: bel_7k3m9q\ns: active\ni: 4\nb: true\nn: null\ne:\nl: [a]\nm: {a: b}\n---\n"))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for field, want := range map[string]string{"s": "active", "i": "4", "b": "true"} {
		v, _ := r.Header.Get(field)
		if got, ok := v.Scalar(); !ok || got != want {
			t.Errorf("Scalar of %s = %q, %v, want %q", field, got, ok, want)
		}
	}
	for _, field := range []string{"n", "e", "l", "m", "missing"} {
		v, _ := r.Header.Get(field)
		if got, ok := v.Scalar(); ok || got != "" {
			t.Errorf("Scalar of %s = %q, %v, want none", field, got, ok)
		}
	}
	if _, ok := (Value{}).Scalar(); ok {
		t.Error("the zero Value has a scalar")
	}
}
