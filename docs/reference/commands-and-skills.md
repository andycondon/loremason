# Commands, skills and agents

Everything you can run or ask for in loremason, grouped by the job. For the flags of a command, run it with `--help`, as in `mason new --help`.

- **Commands** start with `mason`, `sparky` or `foreman`. You or Claude can run them in a shell. They exit 0 when they succeed, 1 when something failed or didn't pass, and 2 when they were called wrongly.
- **Skills** are instructions Claude follows. Ask in your own words, as in the examples, or type the name with a slash, as in `/loremason:recheck`. The part before the colon is the plugin it comes with.

`foreman:build`, `foreman:draft-change-contract` and the review skills of foreman and sparky, except `foreman:review-task`, also need the `loremason` plugin, because they use its reviewer.

## Set up

| Name                     | What it's for                                                                                     |
| ------------------------ | ------------------------------------------------------------------------------------------------- |
| `mason init`             | Make a folder a workspace                                                                         |
| `mason install-toolsets` | Install the tools a build needs, for each [toolset](configuration.md#toolsets) your products list |

## Write something down

| Name                         | What it's for                                                                   |
| ---------------------------- | ------------------------------------------------------------------------------- |
| `mason new <type>`           | Create a record of any type                                                     |
| `loremason:new-initiative`   | "Start an initiative for the billing rewrite"                                   |
| `loremason:capture-idea`     | "Keep that as an idea: a dry run for every command"                             |
| `loremason:capture-question` | "Capture a question: do we keep the old API?"                                   |
| `loremason:record-finding`   | "Record that the cache is empty after a deploy"                                 |
| `loremason:record-decision`  | "Record that we keep the old API". The decision is proposed until you accept it |
| `loremason:part-intake`      | "Add a part record from this datasheet"                                         |

## Find things and see where work stands

| Name               | What it's for                                                              |
| ------------------ | -------------------------------------------------------------------------- |
| `mason where`      | See an initiative's stage, and what is in progress, next, blocked and open |
| `mason show`       | Read one record and its links in both directions                           |
| `mason find`       | List the records whose title or body has all the words you give            |
| `mason dependents` | List what relies on a record                                               |
| `mason session`    | Say which initiative this session works on, or see which it is             |
| `mason pages`      | Write a page to read for each initiative, `initiatives/<slug>/README.md`   |

## Change and check records

[Rules for records](records.md) says which changes need a new revision.

| Name             | What it's for                                              |
| ---------------- | ---------------------------------------------------------- |
| `mason revise`   | Open a new revision, before you change what a record means |
| `mason sync`     | Pin links and record fingerprints, after you edit          |
| `mason validate` | Check every record, or one                                 |
| `mason status`   | Accept, reject or otherwise set the status of records      |
| `mason progress` | Set how far a task is, such as `done`                      |

## Deal with what is out of date

| Name                | What it's for                                                                  |
| ------------------- | ------------------------------------------------------------------------------ |
| `mason stale`       | List the links that need another look, by what changed                         |
| `mason reopened`    | List what rests on a belief that no longer stands                              |
| `mason recheck`     | See what changed behind a link, or with `-m` record why it still holds         |
| `mason rehash`      | See how a held file or a GitHub issue changed, or with `-m` confirm the change |
| `loremason:recheck` | "Re-check what `mason stale` lists"                                            |

## Agree on what to build

A PRD (product requirements document) says what to build, and its tasks are the pieces of work.

| Name                     | What it's for                                                                    |
| ------------------------ | -------------------------------------------------------------------------------- |
| `loremason:draft-prd`    | "Draft the PRD for billing-rewrite". It needs an accepted decision to start from |
| `loremason:review-prd`   | "Review the PRD of billing-rewrite"                                              |
| `foreman:draft-task`     | "Draft a task from what we just discussed"                                       |
| `loremason:new-task`     | "Write up a task to add retries", when there is no discussion to draw on         |
| `foreman:group-findings` | "Group the findings of billing-rewrite into tasks"                               |
| `foreman:review-task`    | "Review task_wzsxyw"                                                             |

## Move a task to a GitHub issue

See [Tracking tasks on GitHub](../guide/tracking-tasks-on-github.md).

| Name                   | What it's for                                                                      |
| ---------------------- | ---------------------------------------------------------------------------------- |
| `foreman:promote-task` | `/foreman:promote-task task_wzsxyw owner/repo`. Claude can't start this one itself |
| `mason issue-body`     | Print a task's text, to file as an issue                                           |
| `mason hollow`         | Replace a task's text with a link to its issue                                     |

## Build

| Name                             | What it's for                                                                                                                        |
| -------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `foreman:build`                  | "Build prd_3ynd38 for myapp". Writes the tasks of an accepted PRD, then builds and reviews those it can, without stopping to ask you |
| `foreman:draft-change-contract`  | "Draft the change contract for task_wzsxyw": the pieces of code the task will change, for you to agree to first                      |
| `foreman:review-change-contract` | "Review the change contract plan_54kcpw". The drafting skill also runs it                                                            |
| `foreman:planner`                | An agent you ask for: "Plan task_wzsxyw with foreman:planner"                                                                        |
| `foreman:implementer`            | An agent you ask for: "Build the briefs with foreman:implementer"                                                                    |
| `foreman:review-change`          | "Review the change for task_wzsxyw on branch skip-hidden"                                                                            |
| `foreman:testing-method`         | "How do I test this adapter?", for Go code                                                                                           |
| `mason gate`                     | Say whether a task may be planned or built, and why not                                                                              |

## Write and check docs

These work in any git repo, with or without a workspace. `foreman docs check` needs the repo to have a [`.loremason.yaml`](configuration.md#loremasonyaml).

| Name                   | What it's for                                                                        |
| ---------------------- | ------------------------------------------------------------------------------------ |
| `foreman:write-doc`    | "Write a docs page on how sync works", or "Check docs/sync.md" against the code      |
| `foreman:recheck-docs` | "Recheck the docs", after a change to the code                                       |
| `foreman docs check`   | Run the repo's linters, and check the paths, commands, flags and length of its pages |

## Check a circuit

| Name | What it's for |
|---|---|
| `sparky margin` | Calculate the voltage and current margins [along a chain](margin-checks.md) |
| `sparky check` | Check a board's intended circuit (`<board>.circuit.yaml`) against the records, and its drawing against both, with `kicad-cli`. `--swap` also says whether a part swap is finished |
| `sparky accept` | Show the drawing's changes to that file, and write them once you type yes in a terminal. Claude can only see the changes. A new part needs `--line part=line` |
| `sparky:review-design` | "Review the design in chain_7k3m9q" |
| `sparky:swap-part` | "Swap the new buffer into the board", once you've selected the part. Claude is told to leave the result uncommitted for you to review |

## Commands you rarely need

Skills and their agents run these for you, except `mason time-limit` and `foreman lookup`, which none uses yet.

| Name                         | What it's for                                                               |
| ---------------------------- | --------------------------------------------------------------------------- |
| `mason run`                  | Keep the state of a build run and check its work                            |
| `mason toolset`              | Print which toolset covers some files, and its commands                     |
| `mason time-limit`           | Run a command and stop it when its time is up                               |
| `mason symbols`              | Check a list of the named pieces of code (a *symbol table*), or compare two |
| `mason held`                 | Say whether the workspace holds a PDF                                       |
| `mason pdf-text`             | Print a PDF's text by page                                                  |
| `mason write-part`           | Write or update a part record from an extraction file                       |
| `mason file-spot-check`      | File a part's spot check report as evidence                                 |
| `foreman go-symbols`         | Write the symbol table of Go packages                                       |
| `foreman javascript-symbols` | Write the symbol table of JavaScript files                                  |
| `foreman markdown-symbols`   | Write the headings of Markdown pages as a symbol table                      |
| `foreman lookup`             | Offer an agent only the named tools of a code lookup server                 |

## Agents

An agent works apart from your conversation and reports back. Apart from `foreman:planner` and `foreman:implementer`, a skill or its agent starts them for you.

| Agent                             | What it does                                                                                                                  | Started by                                                          |
| --------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| `loremason:reviewer`              | Reviews work against what it was meant to do                                                                                  | the review skills except `foreman:review-task`, and `foreman:build` |
| `loremason:prd-drafter`           | Drafts or revises a PRD and its requirements                                                                                  | `loremason:draft-prd`                                               |
| `loremason:part-coordinator`      | Runs one part's intake: has the datasheet read, writes the record, has it spot-checked, settles disputes and files the result | the `loremason:part-intake` skill                                   |
| `loremason:part-intake`           | Reads a datasheet into an extraction file, or completes or mends that file                                                    | `loremason:part-coordinator`                                        |
| `loremason:part-spot-check`       | Compares some of a part's values with the datasheet                                                                           | `loremason:part-coordinator`                                        |
| `foreman:task-drafter`            | Drafts one task                                                                                                               | `foreman:draft-task`, which `foreman:group-findings` also uses      |
| `foreman:task-reviewer`           | Lists the problems in a task                                                                                                  | `foreman:review-task`                                               |
| `foreman:change-contract-drafter` | Drafts a change contract, and fixes what its review found                                                                     | the two change contract skills                                      |
| `foreman:planner`                 | Splits a task into briefs, each a small job for an implementer                                                                | you                                                                 |
| `foreman:implementer`             | Builds one brief or task, and commits it                                                                                      | you, or `foreman:build`                                             |
| `foreman:task-writer`             | Writes and accepts the tasks of a PRD                                                                                         | `foreman:build`                                                     |
| `foreman:run-planner`             | Plans each task, and the fixes its review calls for                                                                           | `foreman:build`                                                     |
| `foreman:command-runner`          | Runs the `mason run` commands, and commits corrected docs                                                                     | `foreman:build`                                                     |
| `foreman:doc-writer`              | Writes or corrects a docs page                                                                                                | `foreman:write-doc`, `foreman:recheck-docs`, `foreman:build`        |
| `foreman:doc-checker`             | Checks a docs page against the code, all the docs against a change, or several pages together                                 | `foreman:write-doc`, `foreman:recheck-docs`, `foreman:build`        |
