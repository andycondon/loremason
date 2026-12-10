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

func TestSinceIgnoresLines(t *testing.T) {
	var before, l List
	before.Errorf(Pos{Path: "task/task_a.md", Line: 3}, "bad")
	l.Errorf(Pos{Path: "task/task_a.md", Line: 9}, "bad")
	if got := l.Since(before); len(got) != 0 {
		t.Errorf("Since = %v, want none", got)
	}
}

func TestSinceCountsRepeats(t *testing.T) {
	var before, l List
	before.Errorf(Pos{Path: "task/task_a.md", Line: 1}, "bad")
	l.Errorf(Pos{Path: "task/task_a.md", Line: 1}, "bad")
	l.Errorf(Pos{Path: "task/task_a.md", Line: 2}, "bad")
	got := l.Since(before)
	if len(got) != 1 || got[0].Line != 2 {
		t.Errorf("Since = %v, want the second repeat at line 2", got)
	}
}

func TestSinceComparesSeverity(t *testing.T) {
	var before, l List
	before.Errorf(Pos{Path: "task/task_a.md", Line: 1}, "x")
	l.Errorf(Pos{Path: "task/task_a.md", Line: 1}, "x")
	l.Warnf(Pos{Path: "task/task_a.md", Line: 2}, "x")
	l.Errorf(Pos{Path: "task/task_a.md", Line: 3}, "y")
	got := l.Since(before)
	if len(got) != 2 {
		t.Fatalf("Since = %v, want 2", got)
	}
	if got[0].Severity != Warning || got[0].Line != 2 {
		t.Errorf("got[0] = %+v, want the warning at line 2", got[0])
	}
	if got[1].Msg != "y" || got[1].Line != 3 {
		t.Errorf("got[1] = %+v, want y at line 3 (order kept)", got[1])
	}
}
