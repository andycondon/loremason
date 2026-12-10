package pinning

import (
	"errors"
	"strings"
	"testing"

	"github.com/andycondon/loremason/internal/fingerprint"
	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/testws"
)

const watchingPart = "---\nid: part_h4n7kq\ntitle: AC100\nmanufacturer: Acme\npart_number: AC100\nlifecycle: active\ndatasheets: [art_aaaaaa]\ncreated: 2026-11-22\n---\n\nA part.\n"

// sheetWithPart is heldWorkspace plus a part citing the sheet.
func sheetWithPart(t *testing.T, sumLine string) *testws.Workspace {
	t.Helper()
	w := heldWorkspace(t, sumLine)
	w.Write("part/part_h4n7kq.md", watchingPart)
	return w
}

// ackedOf is the acked each link in the file records, in file order.
func ackedOf(t *testing.T, w *testws.Workspace, id string) []fingerprint.FP {
	t.Helper()
	var out []fingerprint.FP
	for _, e := range checked(t, w).Graph.Node(id).Outgoing {
		if e.Watches() {
			out = append(out, e.State.Acked)
		}
	}
	return out
}

func fp(t *testing.T, s string) fingerprint.FP {
	t.Helper()
	f, err := fingerprint.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAcknowledgingAChangeFlagsLinksNotYetStamped(t *testing.T) {
	t.Run("a file, through Rehash", func(t *testing.T) {
		w := sheetWithPart(t, "sha256: \""+strings.Repeat("0", 64)+"\"\n")
		old, _ := checked(t, w).Graph.Node("art_aaaaaa").Outside()
		if got := ackedOf(t, w, "part_h4n7kq"); len(got) != 1 || !got[0].IsZero() {
			t.Fatalf("setup: acked = %v", got)
		}
		p, err := rehash(t, w, "art_aaaaaa")
		if err != nil {
			t.Fatal(err)
		}
		if err := Apply(w.Root, p); err != nil {
			t.Fatal(err)
		}
		if got := ackedOf(t, w, "part_h4n7kq"); len(got) != 1 || got[0] != old.Acked {
			t.Errorf("acked = %v, want the replaced %s", got, old.Acked)
		}
		res := checked(t, w)
		for _, e := range res.Graph.Node("part_h4n7kq").Outgoing {
			if o, _ := e.Target.Outside(); e.State.Acked == o.Acked {
				t.Error("the replaced value should differ from the new acknowledgement")
			}
		}
	})
	t.Run("an issue, through AcknowledgeChange", func(t *testing.T) {
		w := testws.New(t, map[string]string{
			"artifact/art_a1a1a1.md": promotedIssue,
			"task/task_9w4hzd.md":    hollowedTask(),
			"plan/plan_k2x8wd.md":    promotedPlan,
		})
		sync(t, w)
		w.Edit("artifact/art_a1a1a1.md", "created:", "acked_fp: \"fp1:aaaaaaaaaaaa\"\ncreated:")
		res := checked(t, w)
		p, err := AcknowledgeChange(res.Graph.Node("art_a1a1a1"), fp(t, "fp1:bbbbbbbbbbbb"), res.Broken(), graph.Ref{})
		if err != nil {
			t.Fatal(err)
		}
		if err := Apply(w.Root, p); err != nil {
			t.Fatal(err)
		}
		if got := w.Read("artifact/art_a1a1a1.md"); !strings.Contains(got, `acked_fp: "fp1:bbbbbbbbbbbb"`) || strings.Contains(got, "acked_via") {
			t.Errorf("artifact:\n%s", got)
		}
		if got := ackedOf(t, w, "plan_k2x8wd"); len(got) != 1 || got[0] != fp(t, "fp1:aaaaaaaaaaaa") {
			t.Errorf("acked = %v, want the replaced fp1:aaaaaaaaaaaa", got)
		}
	})
	t.Run("a broken watcher refuses", func(t *testing.T) {
		w := sheetWithPart(t, "sha256: \""+strings.Repeat("0", 64)+"\"\n")
		res := checked(t, w)
		n := res.Graph.Node("art_aaaaaa")
		_, err := Rehash(n, Broken{"graph/part/part_h4n7kq.md": true}, diskOf(w).Sum, graph.Ref{})
		want := "graph/part/part_h4n7kq.md has errors; fix them first (see mason validate): it follows art_aaaaaa and would miss this change"
		if err == nil || err.Error() != want {
			t.Errorf("err = %v, want %q", err, want)
		}
	})
}

func TestAFirstAcknowledgementStampsTheNewValue(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_9w4hzd.md":    hollowedTask(),
		"plan/plan_k2x8wd.md":    promotedPlan,
	})
	sync(t, w)
	res := checked(t, w)
	a := fp(t, "fp1:aaaaaaaaaaaa")
	p, err := Acknowledge(res.Graph.Node("art_a1a1a1"), a, res.Broken())
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	if got := ackedOf(t, w, "plan_k2x8wd"); len(got) != 1 || got[0] != a {
		t.Errorf("acked = %v, want %s", got, a)
	}
	t.Run("a broken watcher is skipped", func(t *testing.T) {
		w := testws.New(t, map[string]string{
			"artifact/art_a1a1a1.md": promotedIssue,
			"task/task_9w4hzd.md":    hollowedTask(),
			"plan/plan_k2x8wd.md":    promotedPlan,
		})
		sync(t, w)
		res := checked(t, w)
		p, err := Acknowledge(res.Graph.Node("art_a1a1a1"), a, Broken{"graph/plan/plan_k2x8wd.md": true})
		if err != nil {
			t.Fatal(err)
		}
		for _, act := range p.Actions {
			if strings.Contains(act.Path, "plan_k2x8wd") {
				t.Errorf("touched the broken plan: %v", act)
			}
		}
	})
}

func TestRehashWritesAckedVia(t *testing.T) {
	// The default types give no file artifact an acked_via field, so the
	// via is written for an issue's artifact, which has one.
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_9w4hzd.md":    hollowedTask(),
	})
	sync(t, w)
	w.Edit("artifact/art_a1a1a1.md", "created:", "acked_fp: \"fp1:aaaaaaaaaaaa\"\ncreated:")
	res := checked(t, w)
	n := res.Graph.Node("art_a1a1a1")
	via := graph.Ref{Name: "ev_m3q8vb"}
	if n.Type().AckViaField == "" {
		t.Skip("no ack_via_field")
	}
	p, err := AcknowledgeChange(n, fp(t, "fp1:bbbbbbbbbbbb"), res.Broken(), via)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(w.Root, p); err != nil {
		t.Fatal(err)
	}
	if got := w.Read("artifact/art_a1a1a1.md"); !strings.Contains(got, "acked_via") {
		t.Errorf("no acked_via:\n%s", got)
	}
}

func TestSyncRecordsAckedOnWatchingLinks(t *testing.T) {
	w := sheetWithPart(t, "sha256: \""+testws.SumHex([]byte("first"))+"\"\n")
	p := sync(t, w)
	if !strings.Contains(actions(p), "record `datasheets[0]` as checked against art_aaaaaa's acknowledgement") {
		t.Errorf("actions:\n%s", actions(p))
	}
	o, _ := checked(t, w).Graph.Node("art_aaaaaa").Outside()
	if got := ackedOf(t, w, "part_h4n7kq"); len(got) != 1 || got[0] != o.Acked || o.Acked.IsZero() {
		t.Errorf("acked = %v, want %s", got, o.Acked)
	}
	if p := sync(t, w); !p.Empty() {
		t.Errorf("second sync:\n%s", actions(p))
	}

	t.Run("a bare link pinned and stamped in one sync", func(t *testing.T) {
		w := testws.New(t, map[string]string{
			"artifact/art_a1a1a1.md": promotedIssue + "",
			"task/task_9w4hzd.md":    hollowedTask(),
			"plan/plan_k2x8wd.md":    promotedPlan,
		})
		w.Edit("artifact/art_a1a1a1.md", "created:", "acked_fp: \"fp1:aaaaaaaaaaaa\"\ncreated:")
		sync(t, w)
		got := w.Read("plan/plan_k2x8wd.md")
		if !strings.Contains(got, "rev: 1") || !strings.Contains(got, `acked: "fp1:aaaaaaaaaaaa"`) {
			t.Errorf("plan:\n%s", got)
		}
		if p := sync(t, w); !p.Empty() {
			t.Errorf("second sync:\n%s", actions(p))
		}
	})
}

func TestSyncDropsAckedFromALinkThatNoLongerWatches(t *testing.T) {
	// A part's datasheets link stops watching when it leads to a record that
	// holds no outside source: point it at the plan instead.
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_9w4hzd.md":    hollowedTask(),
		"plan/plan_k2x8wd.md":    promotedPlan,
	})
	w.Edit("artifact/art_a1a1a1.md", "created:", "acked_fp: \"fp1:aaaaaaaaaaaa\"\ncreated:")
	sync(t, w)
	// The task stops being tracked: the plan's link no longer watches.
	w.Edit("task/task_9w4hzd.md", "tracked_in: [art_a1a1a1]\n", "")
	p := sync(t, w)
	if !strings.Contains(actions(p), "drop acked from `derived_from`") && !strings.Contains(actions(p), "drop acked") {
		t.Errorf("actions:\n%s", actions(p))
	}
	if got := w.Read("plan/plan_k2x8wd.md"); strings.Contains(got, "acked:") {
		t.Errorf("acked kept:\n%s", got)
	}
	if got := w.Read("plan/plan_k2x8wd.md"); !strings.Contains(got, "rev: 1") {
		t.Errorf("pin lost:\n%s", got)
	}
}

func TestSyncKeepsAckedWhenItMovesAPin(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_9w4hzd.md":    hollowedTask(),
		"plan/plan_k2x8wd.md":    promotedPlan,
	})
	w.Edit("artifact/art_a1a1a1.md", "created:", "acked_fp: \"fp1:aaaaaaaaaaaa\"\ncreated:")
	sync(t, w)
	before := w.Read("plan/plan_k2x8wd.md")
	if !strings.Contains(before, "acked:") {
		t.Fatalf("setup:\n%s", before)
	}
	revise(t, w, "task_9w4hzd", false)
	sync(t, w)
	after := w.Read("plan/plan_k2x8wd.md")
	if !strings.Contains(after, `acked: "fp1:aaaaaaaaaaaa"`) || after == before {
		t.Errorf("plan:\n%s", after)
	}
}

func TestAcknowledgeChangeRefuses(t *testing.T) {
	w := testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_9w4hzd.md":    hollowedTask(),
	})
	w.Edit("artifact/art_a1a1a1.md", "created:", "acked_fp: \"fp1:aaaaaaaaaaaa\"\ncreated:")
	res := checked(t, w)
	n := res.Graph.Node("art_a1a1a1")
	if p, err := AcknowledgeChange(n, fp(t, "fp1:aaaaaaaaaaaa"), res.Broken(), graph.Ref{}); !errors.Is(err, ErrSameAck) || p != nil {
		t.Errorf("same: %v, %v", p, err)
	}
	w = testws.New(t, map[string]string{
		"artifact/art_a1a1a1.md": promotedIssue,
		"task/task_9w4hzd.md":    strings.Replace(hollowedTask(), "created: 2026-11-22\n", "issue_fp: \"fp1:bbbbbbbbbbbb\"\ncreated: 2026-11-22\n", 1),
	})
	res = checked(t, w)
	_, err := AcknowledgeChange(res.Graph.Node("art_a1a1a1"), fp(t, "fp1:cccccccccccc"), res.Broken(), graph.Ref{})
	var old *OldAckError
	if !errors.As(err, &old) {
		t.Errorf("err = %v", err)
	}
}
