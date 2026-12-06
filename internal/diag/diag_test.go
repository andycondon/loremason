package diag

import "testing"

func TestContentf(t *testing.T) {
	var l List
	at := Pos{Path: "task/task_a.md", Line: 3}
	l.Errorf(at, "e")
	l.Fixablef(at, "f")
	l.Contentf(at, "c %d", 1)
	l.Warnf(at, "w")
	if l[2].Severity != Content || l[2].Msg != "c 1" {
		t.Errorf("got %+v", l[2])
	}
	if got := l[2].String(); got != "task/task_a.md:3: error: c 1" {
		t.Errorf("String = %q", got)
	}
	if errs, warns := l.Count(); errs != 3 || warns != 1 {
		t.Errorf("Count = %d, %d", errs, warns)
	}
}
