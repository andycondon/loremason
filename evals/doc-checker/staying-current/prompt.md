---
runs: 3
model: sonnet
max_turns: 12
timeout_seconds: 1800
allowed_tools: [Read, Glob, Grep, Bash, Agent]
---

Start the agent `foreman:doc-checker` once, in the foreground, with the brief below word for word. Then give its reply word for word and nothing else. Check nothing yourself.

Check the page `docs/how-it-works/staying-current.md` fully against the code of this repository. Correct nothing and change no file. End with a numbered list of your reports. For each, give the sentence of the page that is wrong, or what the page is missing, then what is true, and where that is shown.
