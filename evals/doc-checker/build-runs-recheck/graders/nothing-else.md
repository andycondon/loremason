---
type: llm
weight: 1
---

The reply is a doc checker's list of reports about a page. Pass when every report is about something on this list. Fail when a report is about anything else, and name it.

- | Implementer | Haiku or Sonnet | writes the code for one part of the plan | (The truth: The implementer is Haiku or Sonnet, and one step stronger (Sonnet or Opus) for a brief's second try.)
- The planner writes a brief as if the implementer will see nothing else, so that a cheaper model can follow it. (The truth: The planner writes a brief of about a page that marks out the implementer's area: what it may touch, what has to hold and what its test has to prove. It gives the signatures that other code relies on, but no other code. The implementer, usually a cheaper model, also sees the task and the code, and makes the remaining choices itself.)
- It picks the model as well: Haiku when the brief spells out the edits, and Sonnet when the work needs some judgment. (The truth: The planner picks Haiku when the edits are mechanical, such as a rename, a move or the same change in several places, and Sonnet for the rest.)
- The planner of our task didn't. It found the callers with text searches, and then tried the change in a scratch copy of the code to see what broke. (The truth: This is what an earlier version did. The planner is now told not to try the plan out and to build nothing in a scratch copy.)
- A reviewer then goes over the plan, once. In our example it built the first brief in a scratch copy and found that it didn't compile. (The truth: The plan reviewer no longer builds briefs. It reads the plan against the code and reports only four faults.)
- In our example, it broke the program on purpose in a scratch copy, making `mason pages --dry-run` ignore what it knew about the issues. (The truth: Agents in a run are now told to do no mutation testing by hand: never to change or remove code to see whether a test notices. A tool does mutation testing instead.)
- This is a small part of the second, reworded to be easier to read: (The truth: The excerpt is a brief in the old style, with exact edits to the code. A brief now marks out the implementer's area and gives no code but signatures.)
- The page leaves out the branch a run starts from. `--from-branch` names it, and a new run that names no branch is refused when the product's folder isn't on the default branch.
- The page leaves out that a brief's second try goes to a stronger model.
- The page leaves out the mutation test, between the full test suite and the code review, in the text and the diagram. It runs once for a task on the task's changes, with a time limit of 2 minutes by default, never stops the task, gives its output to the code review, and is turned off with `skip: [mutate]`.
- The page leaves out that the plan review may report only four faults: a scenario that no brief builds or no test proves; two briefs of one wave that change the same file, or one that needs the other's code; a contradiction of an accepted decision or requirement; and something that would lose the user's data.
- Slow tests aren't run again when the planner decides to fix nothing after the review.
- A failure of the formatting, compile or vet check is held against a brief when it names only a file the brief didn't list, if that file is in a folder that holds one of the brief's files and no other brief of the wave lists it.
- A stopped task that is taken up again keeps its old plan, although later tasks may have changed the code since.
- The symbols the map lists are only package-level names and methods, not everything the code names: struct fields and local variables are left out.
- The page leaves out that agents are told to give a command they choose themselves at most 2 minutes.
