package index

import (
	"reflect"
	"testing"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe"
)

func TestStageString(t *testing.T) {
	for _, tc := range []struct {
		s    Stage
		want string
	}{
		{StageIdeation, "ideation"},
		{StagePRD, "PRD"},
		{StageTasks, "tasks"},
		{StageBuilding, "building"},
		{StageMet, "every stage met"},
		{Stage(0), "Stage(0)"},
	} {
		if got := tc.s.String(); got != tc.want {
			t.Errorf("Stage(%d).String() = %q, want %q", uint8(tc.s), got, tc.want)
		}
	}
}

func sum(id, typ, status string) Summary {
	return Summary{ID: id, Type: typ, Title: "T " + id, Status: status, Path: "graph/" + typ + "/" + id + ".md"}
}

func sprd(id string, accepted bool) SpecPRD {
	st := "proposed"
	if accepted {
		st = "accepted"
	}
	return SpecPRD{Summary: sum(id, "prd", st), Accepted: accepted}
}

func sreq(id string, accepted, implemented bool, on ...string) SpecRequirement {
	st := "proposed"
	if accepted {
		st = "accepted"
	}
	return SpecRequirement{Summary: sum(id, "requirement", st), Accepted: accepted, On: on, Implemented: implemented}
}

func swork(id string, w graph.Work, any bool) SpecWork {
	return SpecWork{Summary: sum(id, "task", "accepted"), Work: w, ImplementsAny: any}
}

func met() Spec {
	return Spec{
		PRDs:         []SpecPRD{sprd("prd_b2b2b2", true)},
		Requirements: []SpecRequirement{sreq("req_r1r1r1", true, true, "prd_b2b2b2")},
		Works:        []SpecWork{swork("task_t1t1t1", graph.WorkFinished, true)},
	}
}

func TestSpecStage(t *testing.T) {
	const t1 = "task_t1t1t1"
	m := func(kind MissingKind, s Summary) Missing { return Missing{Kind: kind, Record: s} }
	prd := func(id string) Summary { return sprd(id, false).Summary }
	tsk := func(id string) Summary { return swork(id, graph.WorkNone, false).Summary }
	tracked := func() Spec {
		s := met()
		s.Works = []SpecWork{swork(t1, graph.WorkTracked, true)}
		return s
	}
	one := func(sh observe.Shown) Known { return Known{Refreshed: map[string]observe.Shown{t1: sh}} }
	open := observe.Shown{State: "open"}
	offline := observe.Shown{Notice: "not refreshed: offline"}
	notFound := observe.Shown{NotFound: true, Notice: "not found"}
	closed := observe.Shown{State: "closed", Closed: true}
	noticed := observe.Shown{State: "closed", Closed: true, Notice: "copy from yesterday"}
	building := func(sh *observe.Shown) StageReport {
		return StageReport{Stage: StageBuilding, Missing: []Missing{{Kind: NotDone, Record: tsk(t1), Shown: sh}}}
	}

	for _, tc := range []struct {
		name string
		spec func() Spec
		k    Known
		want StageReport
	}{
		{"no PRD", func() Spec { return Spec{} }, Known{},
			StageReport{Stage: StageIdeation, Missing: []Missing{{Kind: NoPRD}}}},
		{"requirements, no PRD", func() Spec {
			return Spec{Requirements: []SpecRequirement{sreq("req_r1r1r1", true, false)}}
		}, Known{}, StageReport{Stage: StageIdeation, Missing: []Missing{{Kind: NoPRD}}}},
		{"proposed PRD with requirements", func() Spec {
			return Spec{PRDs: []SpecPRD{sprd("prd_b2b2b2", false)}, Requirements: []SpecRequirement{sreq("req_r1r1r1", false, false, "prd_b2b2b2")}}
		}, Known{}, StageReport{Stage: StagePRD, Missing: []Missing{m(PRDNotAccepted, prd("prd_b2b2b2"))}}},
		{"accepted PRD, no requirements", func() Spec { s := met(); s.Requirements = nil; return s }, Known{},
			StageReport{Stage: StagePRD, Missing: []Missing{m(PRDNoRequirements, sprd("prd_b2b2b2", true).Summary)}}},
		{"accepted PRD, only a requirement on the initiative", func() Spec {
			s := met()
			s.Requirements = []SpecRequirement{sreq("req_r1r1r1", true, true)}
			return s
		}, Known{}, StageReport{Stage: StagePRD, Missing: []Missing{m(PRDNoRequirements, sprd("prd_b2b2b2", true).Summary)}}},
		{"accepted and proposed PRD", func() Spec {
			s := met()
			s.PRDs = append(s.PRDs, sprd("prd_c3c3c3", false))
			s.Requirements = append(s.Requirements, sreq("req_r2r2r2", false, true, "prd_c3c3c3"))
			return s
		}, Known{}, StageReport{Stage: StagePRD, Missing: []Missing{m(PRDNotAccepted, prd("prd_c3c3c3"))}}},
		{"proposed PRD beside an accepted one with a requirement no task implements", func() Spec {
			s := met()
			s.PRDs = append(s.PRDs, sprd("prd_c3c3c3", false))
			s.Requirements = append(s.Requirements,
				sreq("req_r2r2r2", true, false, "prd_b2b2b2"),
				sreq("req_r3r3r3", false, false, "prd_c3c3c3"))
			return s
		}, Known{}, StageReport{Stage: StagePRD, Missing: []Missing{
			m(PRDNotAccepted, prd("prd_c3c3c3")), m(Unimplemented, sreq("req_r2r2r2", true, false).Summary)}}},
		{"PRD stage, kind then ID", func() Spec {
			return Spec{
				PRDs: []SpecPRD{sprd("prd_b2b2b2", true), sprd("prd_c3c3c3", false), sprd("prd_d4d4d4", false), sprd("prd_e5e5e5", true)},
				Requirements: []SpecRequirement{
					sreq("req_r1r1r1", true, true, "prd_b2b2b2", "prd_c3c3c3"),
					sreq("req_r2r2r2", false, false),
				},
			}
		}, Known{}, StageReport{Stage: StagePRD, Missing: []Missing{
			m(PRDNotAccepted, prd("prd_c3c3c3")), m(PRDNotAccepted, prd("prd_d4d4d4")),
			m(PRDNoRequirements, prd("prd_d4d4d4")), m(PRDNoRequirements, sprd("prd_e5e5e5", true).Summary)}}},
		{"accepted PRD, requirements, no tasks", func() Spec { s := met(); s.Works = nil; s.Requirements[0].Implemented = false; return s }, Known{},
			StageReport{Stage: StageTasks, Missing: []Missing{m(Unimplemented, sreq("req_r1r1r1", true, false).Summary)}}},
		{"superseded-only link implements nothing", func() Spec {
			s := met()
			s.Works = append(s.Works, swork("task_t2t2t2", graph.WorkUnfinished, false))
			return s
		}, Known{}, StageReport{Stage: StageTasks, Missing: []Missing{m(ImplementsNothing, tsk("task_t2t2t2"))}}},
		{"tasks, kind then ID", func() Spec {
			s := met()
			s.Requirements = []SpecRequirement{
				sreq("req_r1r1r1", true, true, "prd_b2b2b2"),
				sreq("req_r2r2r2", true, false, "prd_b2b2b2"),
				sreq("req_r3r3r3", true, false),
				sreq("req_r4r4r4", false, false, "prd_b2b2b2"),
			}
			s.Works = []SpecWork{
				swork("task_t1t1t1", graph.WorkFinished, false),
				swork("task_t2t2t2", graph.WorkUnfinished, false),
				swork("task_t3t3t3", graph.WorkUnfinished, true),
				swork("task_t4t4t4", graph.WorkUnfinished, false),
				swork("task_t5t5t5", graph.WorkTracked, false),
			}
			return s
		}, Known{Refreshed: map[string]observe.Shown{"task_t5t5t5": closed}},
			StageReport{Stage: StageTasks, Missing: []Missing{
				m(Unimplemented, Summary{ID: "req_r2r2r2", Type: "requirement", Title: "T req_r2r2r2", Status: "accepted", Path: "graph/requirement/req_r2r2r2.md"}),
				m(Unimplemented, Summary{ID: "req_r4r4r4", Type: "requirement", Title: "T req_r4r4r4", Status: "proposed", Path: "graph/requirement/req_r4r4r4.md"}),
				m(ImplementsNothing, tsk("task_t2t2t2")), m(ImplementsNothing, tsk("task_t4t4t4"))}}},
		{"a work not done", func() Spec {
			s := met()
			s.Works = []SpecWork{swork(t1, graph.WorkUnfinished, true)}
			return s
		}, Known{}, building(nil)},
		{"tracked, open", tracked, one(open), building(&open)},
		{"tracked, no state", tracked, one(offline), building(&offline)},
		{"tracked, not found", tracked, one(notFound), building(&notFound)},
		{"tracked, nothing shown", tracked, Known{}, building(nil)},
		{"tracked, closed only in held", tracked, Known{Held: map[string]observe.Shown{t1: closed}}, building(nil)},
		{"tracked, closed, no notice", tracked, one(closed), StageReport{Stage: StageMet}},
		{"tracked, closed with a notice", tracked, one(noticed),
			StageReport{Stage: StageMet, RestsOn: []Rested{{Work: sum(t1, "task", "accepted"), Shown: &noticed}}}},
		{"a noticed closed copy at an earlier stage isn't rested on", func() Spec { s := tracked(); s.PRDs = []SpecPRD{sprd("prd_b2b2b2", false)}; return s }, one(noticed),
			StageReport{Stage: StagePRD, Missing: []Missing{m(PRDNotAccepted, prd("prd_b2b2b2"))}}},
		{"building lists only the work not done", func() Spec {
			s := met()
			s.Works = []SpecWork{swork(t1, graph.WorkTracked, true), swork("task_t2t2t2", graph.WorkUnfinished, true)}
			return s
		}, one(noticed), StageReport{Stage: StageBuilding, Missing: []Missing{m(NotDone, tsk("task_t2t2t2"))}}},
		{"building lists every work not done", func() Spec {
			s := met()
			s.Works = []SpecWork{swork(t1, graph.WorkTracked, true), swork("task_t2t2t2", graph.WorkUnfinished, true), swork("task_t3t3t3", graph.WorkFinished, true)}
			return s
		}, one(open), StageReport{Stage: StageBuilding, Missing: []Missing{{Kind: NotDone, Record: tsk(t1), Shown: &open}, m(NotDone, tsk("task_t2t2t2"))}}},
		{"every exit met", met, Known{}, StageReport{Stage: StageMet}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.spec()
			before := tc.spec()
			got := s.Stage(tc.k)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Stage = %+v, want %+v", got, tc.want)
			}
			if again := s.Stage(tc.k); !reflect.DeepEqual(again, got) {
				t.Errorf("second Stage = %+v, want %+v", again, got)
			}
			if !reflect.DeepEqual(s, before) {
				t.Errorf("Stage changed the spec: %+v, want %+v", s, before)
			}
		})
	}
}

func TestSpecAnyAccepted(t *testing.T) {
	req := func(accepted bool) SpecRequirement { return SpecRequirement{Accepted: accepted} }
	for _, c := range []struct {
		name string
		reqs []SpecRequirement
		want bool
	}{
		{"none", nil, false},
		{"none accepted", []SpecRequirement{req(false), req(false)}, false},
		{"some accepted", []SpecRequirement{req(false), req(true)}, true},
		{"all accepted", []SpecRequirement{req(true)}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := (&Spec{Requirements: c.reqs}).AnyAccepted(); got != c.want {
				t.Errorf("AnyAccepted = %v, want %v", got, c.want)
			}
		})
	}
}

func TestStageReportBuilding(t *testing.T) {
	nd := func(id string) Missing { return Missing{Kind: NotDone, Record: sum(id, "task", "accepted")} }
	three := StageReport{Stage: StageBuilding, Missing: []Missing{nd("task_t1t1t1"), nd("task_t2t2t2"), nd("task_t3t3t3")}}
	for _, c := range []struct {
		name       string
		rep        StageReport
		inProgress []Summary
		want       BuildingCount
	}{
		{"three not done, one in progress", three, []Summary{sum("task_t2t2t2", "task", "accepted"), sum("task_t9t9t9", "task", "accepted")}, BuildingCount{NotDone: 3, InProgress: 1}},
		{"none in progress", three, nil, BuildingCount{NotDone: 3}},
		{"another stage", StageReport{Stage: StageTasks, Missing: []Missing{{Kind: ImplementsNothing, Record: sum("task_t1t1t1", "task", "accepted")}}},
			[]Summary{sum("task_t1t1t1", "task", "accepted")}, BuildingCount{}},
		{"met", StageReport{Stage: StageMet}, nil, BuildingCount{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.rep.Building(c.inProgress); got != c.want {
				t.Errorf("Building = %+v, want %+v", got, c.want)
			}
		})
	}
}

// A loose idea changes neither the stage nor what it lists as missing: the
// stage reads only the spec's types.
func TestSpecStageIgnoresLooseIdeas(t *testing.T) {
	files := func(withIdea bool) map[string]string {
		f := map[string]string{
			"initiative/" + iniA + ".md": initiative(iniA, "alpha"),
			"prd/prd_b2b2b2.md":          withList(record("prd_b2b2b2", "PRD B", "status: accepted", "part_of: "+iniA), "- req_r1r1r1: s req_r1r1r1"),
			"requirement/req_r1r1r1.md":  record("req_r1r1r1", "Req req_r1r1r1", "statement: s req_r1r1r1", "part_of: [prd_b2b2b2]"),
		}
		if withIdea {
			f["idea/idea_c1c1c1.md"] = idea("idea_c1c1c1", "A thought", iniA, "open")
		}
		return f
	}
	stage := func(withIdea bool) (StageReport, *View) {
		w := newWS(t, files(withIdea))
		valid(t, w)
		v := where(t, open(t, w), "alpha")
		return v.Spec.Stage(Known{}), v
	}
	without, _ := stage(false)
	with, v := stage(true)
	if ids(v.Loose) != "idea_c1c1c1" {
		t.Fatalf("loose = %q, want idea_c1c1c1", ids(v.Loose))
	}
	if !reflect.DeepEqual(with, without) {
		t.Errorf("stage with a loose idea = %+v, without = %+v", with, without)
	}
	if with.Stage != StageTasks {
		t.Errorf("stage = %v, want tasks", with.Stage)
	}
	for _, m := range with.Missing {
		if m.Record.ID == "idea_c1c1c1" {
			t.Errorf("the idea is listed as missing: %+v", m)
		}
	}
}
