# Foreman (delivery design), part 2: the landscape

## Why this exists

Task tracking is a crowded field, and spec-driven agent tools have multiplied since 2025. This part says which community tools overlap delivery, which are worth adopting rather than rebuilding, and what none of them does. That last answer is what justifies building our own. The survey was done in December 2026 and isn't exhaustive. Where a detail wasn't confirmed at the source, it says so.

## Where they fit

```mermaid
flowchart LR
  shape["<b>Shape and plan</b><br/>(agentic)<br/>Spec Kit<br/>OpenSpec<br/>Task Master<br/>BMAD<br/>Kiro specs"]
  local["<b>Tasks in the repo</b><br/>Backlog.md<br/>Beads<br/>git-bug"]
  bridge["<b>Bridges</b><br/>gh-issue-sync<br/>bugwarrior"]
  tracker["<b>Trackers</b><br/>GitHub Issues + gh<br/>Linear<br/>Jira"]
  shape -->|export tasks| tracker
  local --> bridge --> tracker
```

Delivery spans all four boxes. What it adds sits *beside* them: links from a task to the decisions and beliefs it rests on, and a re-check when any of them changes.

## By kind

### Trackers

- **GitHub Issues with the `gh` CLI (command-line interface)** is today's target. Sub-issues, issue types and Projects cover most of what a small team plans with. One GraphQL query per repo can ask what changed, and `gh` handles authentication. None of these trackers works offline or links an issue to the reasoning behind it.
- **Linear** and **Jira** are the likely swap targets. Both have full APIs and webhooks. Neither has a local mode, and their field models leak into anything that copies them.

### Tasks in the repo

- **[Backlog.md](https://github.com/MrLesk/Backlog.md)** keeps one markdown file per task, with frontmatter, a board and an MCP (Model Context Protocol) server for agents. It's the closest to our record format. It has no typed links, no fingerprints and no promotion to a tracker.
- **[Beads](https://github.com/steveyegge/beads)** is a dependency graph of issues built for agents, with a "ready work" query and hash IDs. It now stores its data in Dolt, a versioned SQL database. Its links model blocking, not "rests on". It doesn't promote to GitHub Issues, though a third-party fork stores issues there directly.
- **[git-bug](https://github.com/git-bug/git-bug)** stores issues as git objects, with two-way bridges to GitHub, GitLab and Jira. It's a mature example of one importer and one exporter per tracker.

### Shaping and planning with agents

- **[Spec Kit](https://github.com/github/spec-kit)** runs constitution, spec, plan, tasks, implement as slash commands. Extensions turn `tasks.md` into GitHub issues ([extensions](https://github.github.com/spec-kit/extensions/overview.html)). The export goes one way, and the files stay as a second copy.
- **[OpenSpec](https://github.com/Fission-AI/OpenSpec)** writes a spec change for each proposal and archives it when the work is done. It's lighter than Spec Kit, with no tracker.
- **[Task Master](https://github.com/eyaltoledano/claude-task-master)** turns a PRD (product requirements document) into tasks and subtasks with dependencies in `tasks.json`. Not confirmed: whether it exports to a tracker beyond scripts.
- **[BMAD](https://github.com/bmad-code-org/BMAD-METHOD)** uses role agents (product manager, architect, scrum master, developer) to write story files with acceptance criteria. Its roles map onto our `foreman:task-drafter`, `foreman:planner` and `foreman:implementer`.
- **Kiro specs** write requirements in EARS (Easy Approach to Requirements Syntax), then a design, then tasks, inside one IDE (integrated development environment). They put the criteria first, but nothing is portable.

### Bridges

- **[gh-issue-sync](https://github.com/mitsuhiko/gh-issue-sync)** mirrors issues into `.issues/*.md` with pull, push and sync, and ships an agent skill. It's the closest match to our cache. It keeps an editable full copy, though, so there are two writers. It's young (v0.3, January 2026) and its README says it is entirely LLM (large language model) generated.
- **[bugwarrior](https://github.com/GothenburgBitFactory/bugwarrior)** pulls from about 25 trackers into Taskwarrior, one service class per tracker. It's pull-only on purpose, to avoid conflicts.

### Acceptance criteria

**Cucumber** and **[godog](https://github.com/cucumber/godog)**, its official Go port, run Gherkin through step definitions. Our criteria are for reading. godog stays an option if a task's criteria ever become worth executing, because the text wouldn't change.

## What none of them does

1. **A task that knows what it rests on.** No tool links a task to the decisions and beliefs behind it, fingerprints them, and flags the task's plan when one changes. Spec Kit's constitution and Beads' dependencies come nearest, by convention and by blocking.
2. **One source of truth after promotion.** Every bridge either mirrors in full (gh-issue-sync, git-bug) or exports one way and keeps its own copy (the Spec Kit extensions). None leaves a hollow record that points at the issue.
3. **Tracker edits flowing back into the graph.** No cache turns an edit to an issue's content into a re-check of what was built from it.
4. **A reviewed shape.** BMAD stories and Kiro requirements look like our task shape, but no agent reviews them against it before they can be promoted.

## Lessons from them

- **Two-way sync breaks.** bugwarrior chose pull-only, gh-issue-sync skips pulls that conflict, and git-bug needs merge logic. Hollowing a task on promotion avoids this by leaving one writer.
- **Fingerprint the content, not `updatedAt`.** Comments and labels also change `updatedAt`. We already do this.
- **Batch the "what changed?" query, or the rate limit runs out.** We already do this too.
- **Keep the adapter narrow.** bugwarrior and git-bug both use one adapter per tracker, mapped onto one common issue shape. That's the shape of our `Tracker` interface: create, get, ask what changed, parse a URL.

## What we adopt

- **Adopt:** `gh` as the tracker plumbing (already done), and godog later, only if criteria become executable.
- **Borrow:** gh-issue-sync's agent-skill packaging, and its saved copies of the issue as last fetched, which make a three-way comparison possible. bugwarrior's one adapter per tracker.
- **Don't adopt:** a full mirror (it means two writers), or a spec framework's pipeline wholesale. Shaping, reviewing and flagging are the reasoning we keep as our own.
