# How a build run works

A build run takes a PRD (product requirements document) you've accepted and leaves the code for it on a branch for you to merge. To use one, read [Building from a PRD](../guide/build-runs.md).

## How it works

A script, a set of *agents* and a command called `mason run` share the work. Yellow is for agents and blue for `mason run`, here and below.

```mermaid
flowchart LR
  script["<b>Script</b><br/>sets the order<br/>of the steps"]
  agents["<b>Agents</b><br/>plan, write code<br/>and review it"]:::agent
  small["<b>Small agent</b><br/>runs a command"]:::agent
  mason["<b>mason run</b><br/>tests the work,<br/>keeps records"]:::mason
  branch[("Branch<br/>with the code")]
  script -->|starts| agents -->|commit to| branch
  agents -->|"save plans<br/>with"| mason
  script -->|starts| small -->|runs| mason
  mason -->|"tests a<br/>copy of"| branch
  small -.->|"passes back<br/>the result"| script
  classDef agent fill:#ffe9bf,stroke:#b37400,color:#111
  classDef mason fill:#cfe3ff,stroke:#2f6db5,color:#111
```

The run doesn't go by what agents say of their work. `mason run` tests the code itself, and refuses to mark a task finished unless its own records show that the tests passed.

The script can only start agents, so a small one stands between it and `mason run`.

### From a PRD to tasks

The task writer, an agent, splits the PRD by outcome, so a task is something that will be true for somebody once it's done. It describes that in a few concrete situations, called *scenarios*. One from a real task:

```gherkin
Scenario: A promoted task whose issue is open
  Given a promoted task whose issue is open
  When mason pages runs
  Then the task's line under Tasks ends with "open", followed by a link to the issue
```

The run accepts the tasks without waiting for you. Nothing checks that they cover the whole PRD.

The task writer also notes which tasks need another one first, and they're built one at a time in that order.

### The steps of a task

A rectangle with no colour takes both.

```mermaid
flowchart TD
  subgraph planning["Planning"]
    direction LR
    draft["Draft a plan"]:::agent --> planreview["Review<br/>the plan"]:::agent --> fixplan["Fix the plan,<br/>if needed"]:::agent --> save["Save<br/>the plan"]:::mason
  end
  recheck["Check the plan,<br/>if files it names<br/>have changed"]
  build["Write and check<br/>the code, part<br/>by part"]
  subgraph testing["Testing"]
    direction LR
    suite["Full test suite"]:::mason -->|fails| repair["One repair"]:::agent --> again["Full test suite<br/>again"]:::mason
  end
  subgraph reviewing["Reviewing"]
    direction LR
    mutation["Mutation test,<br/>for Go"]:::mason --> slow["Slow tests,<br/>if separate"]:::mason --> review["Review<br/>the code"]:::agent
  end
  fixes["Build and check<br/>fixes, then test<br/>as before"]
  done(["Finished"])
  stopped(["Stopped"])
  planning --> recheck --> build --> testing
  testing -->|passes| reviewing
  testing -->|"still fails"| stopped
  reviewing -->|"something to fix"| fixes
  reviewing -->|"nothing to fix,<br/>or only wording"| done
  fixes -->|passes| done
  fixes -->|"still fails"| stopped
  classDef agent fill:#ffe9bf,stroke:#b37400,color:#111
  classDef mason fill:#cfe3ff,stroke:#2f6db5,color:#111
  style planning fill:none,stroke:#888
  style testing fill:none,stroke:#888
  style reviewing fill:none,stroke:#888
```

### Planning

An agent called the planner (`foreman:run-planner`) decides what will change in the code, and cuts the work into *briefs*. A brief is a set of instructions for one implementer, the agent that writes the code. It says what to build and where, which scenarios to prove and which test command to run.

The plan's reviewer is told to report only serious faults, such as a scenario that no brief builds or no test proves, or a rule put in a command that the domain could hold.

`mason run` refuses a plan that names no test for a scenario, or that tests one in a command or a whole journey without saying why the domain can't prove it. Reviewers judge whether the test and the reason are any good.

### Planning ahead

While one task is built, the next is planned, even if it needs the first.

```mermaid
flowchart LR
  start(["This task<br/>is planned"])
  build["This task<br/>is built, tested<br/>and reviewed"]
  plan["Next task<br/>is planned, its<br/>plan reviewed"]:::agent
  changed["Did a commit<br/>change a file the<br/>plan names since<br/>planning began?"]:::mason
  check["Planner checks<br/>the plan against<br/>the code"]:::agent
  next["Next task<br/>is built"]
  start --> build -->|"when it<br/>has ended"| changed
  start -->|"at the<br/>same time"| plan --> changed
  changed -->|yes| check --> next
  changed -->|no| next
  classDef agent fill:#ffe9bf,stroke:#b37400,color:#111
  classDef mason fill:#cfe3ff,stroke:#2f6db5,color:#111
```

The next task's planner and reviewer may see half-changed code. They're told to read the other task's plan and change nothing, but no command enforces that.

In the check, the planner is told to correct only what no longer fits. It can also [stop the task](#when-a-task-stops). Nobody reviews the plan again. `mason run` goes by file names alone, so it misses a change in a file the plan doesn't name, such as a new caller of a function the plan changes.

### Building and checking a wave

A *wave* is a set of briefs that implementers build at the same time. A brief that needs another's code goes in a later wave. The task above had three briefs.

```mermaid
flowchart TD
  first["Wave 1: brief 1,<br/>built and<br/>checked alone"]
  subgraph folder["Wave 2, in one shared folder"]
    direction LR
    two["Implementer<br/>of brief 2"]:::agent ~~~ three["Implementer<br/>of brief 3"]:::agent
  end
  subgraph copy["Each brief, on a fresh copy of the branch"]
    direction LR
    compile["Does it compile?<br/>(for Go)"]:::mason --> test["Does its own<br/>test pass?"]:::mason
  end
  again["New implementer,<br/>stronger model"]:::agent
  built(["Brief is built"])
  failed(["Brief has failed,<br/>task goes on"])
  first --> folder -->|"when both have finished"| copy
  copy -->|passes| built
  copy -->|"fails once"| again -->|"checked again"| copy
  copy -->|"fails twice"| failed
  classDef agent fill:#ffe9bf,stroke:#b37400,color:#111
  classDef mason fill:#cfe3ff,stroke:#2f6db5,color:#111
  style folder fill:none,stroke:#888
  style copy fill:none,stroke:#888
```

The implementers in a wave share one folder, so `mason run` refuses a plan that gives two of them the same file. They're told to keep to their own files, but nothing enforces it.

The fresh copy has only what was committed, so a brief can fail there because its code or its test needs a file that nobody committed. For Go, a brief also fails when its test command runs no test at all, such as when the test was never committed.

If a brief fails twice, its commits stay on the branch. The task can still finish if the full test suite passes, and the failed brief goes on the list you get at the end.

### Testing and reviewing the whole task

Once the suite passes, a Go task gets one *mutation test*. A tool makes small changes to the task's lines and lists those that no fast test noticed, for the reviewer to read.

Some products have a separate command for their slow tests. A failure there doesn't start a repair or stop the task. The planner gets it along with the review's findings, and the task can finish with it on the list at the end.

A reviewer then compares the commits with the task and the plan, and marks each finding as a fault, a test gap or wording, which includes taste. If they're all wording, and no slow test failed or ran out of time, nothing is fixed and they go on the list at the end. Otherwise the planner decides which to fix. Nobody reviews the fixes.

### Correcting the docs

At the end, if a task has finished, the docs are read against everything the run changed.

```mermaid
flowchart LR
  read["Read all<br/>the docs"]:::agent -->|"something<br/>wrong"| correct["Correct<br/>each page"]:::agent --> again["Read what<br/>was corrected"]:::agent --> commit["Commit, then<br/>full test suite"]:::agent
  again -->|"still wrong,<br/>once more"| correct
  read -->|"nothing wrong"| over(["Run ends"])
  commit --> over
  classDef agent fill:#ffe9bf,stroke:#b37400,color:#111
```

After two rounds, the rest is left for you.

### When a task stops

The planner can stop a task for three reasons: it would contradict a decision or requirement you've accepted, it goes beyond the PRD, or it changes a public interface that the PRD doesn't mention. The run also stops a task if an agent twice gives no usable answer.

Tasks that depend on the stopped one aren't built. The others are. The stopped task's commits stay on the branch, so if they broke the tests, the next task runs into that failure.

### Starting again

`mason run` saves the result of each check in a small file for the task, and reads those files when you start the run again.

What a task keeps depends on how far it had got.

```mermaid
flowchart LR
  planning(["Being planned"]) --> over(["Starts over"])
  planned(["Planned, waiting<br/>to be built"]) --> waits(["Keeps its plan,<br/>isn't planned again"])
  building(["Being built"]) --> keeps(["Keeps its plan<br/>and the briefs<br/>that passed"])
  review(["In review"]) --> code(["Keeps its code,<br/>is tested and<br/>reviewed again"])
```

A check of a waiting plan that was done still counts, and one that was due is still due.

A stopped task continues by the same rules. If the run was cut off during a task, uncommitted changes are thrown away.

## Where to look in the code

Start with `plugins/foreman/skills/build/build.workflow.js`, which has the order of the steps and what the agents are asked. The agents' standing instructions are in `plugins/foreman/agents/`, except the reviewer's, in `plugins/core/agents/reviewer.md`. `packs/foreman/buildrun/` has the checking and the saved state.
