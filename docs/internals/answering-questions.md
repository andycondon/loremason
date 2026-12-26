# How loremason answers questions

loremason keeps a project's tasks, decisions and other records as markdown files that link to each other. When you ask where the work stands, the `mason` command works out the answer from those files. To ask, read [Asking where work stands, and why](../guide/answering-questions.md).

## How it works

The example project in loremason's tests is about `validate`, a program that checks the files in a folder. For this page we added a second task, a question and a proposed answer. Each arrow is a link, from the record that holds it to the record it names. The tasks and the decision also have a "part of" link to the initiative, which the diagram leaves out.

```mermaid
%%{init: {"flowchart": {"wrappingWidth": 300}}}%%
flowchart RL
    ini["<b>Initiative</b><br>Make validate robust"]
    prd["<b>PRD</b>, accepted<br>A validate that<br>never crashes"]
    req["<b>Requirement</b><br>Unreadable files are<br>reported clearly"]
    one["<b>First task</b>, accepted<br>Report unreadable<br>files clearly"]
    two["<b>Second task</b>, proposed<br>Repeat the unreadable<br>files at the end"]
    q["<b>Question</b><br>Should an unreadable file<br>change the exit code?"]
    dec["<b>Decision</b>, proposed<br>Exit with code 1"]
    prd -->|part of| ini
    req -->|part of| prd
    one -->|implements| req
    two -->|implements| req
    two -->|blocked by| one
    q -->|part of| ini
    dec -->|answers| q
```

An *initiative* is a goal that records belong to, and a PRD (product requirements document) holds its requirements. `mason where robust-validate` says this about them (shortened):

```text
stage
  building
    missing  2 tasks not done

next up
  task_9w4hzd  task  accepted  Report unreadable files clearly

blocked
  task_d51xh0  task  proposed  Repeat the unreadable files at the end
    waiting on  task_9w4hzd  task  accepted  Report unreadable files clearly
```

No file says "building", "next up" or "blocked". `mason` works them out each time.

### From the question to the answer

`mason` looks things up in the *index*, a small database that holds a copy of the records. This is what one `mason where` does:

```mermaid
%%{init: {"flowchart": {"wrappingWidth": 300}}}%%
flowchart TD
    ask["mason where robust-validate"]
    good(["Does the index still match the files?"])
    build["Read and check every record,<br>and write a new index"]
    look["Look up the initiative's<br>records in the index"]
    moved(["Was one of its tasks<br>moved to a GitHub issue?"])
    github["Use the saved copy of the issue,<br>or ask GitHub when it's too old"]
    work["Work out the lists and the stage,<br>and print them"]
    ask --> good
    good -->|yes| look
    good -->|no| build --> look
    look --> moved
    moved -->|no| work
    moved -->|yes| github --> work
```

To tell whether the index still matches, `mason` compares the path, size and modification time of the files with those it was built from. It doesn't have to open a record for that. It also builds a new index when something else it depends on has changed, such as the definitions of the record types.

It always builds the whole index, so there's no partial update to get wrong. With 3,000 generated records, `mason where` took about 0.4 seconds with a rebuild and 0.05 without.

The index also stores what follows from the files. The first task's file doesn't mention progress, so the task counts as `todo`. The requirement takes its status from the PRD. A record belongs to the initiative if its "part of" links lead there, directly or through other records.

### Next up or blocked

`mason` sorts each task of the initiative, leaving out those that were withdrawn, such as a rejected one.

```mermaid
%%{init: {"flowchart": {"wrappingWidth": 300}}}%%
flowchart TD
    issue(["Was it moved to a GitHub issue?"])
    progress(["What is its progress?"])
    links(["Is everything it's<br>blocked by finished?"])
    promoted["Promoted, until<br>the issue is closed"]
    doing["In progress"]
    done["Not listed"]
    next["Next up"]
    blocked["Blocked"]
    issue -->|yes| promoted
    issue -->|no| progress
    progress -->|in progress| doing
    progress -->|done| done
    progress -->|"todo or blocked"| links
    links -->|"yes, or it has<br>no such links"| next
    links -->|no| blocked
```

There's one exception: a task that someone set to `blocked`, and that has no "blocked by" links, stays blocked until someone changes its progress.

Progress is whatever a person or an agent last recorded. `mason` doesn't compare it with the code.

Only a task can finish. One that's blocked by a decision stays blocked even after the decision is accepted, and one that's blocked by a rejected task stays blocked too. `mason where` says that such a record "never releases this task".

### The stage

`mason` asks four questions in order, and the first "no" gives the stage. Withdrawn records don't count.

```mermaid
%%{init: {"flowchart": {"wrappingWidth": 300}}}%%
flowchart TD
    a(["Is there a PRD?"])
    b(["Is every PRD accepted,<br>with a requirement?"])
    c(["Does each requirement have a task,<br>and each unfinished task a requirement?"])
    d(["Is every task done?"])
    met["every stage met"]
    a -->|yes| b -->|yes| c -->|yes| d -->|yes| met
    a -->|no| s1["ideation"]
    b -->|no| s2["PRD"]
    c -->|no| s3["tasks"]
    d -->|no| s4["building"]
```

So the stage can go backwards: a second PRD takes a finished initiative back to "PRD". And "every stage met" doesn't mean that every question is answered, because the stage doesn't look at questions.

### Asking GitHub

A task that was [moved to an issue](../guide/tracking-tasks-on-github.md) counts as done when the issue is closed, so the files alone can't answer. `mason` asks through `gh`, GitHub's command line tool, and saves the reply. It uses that copy for five minutes, unless the workspace sets another time.

GitHub gets five seconds to reply. After that, or when `gh` fails, `mason` answers from the saved copy and says so. Here a stand-in for `gh` failed:

```text
waiting on  task_9w4hzd  task  accepted  Report unreadable files clearly  (promoted, issue open)
  shown from the copy fetched just now; GitHub couldn't be reached
```

With no saved copy, the issue's state "isn't known", and the second task stays blocked.

The first time `mason` reads an issue, it calculates a short code from the issue's text. It writes the code into the record that holds the issue's address, and into the links of work that follows the issue, such as the task's plan. That's how it [notices a later change](staying-current.md). It also means that a question can leave you with changed files.

### The other commands

`mason find`, `mason show` and `mason dependents` use the same index. `mason find` searches only titles and main text, plus the saved text of issues. The accepted decision in the example has the criterion "No file is silently misread", but that's in another field, so `mason find misread` finds nothing.

`mason dependents` follows only the links that carry a change from one record to the next. Waiting for a task isn't one of them.

### When a record is broken

`mason where` still answers, below a warning that the graph has errors, and the answer can be wrong. When we made the second task wait for a task that doesn't exist, `mason` ignored the link and listed the second task under "next up".

A damaged index is different. `mason` rebuilds one if it can't read what the index was built from, but it doesn't check the rest. When we damaged only the later part of the file, every command we tried failed until we deleted it.

## Where to look in the code

Start with `whereCmd` in `cmd/mason/where.go`. In `internal/index`, `index.go` decides whether to rebuild, `build.go` writes the index, `release.go` sorts tasks into next up and blocked, and `stage.go` works out the stage. The rules stored in the index, such as what belongs to an initiative, are in `internal/graph`. `packs/foreman/issues` decides when to ask GitHub, and `packs/foreman/issuecache` keeps the copies. The example is in `testdata/worked-example`.
