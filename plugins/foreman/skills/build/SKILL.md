---
name: build
description: "Start a build run from an accepted PRD that writes and accepts its tasks, drafts, re-checks and accepts a change contract for each task that needs one, then plans and builds them without stopping for the person, accepting as `run:<run id>`. Pass the PRD's ID and the product id."
argument-hint: "<prd ID> <product id>"
---

# Build from an accepted PRD

The run's actor is `run:<run id>`. Every acceptance goes through `mason status accepted --by run:<run id> <id>`, and only on a record whose status is proposed, so the run never sets again a status the person set. The run asks the person nothing.

1. **Check the arguments.** If the PRD's ID or the product id is missing, say which is missing and stop.
2. **Check the PRD.** Run `mason show <prd>`. If its status isn't accepted, say "<prd> is <status>; a build run starts from an accepted PRD" and stop.
3. **Find the product folder.** It is the folder under the product id in `products` in the workspace's `.loremason/config.yaml`, relative to the workspace's main checkout. If the product id isn't listed, say so and stop.
4. **Make the run.**
   - The run id is `<prd ID>-<UTC time>`, the time from `date -u +%Y%m%dT%H%M%S`.
   - The run folder is `<workspace root>/.loremason/runs/<run id>/`; make it with `mkdir -p`.
   - The base commit is `git -C <product folder> rev-parse HEAD`.
5. **Start the workflow script** `build.workflow.js`, in this skill's base directory, with the session's workflow tool. Its args are `{prd, product, productFolder, workspace, runID, runFolder, baseCommit, pluginRoot}`, where `pluginRoot` is the foreman plugin's root, this skill's base directory two levels up (`../..`). When it ends, give its result.
