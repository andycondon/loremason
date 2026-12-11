package index

import (
	"database/sql"
	"fmt"

	"github.com/andycondon/loremason/internal/graph"
	"github.com/andycondon/loremason/internal/observe"
)

// Stage is an initiative's spec stage: the first whose exit isn't met.
type Stage uint8

const (
	StageIdeation     Stage = iota + 1 // no PRD in force
	StagePRD                           // a PRD in force isn't accepted
	StageRequirements                  // no requirements, or one not accepted
	StageDesign                        // no design record elaborates a PRD in force
	StageTasks                         // an accepted requirement no work implements, or a work not done that implements none
	StageBuilding                      // a work in force isn't done
	StageMet                           // every exit met
)

// String is how where names the stage: "ideation", "PRD", "requirements
// accepted", "design doc", "tasks", "building", "every stage met".
func (s Stage) String() string {
	switch s {
	case StageIdeation:
		return "ideation"
	case StagePRD:
		return "PRD"
	case StageRequirements:
		return "requirements accepted"
	case StageDesign:
		return "design doc"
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
	NoPRD                  MissingKind = iota + 1 // no record
	PRDNotAccepted                                // Record is the PRD
	RequirementNotAccepted                        // Record is the requirement (proposed or leaning)
	NoRequirements                                // no record
	NoDesign                                      // no record
	Unimplemented                                 // Record is an accepted requirement no work in force implements
	ImplementsNothing                             // Record is a work not done with no link by RequiresLink.Edge
	NotDone                                       // Record is a work in force not done; Shown says more for a tracked one
)

// Missing is one thing to do to leave the stage.
type Missing struct {
	Kind   MissingKind
	Record Summary        // zero for NoPRD, NoRequirements and NoDesign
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

// Spec is what the stage is read from: the initiative's spec records in force.
type Spec struct {
	PRDs         []SpecPRD         // member PRDs in force, by ID
	Requirements []SpecRequirement // requirements in force part of a PRD in PRDs or of the initiative, by ID
	Designed     bool              // a design record in force links by Design.Edge to a PRD in PRDs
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

// SpecWork is a work in force in a Spec.
type SpecWork struct {
	Summary
	Work graph.Work
	// ImplementsAny: it has a link by RequiresLink.Edge to a record that exists,
	// in force or not. Validate also counts a link to a missing record, which it
	// reports as an error.
	ImplementsAny bool
}

// AnyAccepted reports whether a requirement in Requirements is accepted: one
// in force, on the initiative or on a PRD in force, whatever that PRD's status.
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
	unaccepted := map[string]bool{}
	for _, p := range s.PRDs {
		if !p.Accepted {
			unaccepted[p.ID] = true
			missing = append(missing, Missing{Kind: PRDNotAccepted, Record: p.Summary})
		}
	}
	if len(unaccepted) > 0 {
		for _, r := range s.Requirements {
			if r.Accepted {
				continue
			}
			for _, on := range r.On {
				if unaccepted[on] {
					missing = append(missing, Missing{Kind: RequirementNotAccepted, Record: r.Summary})
					break
				}
			}
		}
		return StageReport{Stage: StagePRD, Missing: missing}
	}
	if len(s.Requirements) == 0 {
		return StageReport{Stage: StageRequirements, Missing: []Missing{{Kind: NoRequirements}}}
	}
	for _, r := range s.Requirements {
		if !r.Accepted {
			missing = append(missing, Missing{Kind: RequirementNotAccepted, Record: r.Summary})
		}
	}
	if len(missing) > 0 {
		return StageReport{Stage: StageRequirements, Missing: missing}
	}
	if !s.Designed {
		return StageReport{Stage: StageDesign, Missing: []Missing{{Kind: NoDesign}}}
	}
	for _, r := range s.Requirements {
		if r.Accepted && !r.Implemented {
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

// specDesigned selects whether a design record in force links to a PRD in force.
var specDesigned = specPRDsCTE + `SELECT EXISTS (SELECT 1 FROM edges e JOIN nodes d ON d.id = e.src
	WHERE e.name = :designEdge AND d.type = :design AND d.in_force = 1
	AND e.dst IN (SELECT id FROM prds))`

// specWorks selects the member works in force: summaryCols, work, whether it
// has a link by the requirement edge.
var specWorks = `SELECT ` + summaryCols + `, n.work, EXISTS (SELECT 1 FROM edges i WHERE i.src = n.id AND i.name = :edge)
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

	if err := x.db.QueryRow(specDesigned, sql.Named("ini", ini), sql.Named("prd", sp.PRD),
		sql.Named("designEdge", sp.Design.Edge), sql.Named("design", sp.Design.Type)).Scan(&s.Designed); err != nil {
		return nil, err
	}

	err = func() error {
		rows, err := x.db.Query(specWorks, sql.Named("ini", ini), sql.Named("work", sp.Work), sql.Named("edge", edge))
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
