package index

import (
	"database/sql"
	"fmt"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe"
)

// Stage is an initiative's stage: the first whose exit isn't met.
type Stage uint8

const (
	StageIdeation Stage = iota + 1 // no PRD in force
	StagePRD                       // a PRD in force isn't accepted, or has no requirement in force; what an accepted one still lacks is listed too
	StageTasks                     // a requirement under a PRD in force no work implements, or a work not done that implements none
	StageBuilding                  // a work in force isn't done
	StageMet                       // every exit met
)

// String is how where names the stage: "ideation", "PRD", "tasks",
// "building", "every stage met".
func (s Stage) String() string {
	switch s {
	case StageIdeation:
		return "ideation"
	case StagePRD:
		return "PRD"
	case StageTasks:
		return "tasks"
	case StageBuilding:
		return "building"
	case StageMet:
		return "every stage met"
	}
	return fmt.Sprintf("Stage(%d)", uint8(s))
}

// MissingKind is what one missing item says.
type MissingKind uint8

const (
	NoPRD             MissingKind = iota + 1 // no record
	PRDNotAccepted                           // Record is the PRD
	PRDNoRequirements                        // Record is the PRD; no requirement in force is part of it
	Unimplemented                            // Record is a requirement under a PRD in force that no work in force implements
	ImplementsNothing                        // Record is a work not done that implements no requirement (SpecWork.ImplementsAny)
	NotDone                                  // Record is a work in force not done; Shown says more for a tracked one
)

// Missing is one thing to do to leave the stage.
type Missing struct {
	Kind   MissingKind
	Record Summary        // zero for NoPRD
	Shown  *observe.Shown // for a tracked work, what the refresh showed; nil when not tracked or it showed nothing
}

// Rested is a tracked work counted done on a copy the provider gave a notice
// for, such as one fetched before GitHub couldn't be reached.
type Rested struct {
	Work  Summary
	Shown *observe.Shown // never nil
}

// StageReport is the stage, what is missing to leave it, and, at StageMet,
// the tracked works whose done rests on a noticed copy.
type StageReport struct {
	Stage   Stage
	Missing []Missing // in the order of MissingKind, then by ID; empty at StageMet
	RestsOn []Rested  // by ID; only at StageMet
}

// BuildingCount is the building stage's summary: how many works are not
// done, and how many of those are in progress.
type BuildingCount struct {
	NotDone, InProgress int
}

// Building counts the NotDone items in r, and of those the ones in
// inProgress (View.InProgress). It is zero away from StageBuilding.
func (r StageReport) Building(inProgress []Summary) BuildingCount {
	active := make(map[string]bool, len(inProgress))
	for _, s := range inProgress {
		active[s.ID] = true
	}
	var c BuildingCount
	for _, m := range r.Missing {
		if m.Kind != NotDone {
			continue
		}
		c.NotDone++
		if active[m.Record.ID] {
			c.InProgress++
		}
	}
	return c
}

// Spec is what the stage is read from: the initiative's spec records in force.
type Spec struct {
	PRDs         []SpecPRD         // member PRDs in force, by ID
	Requirements []SpecRequirement // requirements in force part of a PRD in PRDs or of the initiative, by ID
	Works        []SpecWork        // member works in force, by ID
}

// SpecPRD is a PRD in force in a Spec.
type SpecPRD struct {
	Summary
	Accepted bool
}

// SpecRequirement is a requirement in force in a Spec.
type SpecRequirement struct {
	Summary
	Accepted    bool
	On          []string // the IDs of the PRDs in PRDs it is part of, by ID; empty when only on the initiative
	Implemented bool     // a work in force, in any initiative, links to it by RequiresLink.Edge
}

// UnderPRD reports whether r is part of a PRD in force. One filed only on
// the initiative isn't, and Stage skips it.
func (r SpecRequirement) UnderPRD() bool { return len(r.On) > 0 }

// SpecWork is a work in force in a Spec.
type SpecWork struct {
	Summary
	Work graph.Work
	// ImplementsAny: one of its links by RequiresLink.Edge leads to a
	// requirement in force under a PRD in force (graph.Node.RequiredLinkMet),
	// the definition validate's requires_link warning reads too.
	ImplementsAny bool
}

// AnyAccepted reports whether a requirement in Requirements is accepted: one
// in force, on the initiative or on a PRD in force, reading the status it
// holds (graph.Node.HeldStatus), so one under a PRD is accepted only when the
// PRD is.
func (s *Spec) AnyAccepted() bool {
	for _, r := range s.Requirements {
		if r.Accepted {
			return true
		}
	}
	return false
}

// Stage decides the stage, in the order of the constants. A work is done
// when judge(id, Work, k.Refreshed) says so (works are members, so the
// refresh covers them). It changes nothing in s.
func (s *Spec) Stage(k Known) StageReport {
	if len(s.PRDs) == 0 {
		return StageReport{Stage: StageIdeation, Missing: []Missing{{Kind: NoPRD}}}
	}
	var missing []Missing
	has := map[string]bool{}
	for _, r := range s.Requirements {
		for _, on := range r.On {
			has[on] = true
		}
	}
	for _, p := range s.PRDs {
		if !p.Accepted {
			missing = append(missing, Missing{Kind: PRDNotAccepted, Record: p.Summary})
		}
	}
	for _, p := range s.PRDs {
		if !has[p.ID] {
			missing = append(missing, Missing{Kind: PRDNoRequirements, Record: p.Summary})
		}
	}
	if len(missing) > 0 {
		// A PRD waiting to be accepted doesn't hide what an accepted one
		// still needs a task for.
		for _, r := range s.Requirements {
			if r.UnderPRD() && r.Accepted && !r.Implemented {
				missing = append(missing, Missing{Kind: Unimplemented, Record: r.Summary})
			}
		}
		return StageReport{Stage: StagePRD, Missing: missing}
	}
	for _, r := range s.Requirements {
		if r.UnderPRD() && !r.Implemented {
			missing = append(missing, Missing{Kind: Unimplemented, Record: r.Summary})
		}
	}
	for _, w := range s.Works {
		if _, done := judge(w.ID, w.Work, k.Refreshed); !done && !w.ImplementsAny {
			missing = append(missing, Missing{Kind: ImplementsNothing, Record: w.Summary})
		}
	}
	if len(missing) > 0 {
		return StageReport{Stage: StageTasks, Missing: missing}
	}
	for _, w := range s.Works {
		if shown, done := judge(w.ID, w.Work, k.Refreshed); !done {
			missing = append(missing, Missing{Kind: NotDone, Record: w.Summary, Shown: shown})
		}
	}
	if len(missing) > 0 {
		return StageReport{Stage: StageBuilding, Missing: missing}
	}
	rep := StageReport{Stage: StageMet}
	for _, w := range s.Works {
		if shown, done := judge(w.ID, w.Work, k.Refreshed); w.Work == graph.WorkTracked && done && shown != nil && shown.Notice != "" {
			rep.RestsOn = append(rep.RestsOn, Rested{Work: w.Summary, Shown: shown})
		}
	}
	return rep
}

// specPRDsCTE names the initiative's member PRDs in force; the queries that
// need them start with it.
const specPRDsCTE = `WITH prds AS (SELECT n.id FROM nodes n JOIN members m ON m.id = n.id
	WHERE m.initiative = :ini AND n.type = :prd AND n.in_force = 1) `

// specPRDs selects the PRDs in force: summaryCols, then whether accepted.
var specPRDs = specPRDsCTE + `SELECT ` + summaryCols + `, n.status = 'accepted' FROM nodes n
	WHERE n.id IN (SELECT id FROM prds) ORDER BY n.id`

// specRequirements selects the requirements in force part of a PRD in force or
// of the initiative: summaryCols, whether accepted, whether a work in force
// implements it.
var specRequirements = specPRDsCTE + `SELECT ` + summaryCols + `, n.status = 'accepted',
	EXISTS (SELECT 1 FROM edges i JOIN nodes w ON w.id = i.src
		WHERE i.dst = n.id AND i.name = :edge AND w.type = :work AND w.in_force = 1)
	FROM nodes n
	WHERE n.type = :requirement AND n.in_force = 1 AND EXISTS (
		SELECT 1 FROM edges p WHERE p.src = n.id AND p.name = 'part_of'
		AND (p.dst = :ini OR p.dst IN (SELECT id FROM prds)))
	ORDER BY n.id`

// specRequirementOn selects the PRDs each requirement in force is part of.
var specRequirementOn = specPRDsCTE + `SELECT p.src, p.dst FROM edges p
	WHERE p.name = 'part_of' AND p.dst IN (SELECT id FROM prds)
	AND p.src IN (SELECT id FROM nodes WHERE type = :requirement AND in_force = 1)
	ORDER BY p.src, p.dst`

// specWorks selects the member works in force: summaryCols, work, whether it
// implements a requirement (the required_link_met column, from
// graph.Node.RequiredLinkMet).
var specWorks = `SELECT ` + summaryCols + `, n.work, n.required_link_met
	FROM nodes n JOIN members m ON m.id = n.id
	WHERE m.initiative = :ini AND n.type = :work AND n.in_force = 1 ORDER BY n.id`

// Spec reads the spec of the initiative with ID ini from the index, or nil
// when the registry has no spec (Registry.Spec).
func (x *Index) Spec(ini string) (*Spec, error) {
	sp := x.reg.Spec
	if sp == nil {
		return nil, nil
	}
	edge := x.reg.Types[sp.Work].RequiresLink.Edge
	s := &Spec{}

	err := func() error {
		rows, err := x.db.Query(specPRDs, sql.Named("ini", ini), sql.Named("prd", sp.PRD))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p SpecPRD
			if p.Summary, err = scanSummary(rows, &p.Accepted); err != nil {
				return err
			}
			s.PRDs = append(s.PRDs, p)
		}
		return rows.Err()
	}()
	if err != nil {
		return nil, err
	}

	err = func() error {
		rows, err := x.db.Query(specRequirements, sql.Named("ini", ini), sql.Named("prd", sp.PRD),
			sql.Named("requirement", sp.Requirement), sql.Named("work", sp.Work), sql.Named("edge", edge))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r SpecRequirement
			if r.Summary, err = scanSummary(rows, &r.Accepted, &r.Implemented); err != nil {
				return err
			}
			s.Requirements = append(s.Requirements, r)
		}
		return rows.Err()
	}()
	if err != nil {
		return nil, err
	}

	err = func() error {
		pos := map[string]int{}
		for i, r := range s.Requirements {
			pos[r.ID] = i
		}
		rows, err := x.db.Query(specRequirementOn, sql.Named("ini", ini), sql.Named("prd", sp.PRD),
			sql.Named("requirement", sp.Requirement))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var src, dst string
			if err := rows.Scan(&src, &dst); err != nil {
				return err
			}
			if i, ok := pos[src]; ok {
				s.Requirements[i].On = append(s.Requirements[i].On, dst)
			}
		}
		return rows.Err()
	}()
	if err != nil {
		return nil, err
	}

	err = func() error {
		rows, err := x.db.Query(specWorks, sql.Named("ini", ini), sql.Named("work", sp.Work))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var w SpecWork
			var work int
			if w.Summary, err = scanSummary(rows, &work, &w.ImplementsAny); err != nil {
				return err
			}
			if work < 1 || work > 255 || !graph.Work(work).Valid() {
				return fmt.Errorf("index: %s has work %d, which isn't a kind of work; the index needs a rebuild", w.ID, work)
			}
			w.Work = graph.Work(work)
			s.Works = append(s.Works, w)
		}
		return rows.Err()
	}()
	if err != nil {
		return nil, err
	}
	return s, nil
}
