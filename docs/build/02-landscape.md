[← Page 1: the model](01-model.md)

# Bounded build planning, page 2 of 2: the landscape and research it draws on

This page lists the research and tools the model on page 1 draws on, and where it differs from them. The survey was done in December 2026. Numbers are as each source reports them, not re-checked, and vendor results are marked.

## Planning into bounded units

- **CodePlan** (Microsoft) plans from a typed dependency graph, with a rule for each kind of change that adds the code it may affect. It brought 5 of 6 repos to a passing build, against 0 of 6 for repair guided by build errors ([paper](https://arxiv.org/abs/2309.12499)). *Takeaway:* derive call sites from references rather than list them; we do this for a brief's bounds.
- **Google's internal migrations** find the edit set through Kythe references, edit file groups, then gate on build and tests. 80% of landed changes in one migration were fully AI-authored, and 5,359 files moved from JUnit 3 to 4 in three months ([paper](https://arxiv.org/html/2501.06972)). *Takeaway:* references, bounded edits and a build gate work at scale for mechanical changes.
- **Agentless** narrows from files to signature skeletons to edit locations before it edits. It scored 32% on SWE-bench Lite at about $0.70 per issue, with localization costing about $0.02 ([paper](https://arxiv.org/abs/2407.01489)). *Takeaway:* a symbol map is a cheap way to scope work.
- **RepoGraph** adds a symbol graph to existing agents, for about 2 points on SWE-bench Lite ([paper](https://arxiv.org/html/2410.14684v2)). *Takeaway:* a map alone helps a little; the gain comes from planning with it.
- **Patch size.** Single-file patches under 5 lines were solved 48% of the time, against under 10% for patches over 3 files or 100 lines ([paper](https://arxiv.org/html/2505.23419)). Part of that is that small patches go with easy tasks ([paper](https://arxiv.org/html/2608.15579)). *Takeaway:* small units succeed more often, with a confound.
- **Aider's architect and editor mode** pairs a strong planner with a cheap editor. The pair scored 85.0 on Aider's edit benchmark against 79.7 for the planner alone (vendor's own) ([post](https://aider.chat/2024/09/26/architect.html)). *Takeaway:* plan with a strong model, edit with a cheap one.
- **Claim Plane** has a strong planner declare write-sets for a smaller coder. Enforced before writing, it raised pair pass from 23.3% to 50.0% but ran 96.7% of runs one at a time. Enforced during the run, it blocked 46 of 90 runs, 45 of them on files that were declared with too little of each file covered ([paper](https://arxiv.org/abs/2608.00947)). *Takeaway:* allow-lists work, and under-declaring is their main failure. Our bounds allow new private helpers in named files for that reason.
- **CooperBench** found two agents splitting one job succeed about 30% less often than one agent doing both ([paper](https://arxiv.org/abs/2601.13295)). *Takeaway:* expect narrow waves; the saving comes from cheap models on tight briefs, not from parallel work.

No published study varies brief size for cheap coding agents on a real repository. The run log is how we get that data.

## Retries, restarts and turn caps

- **SWE-agent**: solved runs took a median of 12 steps and failed runs a mean of 21. After one failed edit, the chance of eventual success fell from 90.5% to 57.2% ([paper](https://arxiv.org/abs/2405.15793)). *Takeaway:* agents succeed fast and fail slow, so a bigger budget rarely rescues a run.
- **Turn control** (TRAE Agent): a cap at the 75th percentile of a model's own turn counts, with a "turns left" reminder, cut cost by 24 to 68% for a small loss. At the 25th percentile some models collapsed, one from 63% to 26% ([paper](https://arxiv.org/html/2510.16786v2)). *Where we differ:* our long bounded briefs succeeded, and a cap at our 75th percentile (18 turns) would have cut off 13 of 54 good ones. We cap at about 30, with a forced report three turns before.
- **FailFast-RestartSmart**: a fresh restart offered the old diff raised the solve rate from 66.6% to 71.8%; a cold restart without it reached 66.8% ([paper](https://arxiv.org/abs/2608.03222)). *Takeaway:* restart with the old diff rather than repair in place.
- **Practitioner advice** from Devin, the Claude Code docs and Factory says the same: start over with a better brief after repeated failures (opinion, not measured).

## Mechanical gates before review

- **SWE-agent's lint gate** rejects edits that fail a syntax check. Removing it dropped the score from 18.0 to 15.0 on SWE-bench Lite ([paper](https://arxiv.org/abs/2405.15793)). *Takeaway:* cheap mechanical checks pay.
- **Outside feedback.** Models rarely fix their own reasoning without it ([paper](https://arxiv.org/abs/2310.01798)), and model judges favour their own output ([paper](https://arxiv.org/abs/2404.13076)). *Takeaway:* gates first, then a reviewer in a fresh context.
- **Tests in the prompt** add roughly 9 to 13 points ([paper](https://arxiv.org/html/2402.13521v2)), but stronger models game tests that conflict with the spec, and monitors catch only 42 to 65% of it ([paper](https://arxiv.org/abs/2510.20270)). *Takeaway:* write the tests apart from the code; wave 0 writes them before any body.
- **Edit-time hooks** in Claude Code can block edits outside a list, but writes through the shell get past them ([docs](https://code.claude.com/docs/en/hooks-guide)). *Where we differ:* we check the diff from git after the brief, which can't be bypassed, and keep no hook.
- **Cursor** found that demanding a perfect result on every commit stalled hundreds of agents (vendor-observed) ([post](https://cursor.com/blog/self-driving-codebases)). *Where we differ:* the gate fails only harmful strays and logs the rest.

The gate leaves out `staticcheck` until its findings are known, because a noisy step teaches agents to ignore the gate.

## Symbol and AST tools

An AST (abstract syntax tree) or symbol tool answers "where is this defined, and who uses it" without an agent reading whole files. The build names no language; each language's tools come in a toolset. The first toolset, `go`, is built from the Go tools below, and the cross-language tools are candidates for later toolsets.

| Tool | What it gives | Our use |
|---|---|---|
| `mason symbols` (ours) | a JSON (JavaScript Object Notation) table of every symbol with its signature, a hash of its source and its callers, and a diff of two tables; the same binary runs at base and head | the planner, and the gate's third step |
| `go/packages` and `go/types` | exact, type-checked symbols, signatures and uses | the base of `mason symbols`; a prototype read loremason in 1.5 to 2.5 s |
| `gopls mcp` | eight MCP (Model Context Protocol) tools that look symbols up by name; starts in 0.3 s; answers in long Markdown written for a model | implementers, limited to four read-only tools: `go_search`, `go_symbol_references`, `go_package_api` and `go_diagnostics`. The brief says when to use them |
| `apidiff` | exported API (application programming interface) changes between two versions; can't see behaviour | the gate's third step |
| `gofmt`, `go vet`, `go test` | formatting, vet checks and tests | the gate's other steps |
| Serena | MCP symbol tools over each language's server | waits: needed hand setup, writes `.serena/` into the repo, took 107 s for its first query, couldn't find a method under its type |
| `scip-go` | a cross-language index of definitions and references | waits: needs its own diff tooling for a gate |
| ctags, tree-sitter, ast-grep | definitions only; syntax trees for many languages (Aider's repo map); structural search and rewrite | not used for Go, where the type checker gives exact answers |
| Claude Code LSP (Language Server Protocol) tool | references and definitions through gopls | not used: works only when the session starts in the Go module, and finds symbols by line and column, not by name |

No community tool gives a gate a deterministic table it can diff: gopls answers in prose for a model, and Serena's JSON comes one query at a time. So we own the table and adopt gopls for lookups.

## Our own runs

| Run | Setup | Result |
|---|---|---|
| Another product, main build | one up-front plan, free-text steps, no bounds, image tests inside steps | 15 of 25 first tries hit the 40-turn cap with no report; 18 of 52 agents failed; steps took 2 to 4 tries and touched a median of 13 files in 5 packages |
| The same product, fix rounds | a planner cut findings into bounded briefs; image tests once per round | 14 of 15 briefs finished first try; the one that ran the container image took six; 1 of 30 agents failed |
| loremason builds from briefs | bounded briefs with declared files | all 54 finished first try, median 12 turns, longest 30; across 37 briefs only one file fell outside the declared lists |
| Domain-first testing | from a PRD with no tasks or code models (the fuller, diagram-led form that change contracts replace) | 33 briefs at about 10 turns each, but planners spent 45% of output tokens, mostly re-reading the repo; unplanned fix agents averaged 28 turns |
| Domain-first method | code models reviewed, then planned briefs | all 7 briefs finished first try; a model's Go example passed three review rounds and didn't compile; the one task with no model carried the only high-severity bug |
| Code models against what was built | two loremason models set against their merged diffs | the small model named 64% of changed symbols exactly, the rest private helpers and mid-build changes; 314 of the large one's 441 changes were one package move; a script pulled only 38 to 55% of names from prose |

Builds that kept a reviewed, standing domain model held together better than one that wrote its model in one pass and never checked the code against it.

## What we adopt, what we own

The rule: adopt stable, deterministic community tools, and own the layer agents work in.

| Piece | Adopt or own | Why |
|---|---|---|
| `go/packages`, `go/types` | adopt | exact answers, maintained by the Go team |
| `gopls mcp`, read-only | adopt | already installed, fast, writes nothing, looks up by name |
| `gofmt`, `go vet`, `apidiff`, `go test` | adopt | standard, deterministic checks for the gate |
| `mason symbols` | own | no tool gives a diffable table with callers |
| Bounds, waves, wave 0 and the gate's stray rules | own | they fit our change contracts and briefs |
| Restarts, caps, run log and end-of-run list | own | tuned from our own logs |
| Serena, `scip-go` | wait | until a product that isn't Go needs symbol tools |

---

[← Page 1: the model](01-model.md)
