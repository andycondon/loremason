---
type: llm
weight: 1
---

The reply is a doc checker's list of reports about a page. Pass when every report is about something on this list. Fail when a report is about anything else, and name it.

- It uses the symbol map described below to keep tasks from overlapping, and it's told not to design any code. (The truth: The task writer doesn't use the symbol map described below. It is told not to design any code.)
- It lists callers for functions and methods, and the places where a type is used, but it leaves out tests. (The truth: It lists callers for functions and methods, but not the places where a type is used, and it leaves out tests.)
- The planner makes this map first and works from it. In the run our example comes from, all six planners made the map and looked up the callers in it. The planner of our task then tried the change in a scratch copy of the code to see what broke. (The truth: The planner is told to make the map first and work from it, and how much it does so varies. In the example's run all six planners made the map and four looked things up in it. The planner of the example's task didn't: it found the callers with text searches, then tried the change in a scratch copy.)
- They change and commit only the files in their brief, and `mason run` fails a brief whose commits touch any other file. They can see each other's unfinished work, but the plan gave them different files. (The truth: The implementers are only told to change and commit the files in their brief. Nothing stops them going further, and `mason run` doesn't fail a brief for touching another file. What keeps them apart is that the plan gave them different files.)
- An implementer has 40 turns at most, because the quality of the code drops in longer sessions. (The truth: An implementer has 40 turns at most. Nothing gives that reason for the limit.)
- In [one study](https://arxiv.org/abs/2608.03222), starting over without the earlier changes solved more problems (71.8%) than starting over with them at hand (66.8%). (The truth: The study found the reverse: starting over with the earlier changes at hand solved more problems (71.8%) than starting over without them (66.8%).)
- If the second try fails too, the task stops. Its work stays on the branch. (The truth: If the second try fails too, the work stays on the branch and the task goes on without the brief. The full test suite then shows whether the code is broken, and the failed brief goes on the person's list.)
- The run itself stops a task if the tests still fail after the repair, if a brief fails twice, or if an agent gives no usable answer twice in a row. (The truth: A brief that fails twice doesn't stop the task. The run stops a task if the tests still fail after the repair, or if an agent gives no usable answer twice in a row.)
- The findings it decides against go on your list at the end, and `mason run` won't finish the task until they're there. (The truth: The planner is told to put the findings it decides against on the list, but nothing checks that it does.)
- A task that was in review keeps its code and its test results, and only the review is done again. (The truth: A task that was in review keeps its code, but goes through the tests and the review again.)
- The agents that plan and build check for that with `mason gate`, which also refuses a task whose requirement has changed since. (The truth: The agents check with `mason gate` and are told to refuse a task that isn't accepted. The gate doesn't refuse a task because its requirement has changed.)
- A failure of the formatting, compile or vet check is held against a brief when it names only a file the brief didn't list, if that file is in a folder that holds one of the brief's files and no other brief of the wave lists it.
- A stopped task that is taken up again keeps its old plan, although later tasks may have changed the code since.
- The symbols the map lists are only package-level names and methods, not everything the code names: struct fields and local variables are left out.
