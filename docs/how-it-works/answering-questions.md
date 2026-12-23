# How loremason answers questions

## What it is

loremason keeps a project's records (its requirements, decisions, tasks and so on) as markdown files that link to each other. When you ask where a piece of work stands, the `mason` command works out the answer from those files. Nobody has to keep a status page up to date.

To answer quickly, it copies the records into a small database, called the *index*, and looks things up there.

## How to use it

```text
mason where <initiative>    where a piece of work stands
mason find <words>          records with all of these words
mason show <id>             one record, and its links in both directions
mason dependents <id>       what was built on a record
```

An *initiative* is a goal that a group of records belongs to. You name it by its slug, a short name such as `robust-validate`.

`mason` looks after the index itself. If it ever reports a database error, delete `.loremason/index.db` and run the command again.

## How it works

The example project in loremason's tests is about a program called `validate`, which crashes on some files. Its initiative has an accepted PRD (product requirements document) with one requirement, and a task to report unreadable files. For this page we added a second task that has to wait for the first, and a question with a proposed answer. This is what you see (shortened):

```text
$ mason where robust-validate
ini_2m8vqe  initiative  active  Make validate robust

stage
  building
    missing  2 tasks not done
    missing  task_9w4hzd  task  accepted  Report unreadable files clearly
    missing  task_d51xh0  task  proposed  Repeat the unreadable files at the end

in progress
  none

next up
  task_9w4hzd  task  accepted  Report unreadable files clearly

blocked
  task_d51xh0  task  proposed  Repeat the unreadable files at the end
    waiting on  task_9w4hzd  task  accepted  Report unreadable files clearly

open questions
  q_5wmv6h  question  -  Should an unreadable file change the exit code?
    answer waiting  dec_q78bh1  decision  proposed  Exit with code 1
```

No file says that the second task is blocked, or that the stage is "building". Here is how `mason` works that out.

### Is the index still good?

`mason` first looks for the workspace, which is the nearest folder, here or above, that has a `.loremason` folder in it, unless `LOREMASON_WORKSPACE` names another one. The records are in `graph/`, and the index is in `.loremason/index.db`. It's a SQLite database, and git ignores it.

Next it checks whether the index matches the files. It goes through `graph/`, notes the path, size and modification time of the files, and turns the list into one short code, the *signature*. The index holds the signature it was built from. If the two are the same, `mason` uses the index without opening a single record.

If they differ, it builds a new index. It does the same when there's no index, and when something else that the index depends on has changed, such as the definitions of the record types.

It always builds the whole index, never a part of it. With 3,000 generated records on a laptop, `mason where` took 0.28 seconds when it had to rebuild and 0.03 when it didn't.

### Building it

`mason` reads the record files, follows the links between them, and runs the checks that `mason validate` runs. Then it writes the result into the database. Records and links become rows. Two of the rows for the first task say this, among other things:

```text
record  task_9w4hzd   status accepted   progress todo   in force yes
link    task_9w4hzd   implements   req_5txk3a   pinned to revision 1
```

For a task, "in force" means that it hasn't been rejected, deprecated or superseded. Some other types have their own words for this, such as a withdrawn belief.

Some of what's stored isn't written in any file. Our first task has no progress in its *header*, the fields at the top of its file, so it counts as `todo`. The requirement has no status of its own and takes the PRD's. The index also stores which records belong to the initiative, which `mason` finds by following `part_of` links: the requirement is part of the PRD, and the PRD is part of the initiative. Whether a link needs another look is worked out here too, as [How loremason notices something is out of date](staying-current.md) explains.

`mason` writes the new index to a temporary file and then renames it into place, so another command never sees a half-written one. In a folder where `mason` can't write, it builds a temporary index for that one command and deletes it afterwards.

### When a record is broken

A mistake in a record doesn't stop the answer. If we make the first task link to a requirement that doesn't exist, `mason where` still answers, with a warning above it:

```text
mason: warning: the graph has 1 error; run mason validate
```

The answer can be wrong until you fix the record. In our test, the task showed as implementing nothing, and the stage went back to "tasks". When we broke the task's header so that it couldn't be read, the task disappeared from "next up". And if a `blocked_by` link names a record that doesn't exist, the link is ignored and the task looks ready when it may not be.

### When the index is damaged

If `mason` can't read the part of the index that says how it was built, it treats the index as missing and builds a new one. That's what happened when we overwrote the file with junk.

It doesn't check the rest. When we damaged only the later part of the file, `mason where` failed with `database disk image is malformed`, and so did `mason validate`. The records hadn't changed, so the signature still matched and nothing caused a rebuild. Deleting the file fixed it. You lose nothing by that, since the index has only what `mason` can work out again.

### What's next, and what's blocked

`mason` looks up the initiative's tasks that are in force, and sorts them by their `progress` and their `blocked_by` links.

A task is in progress if somebody has said so, with `mason progress in_progress task_9w4hzd`. `mason` doesn't look at the code or the branch.

A task with `blocked_by` links is next up once everything they point to is finished. Until then it's blocked, and what it's still waiting for is listed under it. A task without any is next up, unless somebody has set its progress to `blocked`. Only a task can finish, so one that's `blocked_by` a decision stays blocked, even after you accept the decision.

When the first task is done, the second moves by itself:

```text
$ mason progress done task_9w4hzd
$ mason where robust-validate
...
next up
  task_d51xh0  task  proposed  Repeat the unreadable files at the end
    released by  task_9w4hzd  task  accepted  Report unreadable files clearly
```

"Next up" doesn't mean ready to build. The second task is still only proposed, and `mason gate` is the command that checks for that. The list is in order of ID, not importance.

If the first task had been rejected instead, the second would stay blocked until you removed the link or pointed it at another task. `mason where` says that the rejected task "never releases this task".

A question is open until an accepted decision answers it, a belief that's still held does, or somebody drops it. In our example the answer is only proposed, so the question is still listed, with the answer under it. If you accept one answer while another is still waiting, the question stays on the list.

### The stage

The stage isn't stored anywhere. `mason` asks these questions in order, and stops at the first "no":

1. Is there a PRD in force? If not, the stage is "ideation".
2. Are all the PRDs accepted, with at least one requirement? If not, "PRD".
3. Does a task implement each requirement, and does each unfinished task implement one? If not, "tasks".
4. Are all the tasks done? If not, "building".

If the answers are all yes, it says "every stage met". Otherwise it lists what's missing.

The stage can go backwards. Add a second PRD to a finished initiative, and it's back at "PRD" until that one has a requirement and is accepted. [From an idea to finished work](idea-to-finished-work.md) explains what the stages are for.

### Asking GitHub

The files don't always have the whole answer. A task can be moved to a GitHub issue, and then it's finished when the issue is closed. Until then `mason where` lists it under "promoted", and not under "in progress", "next up" or "blocked". So `mason` asks GitHub, through GitHub's own command line tool, `gh`, and the login you have there.

It keeps the answers in `.loremason/cache/issues/` and normally uses them for five minutes before asking again. `mason where --refresh` asks straight away. If a task is waiting for an issue in another initiative, `mason where` uses the saved copy and says that it didn't refresh it.

If GitHub can't be reached, you still get an answer. `mason` gives the whole request five seconds, then uses the copy it has and says why. We tried this with a stand-in for `gh`. We moved our first task to an issue, let `mason` fetch it once, and then made the stand-in fail:

```text
blocked
  task_d51xh0  task  proposed  Repeat the unreadable files at the end
    waiting on  task_9w4hzd  task  accepted  Report unreadable files clearly  (promoted, issue open)
      shown from the copy fetched just now; GitHub couldn't be reached
```

Without a saved copy it says that the issue's state "isn't known", and the second task stays blocked.

The first time `mason` fetches an issue, it also writes a fingerprint of the issue's text into the record that holds its address. It writes it into the links of work that follows the issue too, such as the task's plan. That's how it notices later changes to the issue. It also means that `mason where` can leave you with changed files to commit.

To stop `mason` asking GitHub at all, set `fetch: off` under `issues` in `.loremason/config.yaml`. The environment variable `LOREMASON_ISSUES_FETCH` overrides that.

### The other questions

The other commands open the index in the same way and look up something different in it.

`mason find` searches the titles and text of all the records, and the saved text of issues. A record has to contain all of your words, as whole words, so `file` doesn't find `files`. It doesn't search the other fields in a record's header. The accepted decision in our example has the criterion "No file is silently misread", and `mason find misread` finds nothing.

No command answers "why did we do this?" directly. You follow the links with `mason show`. For that same decision it prints, among other links:

```text
links out:
  answers  q_3fz8km  question  -  How should validate treat non-UTF-8 files?
  decided_by  who_4d9snc  actor  -  The maintainer
  relies_on  bel_7k3m9q  belief  held  validate doesn't handle non-UTF-8 input  pinned r1 ...
```

So it answered a question, and it relied on a belief. `mason show bel_7k3m9q` then lists the evidence for the belief. If nobody wrote a reason down or linked it, you won't find it this way.

`mason dependents` goes in the other direction, to what was built on a record. The number is how many links away it is:

```text
$ mason dependents req_5txk3a
1  task_9w4hzd  task  accepted  Report unreadable files clearly  via implements of req_5txk3a
1  task_d51xh0  task  proposed  Repeat the unreadable files at the end  via implements of req_5txk3a
2  plan_k2x8wd  plan  accepted  Plan for reporting unreadable files  via derived_from of task_9w4hzd
3  step_2c7rq1  step  accepted  Catch the decode error  via part_of of plan_k2x8wd
...
```

It follows only the links that carry a change from one record to the next. Waiting for a task isn't one of them, so `mason dependents task_9w4hzd` doesn't list our second task, although it's waiting for the first.

### How agents use it

Agents run the same commands and read the same text as you do. When a Claude Code session starts, a script in the loremason plugin (a *hook*) tells Claude which initiative the session belongs to:

```text
loremason: this session's initiative is robust-validate.
```

A new session has none, and the hook says how to name one: `mason session robust-validate`. That writes a record of the session, linked to the initiative. From then on, `mason where` in that session needs no argument.

The hook gives Claude only the name. It doesn't run `mason where`, so Claude doesn't know how the work stands until it asks. Many of the plugins' skills tell Claude to use `mason where` and `mason show` to find the records they need, but no program makes it look.

### What it can't tell you

`mason` reports what the records say. If nobody marked a task done, it isn't done, and if somebody marked it done too early, `mason where` believes them.

It knows only the files in the workspace it's using. A git worktree has its own copy of the records and its own index, so records that are on another branch don't show up until they're merged.

It can tell you what's blocked now, but not what was blocked last week or what has changed since. For that you need the git history.

## Where to look in the code

Start with `whereCmd` in `cmd/mason/where.go`, which has the steps in order. In `internal/index`, `index.go` decides whether to rebuild, `build.go` writes the database, and `where.go`, `release.go` and `stage.go` work out the lists and the stage. `query.go` there has the lookups for `find`, `show` and `dependents`. The rules that are stored when the index is built, such as what's in force and what belongs to an initiative, are in `internal/graph`. `packs/foreman/issues` asks GitHub, and `plugins/core/hooks/session-start` is the hook. The example is in `testdata/worked-example`.
