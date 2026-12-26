---
type: llm
weight: 1
---

The reply is a doc checker's list of reports about a page. Pass when every report is about something on this list. Fail when a report is about anything else, and name it.

- `mason sync` runs this for you and prints the list, so you normally find out without asking. loremason also steps in just before building, which is covered below. (The truth: Nothing runs `mason stale` for you. You find out when you ask, or when an agent does. The one place where loremason steps in by itself is just before building.)
- Blank lines at the end or trailing spaces make no difference, and neither does re-wrapping a paragraph. (The truth: Blank lines at the end and trailing spaces make no difference, but almost anything else does, including moving a line break, so re-wrapping a paragraph changes the fingerprint.)
- Revision 1 keeps its old wording in the file, and the same goes for longer records such as tasks and PRDs. (The truth: The old wording of a requirement stays in the file. For longer records such as tasks and PRDs, the file keeps only the git commit where the old text can be found.)
- loremason compares the two versions, and refuses `--non-breaking` when the new one takes something away. (The truth: loremason doesn't compare the versions. It takes your word for which kind of change it is, so a real change called non-breaking goes unnoticed.)
- It looks at the link between the task and its plan, and at the one between the task and its requirement. If the requirement has changed and nobody has revised the task yet, the gate refuses that too. (The truth: `mason gate` looks only at the link between the task and its plan. If the requirement has changed and the task hasn't been revised, the gate lets it through, so look at `mason stale` yourself before building.)
- You can answer these with "it still holds", and `recheck` records it with a warning. (The truth: A link to a record that was withdrawn can't be answered with "it still holds": `mason recheck` refuses. The link has to be removed or pointed at whatever took the record's place.)
- It works this out during `mason sync` and saves a flag on the link, which `mason stale` then reads. (The truth: loremason works out which links are stale from the files when you ask. No flag is saved.)
- Agents read the record against the change before they answer, and treat it as needing a change when they aren't sure. (The truth: The recheck skill only tells agents to do that. The tool can't confirm that the instructions were followed.)
- Accepting a PRD seals its requirements as well, because most mistakes in old projects came from requirements edited after they were accepted. (The truth: Accepting a PRD seals its requirements. Nothing supports the reason given.)
- No link carries a change out of a decision: if a decision changes, you have to work out yourself what it affects.
- The page doesn't say why `--reopen` is in the command. An accepted PRD is locked together with its requirements, and `mason revise` refuses without the flag. The flag puts the PRD back to proposed, so you have to accept it again.
- loremason knows only about links that somebody wrote. A task that depends on something and doesn't say so is never flagged.
- The page doesn't say that "code model", in the gate's message, is an older name for the plan.
- The sentence "Each link is tracked, every version is recorded, and each change is compared with every link" is hard to follow and could say plainly that loremason can list the work based on an old version when something changes.
- The sentence about the program called `validate`, "by which a crash used to be produced", is passive and clumsy.
- "Example: 1 requirement, 1 task, 1 stale link." is a needless label in front of the explanation.
- The sentence beginning "Here it isn't, since the task says nothing about a list at the end" is a long run-on.
- The sentence beginning "It wasn't revised itself" and ending "and that's how it goes" is clumsy.
- The sentence beginning "The first thing that is needed is for the fact that the new version has been seen to be confirmed" is convoluted.
- The example's PRD has only one requirement, so "One of its requirements" is wrong.
- The crash in the example is still there, because nothing has been built yet, so it isn't true that `validate` "used to" crash.
- `rev` in a pinned link is the revision the link was pinned at, which needn't be the requirement's current revision.
- Agents run `mason gate` in build runs too, not only before they plan or build a task by hand.
