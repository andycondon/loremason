# How loremason notices something is out of date

## What it is

Work is built on things we believe to be true. When one of those turns out to be wrong, or only partly right, the work built on it may need to change. In most projects nobody finds out until something breaks, because nothing records what rested on what.

loremason records it. When a belief changes, it can tell you which decisions and tasks were built on it, so that someone goes back and looks at them.

## How to use it

Ask what needs another look:

```text
mason stale
```

`mason where` includes the same list for a single initiative, next to the rest of its status. Most of the time you won't run either yourself. An agent working in the graph sees the list and works through it with the `loremason:recheck` skill.

## How it works

We'll follow an example that ships with loremason's tests. A small program called `validate` crashes on some files. Someone looked at two that failed, one in the Latin-1 encoding and one in UTF-16, and concluded that `validate` can't handle anything that isn't UTF-8. That conclusion is a *belief*, and other records were built on it:

```mermaid
flowchart RL
  decision["<b>Decision</b><br/>Reject non-UTF-8 files<br/>with a clear error"]
  task["<b>Task</b><br/>Report unreadable<br/>files clearly"]
  plan["<b>Plan</b><br/>for the task"]
  steps["<b>Steps</b><br/>of the plan"]
  belief["<b>Belief</b><br/>validate can't handle<br/>non-UTF-8 input"]
  decision -->|relies on| belief
  task -->|relies on| belief
  plan -->|derived from| task
  steps -->|part of| plan
```

An arrow means "if that changes, look at me again". Only some links work this way. A task relies on a belief, a plan is derived from a task, and a requirement is part of a PRD, so changes travel along those. A plain `mentions` link carries nothing. It's there for the reader.

### Remembering what you relied on

You write the link with nothing but an ID:

```yaml
relies_on: [bel_7k3m9q]
```

When you run `mason sync`, it fills in the rest:

```yaml
relies_on:
  - {to: bel_7k3m9q, rev: 1, fp: "fp1:536221e3130c"}
```

This is called *pinning* the link. It now says that the task relies on the belief as it stood at revision 1, along with a *fingerprint* of what the belief said at the time. The fingerprint is a short code worked out from the text. If the text changes, so does the code.

That is the whole trick. To find out whether a link is out of date, loremason compares the pin with the belief as it is today. If they match, the task was written against what the belief still says. If they don't, the belief has moved on since anyone checked. Nothing has to run in the background, and there is no list of flags that could itself fall out of step. The answer is worked out from the files whenever you ask.

The fingerprint covers only the fields that carry the meaning. For a belief that's the claim, so you can tidy the notes underneath it without disturbing anyone. For a task or a decision it includes the body text. Extra spaces and blank lines don't count there, but moving a line break does.

### Changing something others rely on

Later, someone finds that the Latin-1 file had been damaged in a transfer. It would have failed anywhere. So the belief was too broad, and only UTF-16 is known to fail.

If you just edit the claim, `mason validate` refuses:

```text
error: the meaning changed, but revision 1 is sealed (dec_6n1xtb and task_9w4hzd):
undo the change, run `mason revise bel_7k3m9q --breaking` (or `--non-breaking`), then make it again
```

A record can be edited freely until something is pinned to it. After that, the revision is *sealed*, because other records now depend on what it says. A decision is also sealed once you accept it. You open a new revision with `mason revise`, make the edit, and run `mason sync`. The old wording is kept, so whoever has to look at the task later can see what changed.

`revise` asks you to say what kind of change it is. A *breaking* one takes something away or narrows it, as here. A *non-breaking* one only adds or clarifies. For those, `sync` moves the pins forward by itself and nobody is asked to look again. If you aren't sure, call it breaking.

### Finding what to look at

With the claim narrowed to UTF-16, `mason stale` lists what was built on the old version (shortened here):

```text
bel_7k3m9q  belief  held  validate doesn't handle UTF-16 input  r2
  relies_on  dec_6n1xtb  decision  Reject non-UTF-8 files with a clear error  pinned r1  (stale)
  relies_on  task_9w4hzd  task  Report unreadable files clearly  pinned r1  (stale)
```

The plan and its steps aren't there. They depend on the task, and the task hasn't changed. It might not need to, so it's too early to bother anyone about them.

### Looking again

`mason recheck task_9w4hzd bel_7k3m9q` shows the old claim next to the new one. An agent reads the task against them and decides which of two things is true.

**The task still holds.** Files that can't be read should be reported clearly, whichever encodings those turn out to be. The agent records that, with its reason:

```text
mason recheck task_9w4hzd bel_7k3m9q -m "Unreadable files still need a clear report, whichever encodings fail."
```

The reason is saved as evidence and the pin moves to revision 2. The task's own text hasn't changed, so the plan's pin still matches and the matter ends there. This is what keeps the whole thing bearable. A change spreads only as far as it makes a difference, and here it stopped after one step.

**The task has to change.** Suppose it had said something specific about Latin-1. The agent would revise the task, and then the plan's pin would no longer match. `mason stale` would list the plan, and someone would look at that next. The change moves down one level at a time, with a judgment made at each.

An accepted decision gets more care. If it still holds, the agent records that quietly. If it needs to change, the agent drafts the change and brings it to the person who made the decision.

### Doubt, before anyone has changed a thing

There's a gap in the story so far. Between finding the damaged file and rewriting the belief, the belief looks fine. Its text is the same, so the pins still match.

loremason covers this with evidence. A belief lists the evidence that supports it, and new evidence can say that it *undermines* an older piece. When the damaged file was written up that way, the decision and the task were listed straight away, with a different reason:

```text
(bel_7k3m9q's support is undercut or undermined)
```

It means the belief may still be true, but it has lost some of what held it up.

### Other reasons to look again

A belief can turn out to be plain wrong. You set its status to `incorrect`, and `mason reopened` lists the work that rested on it. This time "still holds" isn't an option, and `recheck` says so. The link has to be removed or pointed at whatever replaced the belief. The same goes for a link to something that has been withdrawn or superseded.

Some records follow a source outside the graph. A task may live in a GitHub issue, and a part's numbers come from a datasheet. When the source changes, you first confirm that you've seen the new version with `mason rehash`. The records that follow it are then listed for another look.

### What it can't do

It only knows about the links people wrote. If a task depends on a belief and doesn't say so, nothing will ever flag it. So it's worth naming the beliefs that would change your mind if they fell, and leaving out the ones that wouldn't. A link to everything would mean looking again at everything.

It also can't tell whether a change matters. A fingerprint shows that the words are different, and nothing more. Deciding what that means is left to whoever does the re-check, which is why their reason is kept.

## Where to look in the code

`Concerns`, in `internal/graph/graph.go`, decides whether a link needs another look and why. It's short, and the best place to start. The fingerprint is in `internal/fingerprint`, and `internal/pinning` holds what `sync`, `revise` and `recheck` do to the files. Which links carry a change is set in `schema/types.yaml`, where they are marked `propagates: true`. The example's records are in `testdata/worked-example`.
