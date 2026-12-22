---
name: recheck
description: Re-check a record whose link target changed, ending in a drop, a retarget, a quiet "still holds", or a revision. Use when `mason stale` or `mason where` lists a link needing a re-check.
---

# Re-check a stale link

Re-check one step at a time, starting at the record directly built on what changed.

1. Read the change: `mason recheck <record> <target>`. The record is the one holding the link; the target is the one that changed (`mason stale` groups its lines under the target). It prints what the target's claim was when the record pinned it and what it is now, and writes nothing. Read the record against it.
2. **Target closed or fallen** (superseded, rejected, withdrawn): the link can't still hold. Drop it, or point it at the replacement with a bare ID, then run `mason sync`.
3. **Still holds:** run `mason recheck <record> <target> -m "<why>"`. The reason says why the record is unaffected by the change. It is written as evidence and every link from the record to the target is re-pinned to it. The record gets no new revision. Run `mason sync` afterwards to record the new evidence's fingerprint.
4. **Needs to change:** run `mason revise <record> --breaking` or `--non-breaking`, edit the record, then run `mason sync`. The record's own link to the target is still pinned at the old revision, so close it with `mason recheck <record> <target> -m "revised in rN against the change"` (naming the record's new revision) and run `mason sync` again. Whatever is built on the record is now stale, so re-check that next, one step down.

## Rules

- An accepted PRD is locked, with its requirements: `mason revise` on either refuses without `--reopen`, which puts the PRD back to proposed. Pass it only when the person asked for that change; otherwise say what needs changing, and leave it to them.
- If the record is an accepted decision, never write a drop, retarget or revision. Draft it and show it to the person who decided. A "still holds" on it stays quiet: write it with step 3.
- If you are unsure whether it still holds, treat it as needing to change.
- Never re-bare a stale pin to clear it. `mason sync` would re-pin it with no evidence.
