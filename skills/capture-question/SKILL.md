---
name: capture-question
description: Record open questions in the graph. Use when the user raises a question to settle later, or asks to capture, log or track questions for an initiative.
---

# Capture questions

1. Find out which initiative the questions belong to, from the conversation or by asking, and take its slug.
2. For each question, in the order the user gave them, run `mason new question --title "<short title>" --part-of <initiative>`. One command per question. When a question is about an existing record, add `--questions <id>` with that record's ID (`mason find` looks it up; unlike `--part-of`, a slug won't do).
3. Edit each file: set `question` to the full question. Fill `options` only when the user gave them, as a list of `id` (a short lowercase ID such as `a`, `b`) and `title`. If they gave none, leave `options` empty. Don't propose options of your own unless asked.
4. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records.
5. Report each new question's ID, in the order given.

## Rules

- Never answer or drop a question. Only the person who decides does that.
- Write only with `mason` and your own file edits. No scripts, heredocs or `sed` on record files.
