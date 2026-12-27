# What loremason is made of

loremason keeps what a project knows, and why, in small linked files. Commands work out what follows from those files, and Claude Code uses both to plan, build and review. This page shows how the parts fit together, and the other internals pages take them one at a time. For what it's good for and how to install it, read the [README](../../README.md).

## How it works

The example project in loremason's tests is about `validate`, a program that checks the files in a folder. It crashed on a file in Latin-1, an older text encoding, because it expected UTF-8, the usual one.

### Records and links

Each thing the project learned or decided is a *record*, a markdown file about that one thing. Each arrow is a link, written in the record it starts from.

```mermaid
flowchart RL
  crash["<b>Evidence</b><br/>validate fails on<br/>a Latin-1 file"]
  issue["<b>Evidence</b><br/>An issue reports<br/>the same error<br/>on a UTF-16 file"]
  corrupt["<b>Evidence</b><br/>The Latin-1 file<br/>was corrupted"]
  belief["<b>Belief</b><br/>validate doesn't<br/>handle<br/>non-UTF-8 input"]
  decision["<b>Decision</b><br/>Reject<br/>non-UTF-8 files<br/>with a<br/>clear error"]
  task["<b>Task</b><br/>Report<br/>unreadable<br/>files clearly"]
  belief -->|supported by| crash
  belief -->|supported by| issue
  corrupt -->|undermines| crash
  decision -->|relies on| belief
  task -->|relies on| belief
```

They are separate files because they can go wrong separately. The crash did happen, but the Latin-1 file turned out to be damaged, so the belief has less behind it. The links show what else that puts in doubt: the decision and the task.

### One request, through all the parts

Suppose you now ask Claude to re-check what is out of date. The core *plugin*, a set of instructions that Claude Code loads, has a *skill* for this, which tells Claude what to do and in what order. Here `mason`'s answers come from a real run, shortened, and Claude's steps are what the skill asks for, with a judgment we made up.

```mermaid
%%{init: {"sequence": {"width": 150, "actorMargin": 40, "mirrorActors": false}}}%%
sequenceDiagram
  participant Y as You
  participant C as Claude,<br/>with the skill
  participant M as mason
  participant R as Records
  Y->>C: Re-check what<br/>mason stale lists
  C->>M: mason stale
  M->>R: follows the links
  M-->>C: the decision<br/>and the task
  C->>M: mason recheck,<br/>for the task
  M-->>C: doubted by: The Latin-1<br/>file was corrupted
  Note over C: Judges: the other<br/>crash is enough
  C->>M: mason recheck,<br/>with that reason
  M->>R: saves the reason<br/>as evidence
  Note over C: Then re-checks<br/>the decision
  C-->>Y: a draft, if the<br/>decision should change
```

`mason` is a command line program. It found the two records by following links, so if nobody had written the links, it would have listed nothing. It can't say whether the task is still right. It only insists on a reason, and keeps it.

### Who does what

| | What they do | What to keep in mind |
|---|---|---|
| **Programs** | Check links, list what's blocked or out of date, run the tests in a build | They go by what the files say, and ask GitHub only about tasks moved to an issue. None of the commands calls an AI model, so you can use `mason` without Claude. |
| **Agents** | Write records and code, and review both | They're told what to run and what to leave to you, but they can fail to follow that. |
| **You** | Decide what gets built, and merge it | A build run accepts the tasks it writes from a PRD (product requirements document) you've accepted. |

In a build, a script in the foreman plugin starts the agents in order.

Some limits are enforced by a program: `mason run`, which keeps track of a build, refuses a PRD that isn't accepted. But no program checks who did the accepting. An agent is told not to accept a PRD or a decision for you, but `mason` would let it.

### The core and its packs

The *core* is what any project can use. A *pack* adds what one kind of work needs: foreman is for building software, and sparky for electronics. Here and below, yellow marks agents and their instructions, and blue marks compiled code.

```mermaid
flowchart BT
  subgraph core["Core"]
    direction LR
    coreplugin["<b>loremason plugin</b><br/>skills for<br/>records, and the<br/>reviewer agent"]:::agent
    mason["<b>mason</b><br/>and the core's<br/>record types"]:::mason
  end
  subgraph foreman["foreman"]
    direction LR
    fplugin["<b>foreman plugin</b><br/>agents that plan<br/>and write code"]:::agent
    fcode["<b>Code for</b><br/>build runs and<br/>GitHub issues"]:::mason
    fcmd["<b>foreman</b><br/>tools for code<br/>and docs"]:::mason
  end
  subgraph sparky["sparky"]
    direction LR
    splugin["<b>sparky plugin</b><br/>skills to review<br/>a design, and to<br/>swap a part in a<br/>drawing and its<br/>intended circuit"]:::agent
    chain["<b>Record type</b><br/>chain, the path<br/>power takes"]:::mason
    scmd["<b>sparky</b><br/>checks voltage<br/>along a chain,<br/>and a drawing<br/>against the part<br/>records and the<br/>intended circuit;<br/>writes the<br/>circuit once a<br/>person approves"]:::mason
  end
  fplugin -->|uses the reviewer| coreplugin
  splugin -->|uses the reviewer| coreplugin
  fcode -->|built into| mason
  chain -->|built into| mason
  classDef agent fill:#ffe9bf,stroke:#b37400,color:#111
  classDef mason fill:#cfe3ff,stroke:#2f6db5,color:#111
  style core fill:none,stroke:#888
  style foreman fill:none,stroke:#888
  style sparky fill:none,stroke:#888
```

The *intended circuit* says how a board should be wired.

The arrows go one way. Both packs need the core, and the core's code in `internal/` never imports a pack's, which a lint rule enforces. `mason` also refuses to load a pack that redefines one of the core's record types.

Because `mason` has every record type compiled in, adding one means changing loremason and building it again.

### Workspace and product

A *workspace* is the folder that holds the records. A *product* is a repository whose code loremason helps to build. The workspace can be inside the product's repository, or in one of its own that serves several products.

```mermaid
flowchart LR
  claude["<b>Claude Code</b><br/>with the plugins"]:::agent
  cmds["<b>Commands</b><br/>mason, sparky,<br/>foreman"]:::mason
  subgraph ws["Workspace"]
    records["<b>graph/</b><br/>the records"]
    config["<b>.loremason/config.yaml</b><br/>where the products are"]
  end
  product["<b>Product</b><br/>your code"]
  claude -->|runs| cmds
  claude -->|fills in the text of| records
  claude -->|writes code in| product
  cmds -->|"create, link<br/>and check"| records
  cmds -->|read| config
  cmds -->|"test, check<br/>and commit to"| product
  classDef agent fill:#ffe9bf,stroke:#b37400,color:#111
  classDef mason fill:#cfe3ff,stroke:#2f6db5,color:#111
  style ws fill:none,stroke:#888
```

`mason` creates the records, notes which version of a record a link was made to, and lists the links to re-check. `sparky` only reads them, and `foreman` doesn't use them: it works on the product.

`mason` and `sparky` look for the workspace in the current folder and then in the folders above it. The workspace's settings say where its products are, but nothing in a product points back. In a separate product repository, `mason` says `no workspace here` unless `LOREMASON_WORKSPACE` names the folder.

The commands and the plugins are installed separately, and nothing checks that their versions match.

### What it leaves alone

**It doesn't watch.** Nothing runs in the background. When a session starts, the core plugin tells Claude which initiative (a goal that groups the work) it belongs to, or that `mason` is missing. Anything else is noticed only when somebody runs a command.

**It doesn't judge.** `mason validate` finds a broken link, but a poor decision passes, and a task marked as done is taken as done.

**It doesn't merge.** A build run leaves its work on a branch for you.

## Which page to read next

If you're going to change loremason, start with [How records and links work](records-and-links.md), because everything else works on those files. Otherwise, pick the question you have:

- What happens between a loose thought and merged code? [How an idea becomes finished work](idea-to-finished-work.md)
- What happens while it builds? [How a build run works](build-runs.md)
- How did `mason stale` know? [How loremason notices something is out of date](staying-current.md)
- How does it work out what's next or blocked? [How loremason answers questions](answering-questions.md)
- How does a number from a datasheet reach a circuit check? [How a power path is checked](parts-and-margin-checks.md)

## Where to look in the code

`cmd/` has the three commands, `internal/` the core's code and `schema/` the core's record types. The packs' code is in `packs/`, and the three plugins are in `plugins/`. `cmd/mason/types.go` adds sparky's record type to `mason`, and `cmd/mason/foreman.go` adds foreman's commands. The example is in `testdata/worked-example`. [How the code is organised](code-layout.md) describes the packages.
