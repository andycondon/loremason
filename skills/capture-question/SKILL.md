---
name: capture-question
description: Record open questions in the graph. Use when the user raises a question to settle later, or asks to capture, log or track questions for an initiative.
---

# Capture questions

1. Run `mason session`. If it prints an initiative, use it and say which one. Leave out `--part-of`, since `mason new` fills it in. If it prints nothing, ask the user which initiative the questions belong to, take its slug, and run `mason session <slug>`. If the user says a question belongs to another initiative, pass that initiative's slug as `--part-of` on that question. That doesn't change the session's initiative. If `mason session` fails (no session is named, or `LOREMASON_INITIATIVE` names nothing), ask the user which initiative it is and pass `--part-of <slug>` instead.
2. For each question, in the order the user gave them, run `mason new question --title "<short title>"`. One command per question. When a question is about an existing record, add `--questions <id>` with that record's ID (`mason find` looks it up; a slug won't do here).
3. Edit each file: set `question` to the full question. Fill `options` only when the user gave them, as a list of `id` (a short lowercase ID such as `a`, `b`) and `title`. If they gave none, leave `options` empty. Don't propose options of your own unless asked.
4. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records.
5. Report each new question's ID, in the order given.

## Rules

- Never answer or drop a question. Only the person who decides does that.
- Write only with `mason` and your own file edits. No scripts, heredocs or `sed` on record files.
