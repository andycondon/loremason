# Rules for records

These rules are for people and agents who write records. [Adding and changing records](../guide/records-and-links.md) shows the steps. Parts and bills of materials have [their own](parts-and-boms.md).

A clean `mason validate` doesn't mean that every rule was kept, because it can't check most of them. [`schema/`](../../schema/types.yaml) lists each core type's fields and links. How something works now is described in the product's repo, not in a record.

## Every time you write

In a session, run `mason session <initiative>` once, so that `mason new` files records under that initiative. A requirement always needs `--part-of`. Outside a session, so does any record that must belong to an initiative. A finding is made anyway, and belongs to none.

After any change, run `mason sync`, then `mason validate`, and fix what it reports. `mason validate <record>` checks only yours.

## IDs

An ID is a type's prefix and six characters. The file of `task_2m6ze4` is `graph/task/task_2m6ze4.md`.

- Use `mason new`. Never invent or change an ID.
- `q_3fz8km/o1` is an entry inside a record, here an option of a question.
- `plan_k2x8wd@r2` is revision 2. Without `@`, an ID means the latest.
- Show people the title with an ID.

## Links

`mason stale` lists these links after a breaking change to their target:

| Link | Use it when |
|---|---|
| `implements` | a task delivers a requirement |
| `derived_from` | a plan is for a task |
| `part_of` a PRD (product requirements document) or plan | a requirement or step belongs to it |
| `relies_on` | a decision, PRD, requirement, task or plan would change if a belief fell |
| `covers` | a task takes up all of a finding |

It doesn't list these:

| Link | Use it when |
|---|---|
| `part_of` an initiative | a record belongs to it |
| `blocked_by` | a task waits for another task |
| `answers`, `chooses` | a decision settles a question, with one of its options |
| `supersedes`, `amends` | a decision replaces another, or changes part of it |
| `draws_on` | a PRD used an idea |
| `from` | evidence was taken from a source |
| `mentions` | a record refers to another, and no more |

- **Write only the ID**, as in `implements: [req_5txk3a]`. `mason sync` adds any revision and fingerprint.
- **Never change a link that `mason stale` lists back to a plain ID.** Sync would mark it as current, though nobody looked.
- **`relies_on`:** add these links when you write the record.
- **`covers`** counts a finding as taken up. For part of a finding, use `mentions`.
- **`blocked_by`** should name a task, because nothing else ever releases one. For a question, name the task that settles it. Keep the link afterwards.

## When a change needs a new revision

A *sealed* record needs a new revision before its meaning changes. Nothing is sealed until `mason sync` has run.

| Type | Its meaning | Sealed when |
|---|---|---|
| Decision | title, body, `criteria`, `confirmation` | accepted or closed |
| Requirement | `statement` | closed, its PRD is accepted, or a task implements it |
| PRD | title, body except the requirements list | it has a requirement |
| Task | title, body | it has a plan |
| Plan | title, body | it has a step |
| Step | title, body | its plan is accepted or closed |
| Finding | title, body | a task covers it |
| Belief | `claim` | a record relies on it |
| Question | `question` | an accepted decision or held belief answers it |

*Closed* means `rejected`, `deprecated` or `superseded`. An idea is never sealed. The body of evidence never changes once it's synced.

Even a typo, markup or re-wrapped lines need one. Trailing spaces, extra blank lines, statuses, progress, links and other fields don't.

1. Run `mason revise <id> --breaking` or `--non-breaking`. Use `--non-breaking` only to add or clarify. If unsure, use `--breaking`.
2. Edit the record.
3. Run `mason sync`.

If you edit first, `mason validate` reports an error. Undo it and start again.

- **An accepted PRD and its requirements are locked.** `mason revise` and `mason new requirement` refuse without `--reopen`, which sets the PRD back to `proposed`. An agent uses it only if the person asked for that change.
- **An agent doesn't revise an accepted decision.** It shows the person a draft.
- **If evidence quotes a finding, idea, PRD or plan,** revise that record before you edit it, sealed or not.

### Re-checking a link

`mason recheck <record> <target>` shows the change. Read the record against it, as in [Keeping work up to date](../guide/staying-current.md).

- **Still right:** add `-m "<why>"`. If unsure, treat it as wrong.
- **Wrong:** revise the record, then run it with `-m "revised in r2 against the change"`.
- **Target closed or withdrawn:** remove the link, or link the replacement.

## Statuses

- **Decision, PRD, plan, task:** `proposed`, `leaning`, `accepted`, `rejected`, `deprecated` or `superseded`.
- **Requirement:** its PRD's, or its own `rejected`, `deprecated` or `superseded`.
- **Idea:** `open` or `dropped`.
- **Initiative:** `active`, `paused` or `done`.
- **Belief:** `held`, `incorrect` (shown false), `insufficient` (too little evidence left) or `withdrawn`.

Set them with `mason status`, but edit a belief's in its file. Close a record instead of deleting it.

A task's progress is `todo`, `in_progress`, `blocked` or `done`, set with `mason progress`. Build a task only once it's accepted. It's `done` once its acceptance criteria are verified and its work is merged.

### Who decides

Only the person who decides may set `leaning` or `accepted`, close a decision, drop an idea, or answer or drop a question. Agents write `proposed`, lay out the options and wait. They add `answers` to a held belief only if the person confirmed it.

A build run also [accepts the tasks it writes](../internals/idea-to-finished-work.md#who-can-accept).

## What each type needs

`mason validate` warns if a record repeats a heading at the same level. Fields of your own go under `extra`.

### Idea

The thought, in the person's words. It belongs to exactly one initiative.

### Question

The full question in `question`, and `options` only if the person gave them. To drop it, write why in `dropped`.

### Decision

Who stated or proposed it and when, then `## Choice`, `## Why` and `## Options`, with every option's cost. If it answers a question, include that question's options.

When one decision replaces another, accept the new one and set the old one to `superseded`.

### Finding

What was learned, how, and what it affects. A finding never decides anything. To rely on something in it, write a belief with evidence.

### Evidence

A quote or observation, word for word. Finish it before you sync. Correct it with new evidence that `undermines` it.

### Belief

One claim, with its evidence under `support`. `asserted_by` is `person` only if a person made or confirmed it. If evidence disputes the claim, set it to `incorrect`.

### PRD

What it's for, then `## Why`, `## Scope`, `## Existing tools` if it needs new code, `## Requirements` and `## Rollout`. Leave out open questions.

`mason sync` writes the list under `## Requirements`. Keep the two marker comments around it, and change a requirement in its own file.

Keep later parts as ideas until this is nearly built.

### Requirement

One outcome that a test can check, in both `statement` and the title. It `mentions` the accepted decision it rests on. When that is superseded, mention the new one, in tasks too.

### Task

- `## Intent`: what will be true, for whom.
- `## Value`: why it's worth doing.
- `## Scope`: what is in, and what is out and why.
- `## Acceptance criteria`: Gherkin scenarios of behaviour someone can observe.
- `## Notes`, optional: what else the builder needs.

A missing heading, except Notes, is an error until the task is done or closed.

Give a task one outcome and one plan. Say what, not how. Put its history in a decision or finding, and mention that. Once the initiative has a PRD, `mason validate` warns about an unfinished task that implements no requirement.

A task moved to GitHub [has other rules](../guide/tracking-tasks-on-github.md).

### Plan

How one task will be built, such as a change contract. Its steps can be records too.

### Initiative

A `purpose`, and `goals` that say when it's finished. A milestone is an initiative too.

## A fix that needs no task

A fix is trivial if it changes no behaviour a scenario would describe, and nothing a record commits to: a typo, a broken link, a test fix, a dependency update. A test fix that hides a bug isn't.

Note the fix and its commit in the session's activity, the file in `graph/activity/` that `mason session <initiative>` made. Without a session, use a finding. What the fix taught you goes in a finding too.
