# Foreman (delivery design), part 1: the objective

## Why this exists

loremason is a context graph: it holds what we know, what we chose, and what relies on what. Over time it has also grown opinions about *how work gets done*: an intent-first task shape, agents that draft, plan, build and review, and promotion of tasks to GitHub issues with a local cache. This short series describes that delivery layer and where it splits from the core graph. It isn't an implementation plan.

"Delivery" names that layer: tasks once they're shaped, the pipeline that builds them, and the tracker they're committed to. "Tasks" would be too narrow, because the tracker and the agents are the parts most likely to move. The pack that holds it is called foreman (see [the names](../packs.md#names)).

## The objective

Draw a line so that:

- the **core** keeps the records, the links between them, the re-check that follows a change through them, and the task with its shape;
- **delivery** is one replaceable way of working on top of the core. Someone can swap GitHub for Linear or Jira, or swap our agents for their own, without forking the core.

```mermaid
flowchart LR
  conv[Conversation] -->|draft-task| draft[Task<br/>proposed]
  draft -->|review-task,<br/>then a person accepts| ready[Task<br/>accepted]
  ready -->|planner| plan[Plan + steps]
  plan -->|implementer| code[Commits]
  code -->|reviewer| done[Done]
  ready -->|promote-task| issue[GitHub issue]
  issue -->|cache fetch| shown[where / show / find]
  issue -.->|content edited| recheck[Plan flagged<br/>for re-check]
```

Every arrow exists today; the acceptance gate is a convention, below. A task can be built locally or promoted, and promotion hollows the local record, so the issue becomes the source of truth.

## What exists today

| Piece | Where | What it does |
|---|---|---|
| `task`, `plan`, `step` types | `schema/types.yaml` | Records with links to requirements, tech specs, beliefs and blockers. A plan derives from one task. |
| Intent-first shape | `task` type: `sections`, `ready_sections` | Intent, Value, Scope, Acceptance criteria (Gherkin, for people to read rather than to run). `validate` reports a missing section. |
| Tracking declarations | `task` type: `tracked_by`, `tracked_fp` | A task linked to an issue artifact holds no content or progress of its own. |
| Tracker interface | `packs/foreman/tracker`, `tracker/github` | Create, get, ask what changed in a batch, and parse a URL. GitHub through `gh`. |
| Issue cache | `packs/foreman/issuecache`, `packs/foreman/issues` | Fetched copies with an expiry. Offline-tolerant. Spots edits to an issue's content. |
| Commands | `issue-body`, `hollow` (in `packs/foreman`, run by `mason`); `where`, `show`, `find`, `recheck` | Promotion's local half, and showing and re-checking promoted tasks. |
| Skills | `draft-task`, `group-findings`, `new-task`, `review-task`, `promote-task` | When and how to use the agents and commands. |
| Agents | `foreman:task-drafter`, `foreman:task-reviewer`, `foreman:planner`, `foreman:implementer`, `loremason:reviewer` | Draft and review a task; cut a plan into briefs; build; review the result. |

## Principles

- **The graph doesn't own the work.** Once work is a commitment, its live state sits in a tracker. The graph keeps the links and notices when the content they were built on changes.
- **One source of truth for each piece of state.** A task is local or promoted, never both. A cache is written only by fetches.
- **Deterministic plumbing from the community, our own reasoning.** Use `gh` and a tracker's API for the plumbing. Build only what reasons: shaping, reviewing, flagging (part 2).
- **The core speaks in records, not trackers.** Nothing in the core should say "issue" or "GitHub" (part 3).
- **One maintainer.** Small tools that each do one job. A seam earns its cost only when something sits on the other side of it.

## Task lifecycle

- **`status` is the commitment.** A task is `proposed` until a person accepts it, and `accepted` is the go-ahead to build. Only a person sets it.
- **`progress` is the work.** The closing step sets `done` (`mason progress done <task>`) once the criteria are verified and the work is merged.
- **A finished blocker releases what it blocks.** `blocked_by` counts as satisfied once its target is done or its issue is closed. The link stays as history.
- **A task traces to the session that drafted it** through `generated_by: activity`, as plans and findings do.
- **Initiatives are the milestones.** An initiative's goals are its exit criteria.
- **A trivial fix gets no task.** The session's activity notes it with its commit, plus a finding if it taught something.
- **Grouping findings into tasks** is a foreman skill. It proposes tasks, and a person accepts them.

## Next steps

1. **The core pieces, with sparky:** see [the build order](../packs.md#build-order).
2. **The lifecycle above:** `generated_by` on the task type, the computed release of `blocked_by`, a closing step that sets `done`, and conventions and skills that gate building on acceptance.
3. **The grouping skill in foreman.**

## The other parts

- [Part 2, the landscape](02-landscape.md): community tools that overlap, and what none of them does.
- [Part 3, the seams](03-seams.md): where the line falls, what crosses it today, and what delivery needs from the core.
