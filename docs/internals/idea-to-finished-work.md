# How an idea becomes finished work

loremason keeps each step from an idea to merged work as a separate record, a markdown file that links to others. From the records it works out how far the work has got and what may be built. For the steps to take, read [From an idea to finished work](../guide/idea-to-finished-work.md).

## How it works

We'll follow `shelf`, a made-up program that keeps a list of the books you own. You bought a book you already had, and you'd like `shelf` to stop you next time.

### One record for each thing you settle

These are the records by the time the work is ready to build. Orange marks the ones that you accept. A PRD (product requirements document) says what will be built, and each *requirement* in it is one thing the result must do.

```mermaid
flowchart RL
  idea["<b>Idea</b><br/>Stop me buying<br/>a book I<br/>already own"]
  finding["<b>Finding</b><br/>83 of the 240<br/>books have<br/>no book number<br/>(ISBN)"]
  decision["<b>Decision</b><br/>Two books are<br/>the same if title<br/>and author match"]:::person
  prd["<b>PRD</b><br/>Book list PRD"]:::person
  req["<b>Requirement</b><br/>Adding a book<br/>already on the list<br/>gives a warning"]
  task["<b>Task</b><br/>Warn when a<br/>book is already<br/>on the list"]
  prd -->|draws on| idea
  decision -->|mentions| finding
  req -->|part of| prd
  req -->|mentions| decision
  task -->|implements| req
  classDef person fill:#ffd8a8,stroke:#e8590c,color:#1a1a1a
```

The idea and the finding commit nobody to anything. An idea is only `open` or `dropped`, and a finding has no status at all.

The decision keeps the options that lost, and agents are told to leave those out of the PRD and the tasks. The agent that drafts the PRD is told to write a requirement only for something an accepted decision says.

Each requirement is a record of its own, so that when one changes, only the work for that one is flagged.

### The stages

`mason where` names the stage an *initiative*, the group these records belong to, has reached.

```mermaid
flowchart LR
  ideation["<b>ideation</b><br/>until there<br/>is a PRD"]
  prd["<b>PRD</b><br/>until each PRD<br/>is accepted, with<br/>a requirement"]
  tasks["<b>tasks</b><br/>until each<br/>requirement<br/>has a task"]
  building["<b>building</b><br/>until each<br/>task is done"]
  met(["<b>every<br/>stage met</b>"])
  ideation --> prd --> tasks --> building --> met
```

The stage isn't stored. `mason` works it out from the records each time, so it can also go back. Rejected and superseded records don't count. A task that isn't done and implements no requirement holds the initiative at `tasks` too. [How loremason answers questions](answering-questions.md) has the details.

### What accepting the PRD does

```mermaid
flowchart LR
  proposed["<b>Proposed</b><br/>No build run<br/>can start"]
  accepted["<b>Accepted</b><br/>A run can start.<br/>Text is locked"]
  rejected["<b>Rejected</b><br/>No longer<br/>counts"]
  proposed -->|"mason status<br/>accepted"| accepted
  accepted -->|"mason revise<br/>--reopen"| proposed
  proposed -->|"mason status<br/>rejected"| rejected
  accepted -->|"mason status<br/>rejected"| rejected
```

A requirement takes its status from its PRD, so all of them move together. The only status you can give a requirement on its own is one that closes it, such as `rejected`. That doesn't reopen the PRD.

The lock means that `mason revise`, the command that opens a record for a change, refuses the PRD and its requirements unless it's given `--reopen`. Setting the PRD back to `proposed` with `mason status` unlocks them too. If someone edits a requirement's text directly, `mason validate` reports an error.

The same goes for editing an accepted decision directly. But revising one doesn't need `--reopen`, and it stays accepted with the new text. An accepted task isn't locked: its text can change without an error until a plan is linked to it.

### Who can accept

Agents are told that only you accept a decision or a PRD, and to leave theirs `proposed`. A build run is told to accept the tasks it writes, and nothing else.

No program checks this. An agent that ran `mason status accepted` on your PRD would succeed. `mason` notes who set the status, as far as it was told:

```text
task_gamtgr  task  accepted  Warn when a book is already on the list
set by  mason status, session shelf-1, actor run:prd_npse4s-20261226T043113
```

Programs do check the status. `mason run` refuses a PRD that isn't accepted when a run starts, and a task that isn't when it's first saved. After that it doesn't look again. Agents that build are told to run `mason gate`, which refuses a task that isn't accepted, but nothing makes them.

### Finished isn't done

A task also has a `progress` field, for how far the work has got. A build run never changes it. When a run calls a task finished, its code is on a branch and has passed the full test suite. By loremason's conventions a task is `done` only once that is merged. So `mason where` stays at `building` until someone runs `mason progress done`.

`mason` takes that on trust. A task moved to a GitHub issue has no `progress`, and counts as done once the issue is closed.

### A change after the work is done

The task is done, and now you'd like `shelf` to ask before it adds a duplicate.

| Step | PRD | Task | `mason where` says |
|---|---|---|---|
| The requirement is revised with `--reopen` | proposed | done | `PRD` |
| You accept the PRD again | accepted | done | `every stage met`, and lists the task for a re-check |
| The task is rewritten and re-checked | accepted | done | `every stage met` |
| Someone sets the task back | accepted | todo | `building` |

After the third step nothing is listed, but the change isn't built. No skill tells an agent to take the fourth. The task's status stays `accepted` throughout, even for text you haven't read. [How loremason notices something is out of date](staying-current.md) explains the re-check.

### When something is turned down

If you reject a requirement, `mason stale` lists the tasks that implement it. They stay accepted, and `mason gate` still lets them through.

A rejected or superseded decision puts nothing on that list. `mason validate` warns about a requirement or a task only if every decision it mentions is superseded.

### What no program checks

- **Whether the PRD is any good.** An agent can review it, but `mason` accepts one with no requirements.
- **Whether a task covers its requirement.** One task is enough for `mason where`, even if it does half the job.
- **Whether the result meets the PRD.** A run's reviewer compares the code with one task at a time.

## Where to look in the code

`schema/types.yaml` defines the record types: `status_from` gives a requirement its PRD's status, and `reopens` is the lock. `internal/pinning/status.go` sets a status or progress, and `internal/index/stage.go` works out the stage. `packs/foreman/buildrun/` has the run's checks, in `run.go` for the PRD and `records.go` for the tasks. What agents are told is in `plugins/core/skills/`, `plugins/core/agents/prd-drafter.md` and `plugins/foreman/agents/task-writer.md`.
