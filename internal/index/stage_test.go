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
		{StageRequirements, "requirements accepted"},
		{StageDesign, "design doc"},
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
		Designed:     true,
		Works:        []SpecWork{swork("task_t1t1t1", graph.WorkFinished, true)},
	}
}

func TestSpecStage(t *testing.T) {
	const t1 = "task_t1t1t1"
	m := func(kind MissingKind, s Summary) Missing { return Missing{Kind: kind, Record: s} }
	prd := func(id string) Summary { return sprd(id, false).Summary }
	req := func(id string) Summary { return sreq(id, false, false).Summary }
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
			return Spec{Requirements: []SpecRequirement{sreq("req_r1r1r1", true, false)}, Designed: true}
		}, Known{}, StageReport{Stage: StageIdeation, Missing: []Missing{{Kind: NoPRD}}}},
		{"proposed PRD, proposed requirement", func() Spec {
			return Spec{PRDs: []SpecPRD{sprd("prd_b2b2b2", false)}, Requirements: []SpecRequirement{sreq("req_r1r1r1", false, false, "prd_b2b2b2")}}
		}, Known{}, StageReport{Stage: StagePRD, Missing: []Missing{m(PRDNotAccepted, prd("prd_b2b2b2")), m(RequirementNotAccepted, req("req_r1r1r1"))}}},
		{"PRD stage lists each unaccepted PRD's requirements once", func() Spec {
			return Spec{
				PRDs: []SpecPRD{sprd("prd_b2b2b2", true), sprd("prd_c3c3c3", false), sprd("prd_d4d4d4", false)},
				Requirements: []SpecRequirement{
					sreq("req_r1r1r1", false, false, "prd_c3c3c3", "prd_d4d4d4"),
					sreq("req_r2r2r2", false, false),
					sreq("req_r3r3r3", true, false, "prd_c3c3c3"),
					sreq("req_r4r4r4", false, false, "prd_b2b2b2"),
				},
			}
		}, Known{}, StageReport{Stage: StagePRD, Missing: []Missing{m(PRDNotAccepted, prd("prd_c3c3c3")), m(PRDNotAccepted, prd("prd_d4d4d4")), m(RequirementNotAccepted, req("req_r1r1r1"))}}},
		{"accepted PRD, no requirements", func() Spec { s := met(); s.Requirements = nil; return s }, Known{},
			StageReport{Stage: StageRequirements, Missing: []Missing{{Kind: NoRequirements}}}},
		{"some requirements not accepted, one leaning", func() Spec {
			s := met()
			leaning := sreq("req_r2r2r2", false, false, "prd_b2b2b2")
			leaning.Status = "leaning"
			s.Requirements = []SpecRequirement{sreq("req_r1r1r1", true, true, "prd_b2b2b2"), leaning, sreq("req_r3r3r3", false, false, "prd_b2b2b2")}
			return s
		}, Known{}, StageReport{Stage: StageRequirements, Missing: []Missing{
			m(RequirementNotAccepted, Summary{ID: "req_r2r2r2", Type: "requirement", Title: "T req_r2r2r2", Status: "leaning", Path: "graph/requirement/req_r2r2r2.md"}),
			m(RequirementNotAccepted, req("req_r3r3r3"))}}},
		{"no design", func() Spec { s := met(); s.Designed = false; return s }, Known{},
			StageReport{Stage: StageDesign, Missing: []Missing{{Kind: NoDesign}}}},
		{"tasks, kind then ID", func() Spec {
			s := met()
			s.Requirements = []SpecRequirement{
				sreq("req_r1r1r1", true, true, "prd_b2b2b2"),
				sreq("req_r2r2r2", true, false, "prd_b2b2b2"),
				sreq("req_r3r3r3", true, false),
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
				m(Unimplemented, Summary{ID: "req_r3r3r3", Type: "requirement", Title: "T req_r3r3r3", Status: "accepted", Path: "graph/requirement/req_r3r3r3.md"}),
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
		{"a noticed closed copy at an earlier stage isn't rested on", func() Spec { s := tracked(); s.Designed = false; return s }, one(noticed),
			StageReport{Stage: StageDesign, Missing: []Missing{{Kind: NoDesign}}}},
		{"building lists only the work not done", func() Spec {
			s := met()
			s.Works = []SpecWork{swork(t1, graph.WorkTracked, true), swork("task_t2t2t2", graph.WorkUnfinished, true)}
			return s
		}, one(noticed), StageReport{Stage: StageBuilding, Missing: []Missing{m(NotDone, tsk("task_t2t2t2"))}}},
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
