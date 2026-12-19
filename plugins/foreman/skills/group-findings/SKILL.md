---
name: group-findings
description: "Propose how an initiative's findings that no task covers yet group into tasks, and draft each group the person picks as a proposed task that covers its findings, through `foreman:draft-task`. Use when the user wants an initiative's findings, or a review's findings, turned into tasks, or asks which findings still have no task. Pass the initiative slug, and any findings the person named."
argument-hint: "[initiative slug] [finding IDs]"
---

# Group findings into tasks

Run this in the main session: the person picks the groups. It proposes groups of findings, writes nothing until the person picks, and drafts each picked group as one `proposed` task. Only the person accepts a task.

A finding is taken up only when a task in force links to it with `covers`. A task that is `rejected`, `deprecated` or `superseded` covers nothing (the task type's `closed` statuses in loremason's `schema/types.yaml`; if those change, change this skill), and a task that only `mentions` a finding doesn't cover it.

## 1. Find the initiative

Run `mason session`.

- If it prints an initiative and the user named none, or named that one, use it and say which one.
- If the user named another slug, use that one.
- If it printed nothing or failed and the user gave no slug, ask the user which initiative, and write nothing until they answer.

Run `mason where <slug>` to get the initiative's ID. If no record has that slug, tell the user, and stop: write nothing.

## 2. Gather the initiative's findings

An initiative's findings are those written in its own sessions, those its record, decisions or tasks mention, those any of its tasks cover (closed or not), and any the person named. Run this, with the initiative's ID for `<ini>`; each line is a finding and how it was reached:

```bash
ini=<ini>
section() { mason show "$1" | awk -v s="$2" '{l[NR] = $0} END {
  for (i = NR; i > 0; i--) {
    if (l[i] ~ /^  [^ ]/) continue
    if (l[i] ~ /^links (in|out):$/ && l[i-1] == "") { if (l[i] == "links " s ":") from = i; i--; continue }
    break
  }
  if (from) for (j = from + 1; j <= NR && l[j] ~ /^  [^ ]/; j++) print l[j]
}'; }
{
  section "$ini" out | awk '$1 == "mentions" && $3 == "finding" {print $2, "mentioned by the initiative"}'
  section "$ini" in | awk '$1 == "part_of" && ($3 == "activity" || $3 == "decision" || $3 == "task") {print $2, $3}' |
    while read -r id type; do
      if [ "$type" = activity ]; then
        section "$id" in | awk -v r="$id" '$1 == "generated_by" && $3 == "finding" {print $2, "written in " r}'
      else
        section "$id" out | awk -v r="$id" '($1 == "mentions" || $1 == "covers") && $3 == "finding" {print $2, $1 " by " r}'
      fi
    done
} | sort -u
```

`section` reads only the link lists at the end of `mason show`'s output, so a record body that quotes `mason show` output isn't read as links. If `mason show` on a finding the script printed says no record has that ID, or that it isn't a finding, tell the user and leave it out.

Add each finding the person named. Check it with `mason show <finding>`: if no record has that ID, or it isn't a finding, tell the user and leave it out.

If there are no findings, say the initiative has no findings, and stop: write nothing.

## 3. Leave out the covered ones

For each finding, run `mason show <finding>`. Under its links in, a `covers` line from a task whose status is not `rejected`, `deprecated` or `superseded` means it is covered: leave it out, and note the task. A `covers` line from a closed task, or a `mentions` line from any task, doesn't count.

If every finding is covered, say there are no findings without a task, list each with the task that covers it, and stop: write nothing.

## 4. Propose groups

Read each uncovered finding's text (`mason show <finding>`). Propose groups, each a would-be task with one outcome:

- a title, as the task's would-be title;
- the findings it takes up fully, each by ID and title, and any it only mentions (takes up in part), marked as such;
- why they belong together.

A finding that fits no group is listed as fitting no group, not forced into one.

A group covers each finding it takes up fully. A finding whose work splits across groups, or that a group takes up only in part, is listed under that group as one it only mentions: the task links it with `mentions`, not `covers`, so it stays uncovered and is offered again on the next run. Never mark it covered by a task that does only part of its work.

Show the person:

- the groups;
- the findings that fit no group;
- the findings left out because a task covers them, each with that task's ID and title.

Write nothing yet.

## 5. Let the person pick

The person picks groups, drops them, merges two, splits one, moves a finding from one group to another, or asks for a task for a finding that fit no group. Apply what they say, show the groups as they now stand, and draft only once they confirm which to draft. Keep the person's own words about each group: they go into its brief.

If they pick none, write nothing, say the findings are still uncovered, and stop. A finding in a group they didn't pick is offered again on the next run.

## 6. Draft each picked group

Before drafting the first group, run `mason sync --dry-run`. The drafter and step 7 run a workspace-wide `mason sync`, which also applies whatever it lists here: fingerprints refreshed on records edited earlier, links re-pinned. If it lists any change, show the person the list and ask whether to go on, in which case the report names those records as changed by sync, not by this run, or to stop so they deal with them first. If they stop, write nothing.

Before drafting, note for each finding of the group the tasks that already cover it (step 3), so a new one can be told apart.

Draft the groups one at a time, each through the `foreman:draft-task` skill. Its brief holds:

- the person's own words about the group, not a summary;
- each finding of the group: its ID, title and full text, as `mason show` prints it, not a summary;
- the line "The task covers these findings: pass `--covers <finding>` for each of <IDs>.", naming only the findings the group takes up fully;
- for findings the group only mentions, the line "The task takes up only part of these findings: pass `--mentions <finding>` for each of <IDs>, not `--covers`.";
- the initiative slug, and any other records the person named to link.

Then, for that group:

- **The drafter says the scope isn't cohesive.** No task is written for it. Show the person the outcomes it named and the split it proposed. Go on to the next group.
- **The drafter reports a task.** Run `mason show <task>`, and check that it is `proposed` and that its links out hold a `covers` line for each finding the group takes up fully, and none for a finding it only mentions. Tell the person about any finding it doesn't cover.
- **The drafter fails, or reports no task.** Run `mason show <finding>` for the group's findings, and look under links in for a `covers` line from a task that wasn't there before. If there is one, name its ID: it is half-written, and it covers the group's findings until the person finishes it or rejects it with `mason status rejected <task>`. If there is none, say no task was created for the group. Go on to the next group.

## 7. The drafter's reports

For each task written, show the person the drafter's report: its open questions, the notes and warnings it passed on, the checklist items that raised a concern, and the decisions and findings it proposes.

Create a proposed decision or finding only when the person agrees: a decision with `loremason:record-decision`, which writes it as `proposed`; a finding with `loremason:record-finding`. Link each from its task by adding the new record's ID to the task's `mentions`.

Once they are created, or the person declined them, run `mason sync`, then `mason validate`. Fix what it reports about the tasks this run wrote; report anything else.

## 8. Report

Say plainly:

- the tasks written, each with its ID, title and the findings it covers, all `proposed`: the person accepts each with `mason status accepted <task>`, or changes it;
- the groups that weren't drafted: not picked, not cohesive (with the drafter's split), or failed (with the half-written task's ID, or that none was created);
- the findings that fit no group, and those a task only mentions, which stay uncovered;
- the records `mason sync` changed that this run didn't write, from the dry run before drafting;
- the findings left out because a task covers them, each with that task.

## Rules

- Never accept anything. Every task this run writes stays `proposed`, and so does every decision.
- Change no record this run didn't write, beyond what `loremason:record-decision` and `loremason:record-finding` write, and what `mason sync` applies to changes made before the run, which the person agreed to in step 6 and the report names. Never add `covers` to a task that already existed.
- Write only through `foreman:draft-task`, the record skills and `mason`, plus the `mentions` you add to the tasks this run wrote. No scripts, heredocs or `sed` on record files: the script in step 2 only reads.
