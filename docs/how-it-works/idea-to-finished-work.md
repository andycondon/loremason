# From an idea to finished work

## What it is

You have a loose thought about something your project could do. loremason has a route from there to working code, and a separate record for each kind of thing you settle on the way.

The thought itself is an *idea*, and it commits nobody to anything. A *decision* is a choice you made, with the options and the reasons. A PRD (product requirements document) says why a piece of work matters, and what is in and out of it. It has *requirements*, which are the things the result must do. A *task* is a piece of work that meets one or more of them, with a way to tell when it's done.

You approve the decisions and the PRD. After that a build run can write the tasks and build them without asking you anything.

## How to use it

In Claude Code, say what you want in your own words, or name the skill:

1. "Start an initiative for my book list." An *initiative* groups the records for one body of work.
2. "Keep this as an idea: …" (`loremason:capture-idea`)
3. "Record that decision." (`loremason:record-decision`) Read it, then accept it with `mason status accepted <decision>`.
4. "Draft the PRD." (`loremason:draft-prd`), then `loremason:review-prd`. Read it, then accept it with `mason status accepted <prd>`.
5. `/foreman:build <prd> <product>` builds it. [Build runs](build-runs.md) covers that part.
6. Merge the branch, then run `mason progress done <task>` for the tasks it finished.

`mason where <initiative>` tells you how far along you are and what's missing.

A small job doesn't need all this. You can write a single task and [build it by hand](build-runs.md#building-a-single-task-by-hand), and by loremason's conventions a typo or a broken link doesn't need a task at all.

## How it works

We'll follow a made-up project. `shelf` is a command line tool that keeps a list of the books you own. The commands below were run for real, and some of the output is shortened. The parts that agents would write were written by hand.

### The idea

You bought a book you already had, and you say so to Claude. It becomes an idea (shortened):

```markdown
---
id: idea_wfcxh9
title: Stop me buying a book I already own
status: open
part_of:
  - ini_22kz7b
---

Said by the user on 2026-12-23: "I bought a book last week that was
already on my shelf. shelf should have stopped me."
```

An idea can only be `open` or `dropped`. If you try to accept one, `mason` refuses. You can write down half a thought without starting any work.

### What you find out, and what you decide

How would `shelf` know that two books are the same? One way is to compare the International Standard Book Number (ISBN) printed on most books. Claude looks at the list and finds that 83 of the 240 books don't have one.

That's a *finding*, a record of something learned. Findings don't decide anything. They're there so that a later session knows the fact, and so that a decision can point to it.

You choose to compare the title and author instead. The agent writes that as a decision, with your words, the options and what each would cost. Its status is `proposed` until you accept it.

The options, and the reasons for choosing between them, stay in the decision. Agents are told to keep the options out of the PRD, and both out of the tasks.

### The PRD and its requirements

`loremason:draft-prd` starts an agent that reads the ideas, findings and decisions and writes the PRD. It's told to write a requirement only for something an accepted decision settles, and to report the rest to you as still open. If you have no accepted decisions, the skill is told to stop and list the choices you need to make first.

Our PRD has two requirements, each in its own file. `mason sync` copies them into the PRD, so that you can read it as one document:

```markdown
## Requirements

<!-- mason: list of requirement records; edit those, then run mason sync -->
- req_h0zrg2: Adding a book that is already on the list gives a warning
- req_tww6mg: shelf can list the books that are on the list more than once
<!-- mason: end of list -->
```

They're separate so that a task can link to the one it's for. When one changes, only the work for that one is flagged.

These are the links so far, with the tasks that come next:

```mermaid
flowchart RL
  prd["PRD"] -->|draws on| idea["Idea"]
  req["Requirement"] -->|part of| prd
  req -->|mentions| dec["Decision"]
  dec -->|mentions| fnd["Finding"]
  task["Task"] -->|implements| req
```

### Accepting the PRD

```text
$ mason status accepted prd_pvydzz
prd_pvydzz: proposed -> accepted
```

In the files, this changes the PRD's status and adds a line saying which session set it. The requirements have no status of their own, so they now read as accepted too. You can't accept one separately.

In practice, it can now be built. Before this, `mason run start` refused it:

```text
mason: prd_pvydzz is proposed; a build run starts from an accepted PRD
```

It's also locked. `mason revise`, the command that opens a record for a change, refuses the PRD and its requirements unless you add `--reopen`. If someone edits a requirement's text directly, `mason validate` reports an error. It does the same for the PRD's text, as long as the PRD has requirements. And `mason where` moves on to the next stage, listing the requirements that have no task yet.

Accepting a decision settles the question it answers, if you recorded one. Editing its text directly is an error from then on too, but revising it doesn't need `--reopen`.

### Who can accept what

Agents are told that only you accept a decision or a PRD, and that they should write theirs as `proposed` and wait. The exception is a build run, which is told to accept the tasks it writes and nothing else. If a requirement can be read two ways, the run is told to pick one, build it, and leave the choice for you as a proposed decision. Rejecting that decision later doesn't flag the task or the code.

No program checks who is accepting. An agent that ran `mason status accepted` on your PRD would succeed. What `mason` keeps is a trail. A run gives its name when it accepts a task, and `mason show` prints it:

```text
task_gc59d4  task  accepted  Warn when a book is already on the list
set by  mason status, session shelf-1, actor run:prd_pvydzz-20261223T184959
```

For our PRD the same line ends with "no actor recorded", because `mason` doesn't ask who you are. The name is whatever the command was given, so don't take it as proof.

`mason` doesn't judge what's being accepted either. It let us accept a PRD with no requirements in it.

### From requirements to tasks

A requirement says what must be true. A task says how someone would see that it is, in *scenarios*:

```gherkin
Scenario: The same book with different capitals
  Given "Middlemarch" by George Eliot is on the list
  When I add "middlemarch" by george eliot
  Then shelf says the book is already on the list
  And the list still has one copy of it
```

Tasks come after the PRD because they're written from it. You can write one earlier, and `mason` only warns that it may be too soon.

In a build run you don't approve the tasks. The PRD is the last thing you agree to before the code, so read it carefully. When you build by hand, you accept the task yourself. In a run, `mason run` won't take a task that isn't accepted. By hand, it depends on the agent. It's told to run `mason gate` first, which refuses such a task, but nothing makes it.

Unlike the PRD, an accepted task isn't locked. You can edit its text without an error until a plan is linked to it.

### Finished

A task has two separate fields. `status` says whether it has been agreed to, and `progress` says how far the work has got: `todo`, `in_progress`, `blocked` or `done`.

We took both tasks through a run with real code and tests, giving the `mason run` commands ourselves in place of the agents. Its report said `2 of 2 tasks finished`. Then we asked `mason where`:

```text
stage
  building
    missing  2 tasks not done
```

A run doesn't change `progress`. When it calls a task finished, the code is on a branch and has passed the full test suite there. The rule in loremason's conventions is that a task is `done` once its scenarios are verified and the work is merged, and merging is up to you. Someone then has to set it, and no skill tells an agent to:

```text
mason progress done task_gc59d4 task_7vmbdv
```

After that `mason where` says `every stage met`. If you forget, a later task that waits on one of these stays blocked in `mason where`.

`mason progress` believes you. It would have said the same if we had built nothing.

If you've moved a task to a GitHub issue with `foreman:promote-task`, it has no `progress`. It counts as done when the issue is closed.

### Is the requirement met?

No record says so. You work it out from the tasks: `mason show req_h0zrg2` lists the ones that implement it, and `mason where` lists the ones that aren't done. If they're all done, and they cover everything the requirement says, it's met.

That second part is a judgment. `mason where` is satisfied when a requirement has one task, even if the task covers half of it. In a run, a reviewer compares the code with its task, but no step checks the finished work against the whole PRD. Try the requirements yourself before you merge.

### Changing your mind

Suppose that after all this you'd like `shelf` to ask before adding a duplicate, where now it only warns. You tell Claude, which reopens the requirement:

```text
$ mason revise req_h0zrg2 --breaking --reopen
graph/requirement/req_h0zrg2.md: open revision 2 (breaking); make the edit now, then run `mason sync`
graph/prd/prd_pvydzz.md: status accepted -> proposed, since req_h0zrg2 changed; …
```

Agents are told to use `--reopen` only when you asked for the change. The PRD is a proposal again, so no build can start from it until you accept it again. The tasks stay accepted, though, and a run that's already going isn't stopped.

Our task was already done, and it stays done. Once the PRD is accepted again, `mason where` says two things at once (shortened):

```text
stage
  every stage met

needs a re-check
  req_h0zrg2  requirement  accepted  Adding a book that is already on the list asks first  r2
    implements  task_gc59d4  Warn when a book is already on the list  pinned r1  (stale)
```

The first line only means that every requirement has a task and every task is done. The re-check is the change you asked for, which nobody has built. You can write a new task for it. Or you can ask Claude to re-check the old one, and it's told to rewrite the task if it no longer fits. No skill says to set a rewritten task back to `todo`, so do that yourself, or it still counts as done.

Starting another run on the same PRD isn't a sure way to build only the change. The task writer is told to reuse tasks that exist, and `mason run` accepts ones that are already done. [How loremason notices something is out of date](staying-current.md) explains revisions and re-checks.

If it's a decision you've changed your mind about, record a new one that replaces it, accept it, and mark the old one with `mason status superseded <old decision>`. The requirements don't change by themselves. Once the old decision is marked, `mason validate` warns about the ones that mention only that decision, and you decide what to do about them.

### What to write down as you go

You keep learning things while you build. A run's report is in a folder that git ignores, so if something in it will matter later, ask Claude to record it as a finding.

Findings feed the next PRD, whose drafter is told to read them. The agents that write a run's tasks and plans are told to read the requirements and decisions. Nothing tells them to read the findings. If a fact has to shape the code, get it into one of those.

Ideas stay around too. While we were working, "Suggest what to read next" was still in the `mason where` output under "loose ideas", because no PRD had used it. It stays there until one does or you drop it.

## Where to look in the code

`schema/types.yaml` defines the record types: `status_from` is how a requirement takes its PRD's status, and `reopens` is the lock. `internal/pinning/status.go` has the rules for setting a status or progress. `internal/index/stage.go` works out the stage that `mason where` prints. `packs/foreman/buildrun/records.go` is where a run checks that its tasks are accepted. What agents are told is in `plugins/core/skills/`, `plugins/core/agents/prd-drafter.md` and `plugins/foreman/agents/task-writer.md`.
