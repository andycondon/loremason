package words

import "testing"

func TestAndList(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"a"}, "a"},
		{[]string{"a", "b"}, "a and b"},
		{[]string{"a", "b", "c"}, "a, b and c"},
	} {
		if got := AndList(c.in); got != c.want {
			t.Errorf("AndList(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestOrList(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"a"}, "a"},
		{[]string{"a", "b"}, "a or b"},
		{[]string{"a", "b", "c"}, "a, b or c"},
	} {
		if got := OrList(c.in); got != c.want {
			t.Errorf("OrList(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestArticle(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string
	}{
		{"initiative", "an initiative"},
		{"option", "an option"},
		{"finding", "a finding"},
		{"task", "a task"},
		{"", "a "},
	} {
		if got := Article(c.in); got != c.want {
			t.Errorf("Article(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPlural(t *testing.T) {
	for _, c := range []struct {
		n    int
		want string
	}{{0, "0 warnings"}, {1, "1 warning"}, {2, "2 warnings"}} {
		if got := Plural(c.n, "warning"); got != c.want {
			t.Errorf("Plural(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestOrDash(t *testing.T) {
	if OrDash("") != "-" || OrDash("accepted") != "accepted" {
		t.Errorf("OrDash: %q, %q", OrDash(""), OrDash("accepted"))
	}
}

func TestRecordLine(t *testing.T) {
	if got, want := RecordLine("a_1", "task", "", "T"), "a_1  task  -  T"; got != want {
		t.Errorf("RecordLine = %q, want %q", got, want)
	}
	if got, want := RecordLine("a_1", "task", "done", "T"), "a_1  task  done  T"; got != want {
		t.Errorf("RecordLine = %q, want %q", got, want)
	}
}
