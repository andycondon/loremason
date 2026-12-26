---
runs: 3
model: sonnet
max_turns: 12
timeout_seconds: 1800
allowed_tools: [Read, Glob, Grep, Bash, Agent]
---

Start the agent `foreman:doc-checker` once, on the model sonnet, in the foreground, with the brief below word for word. Then give its reply word for word and nothing else. Check nothing yourself.

The last commit of this repository changed the code, and that change made the claims in `docs/how-it-works/build-runs.claims.yaml` doubtful. Judge each of those claims against the code, and look for anything else on the page `docs/how-it-works/build-runs.md` that the change made wrong or left out. Correct nothing and change no file. End with a numbered list of your reports. For each, give the sentence of the page that is wrong, or what the page is missing, then what is true, and where that is shown.
