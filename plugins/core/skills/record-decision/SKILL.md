---
name: record-decision
description: Record a decision from the conversation as proposed, with who stated or proposed it, the choice, why, and the options with their costs. Use when the user states or settles on a choice, asks to record, log or propose a decision, or another skill hands you a decision to write.
---

# Record a decision

Run this in the main session: it needs the conversation. It writes one decision with status `proposed`. Only the person who decides accepts it.

1. Find the initiative. Run `mason session`.
   - If it prints an initiative and the user named none, or named that one, use it and say which one.
   - If it prints an initiative and the user named another slug, run `mason where <slug>` and pass `--part-of <slug>` in step 6.
   - If it printed nothing or failed, and the user gave a slug, run `mason session <slug>`. If that fails because no session is named, run `mason where <slug>` and pass `--part-of <slug>` in step 6.
   - If `mason session <slug>` or `mason where <slug>` fails because no record has that slug, tell the user no initiative has the slug `<slug>`, and stop: write nothing.
   - If the user gave none and `mason session` printed nothing or failed, ask the user which initiative the decision belongs to, and write nothing until they answer. Then go on as for a slug they gave.
2. Take from the conversation, without inventing any of it:
   - who stated or proposed the decision, and the date;
   - the person's own words, when they stated it, quoted exactly;
   - the choice, in one line for the title, and in full for the body;
   - why;
   - the question it answers, if any, and the options weighed, each with its cost and the other options it overlaps, if any.

   For any option whose cost the conversation didn't give, ask the user for it, or propose one and mark it as yours in the body (step 7). This holds for every decision, with a question or without.
3. If the decision answers a question, find it: by its ID, or by `mason find <words>` when the user gave a name. If no single record matches (no record has that ID, or `mason find` lists none or several), tell the user the question they named isn't found, naming what they gave and any matches, and stop: write nothing. Run `mason show <question>`. If the question has options, the decision's options are the question's, each with its cost, and the chosen one is the one the decision chooses: `mason show <question>` lists the option IDs, and the decision chooses `<question>/<option id>`.
   - If the chosen option isn't one of the question's options, stop and tell the user. Ask them either to add the option to the question first (their change, not yours) and run this again, or to have the decision written with `--answers` only and no `--chooses`, the new option listed in the body with the question's. Write nothing until they say which.
4. If the conversation named no option but the chosen one, propose the alternatives you would list, each with its cost, and the chosen one's own cost. Show them to the user and write nothing until they agree to the options, or change them.
5. Check for conflicts before writing. Run `mason show <initiative ID>` (`mason where` prints the ID) and read each decision listed under its links in, with `mason show <decision>`, that is `accepted`, `leaning` or `proposed`. In step 3's output, its links in list the decisions that already answer the question.
   - **An accepted decision** that the new one contradicts, or that already answers its question: name it, its title, and how the two conflict. Ask whether the new one supersedes it, amends it, or is dropped. Write the new one only when the user says supersedes or amends, and link it that way in step 6. If they drop it, stop: write nothing.
     - When the accepted one already answers the question, supersedes is the path that changes the answer: the new one takes `--answers`, `--chooses` and `--supersedes`. Amends leaves the old one answering it: the new one takes `--amends` and leaves out `--answers` and `--chooses`, or two accepted decisions would answer the question once the person accepts it.
   - **A proposed or leaning decision** that the new one contradicts, or that already answers its question: name it, its title, and how the two conflict, before writing. Link the new one as superseding it only when the user says it does. Otherwise write the new one without the link.
   - If the user names a decision to supersede or amend, find it first: by its ID, or by `mason find <words>` when they gave a name, then `mason show <decision>`. If no single record matches (no record has that ID, or `mason find` lists none or several), tell the user the decision they named isn't found, naming what they gave and any matches, and stop: write nothing.
   - Never change the other decision or the question. Changing a decision's status is the person's, with `mason status`.
6. Run `mason new decision --title "<the choice, in one line>"`, adding `--answers <question>` when it answers a question, and `--chooses <question>/<option id>` when the question lists the chosen option, unless step 5 says to leave them out, `--supersedes <decision>` or `--amends <decision>` only as the user said in step 5, and `--mentions <record>` for each record the decision refers to. It files the decision under the session's initiative, so leave out `--part-of` unless step 1 said to pass it. Never pass `--decided-by`, and never set `decided_by` or `status` by hand: the decision stays `proposed`.
7. Write the body, in this order, and nothing else:

   ```markdown
   Stated by <person> on <date>: "<their words>".

   ## Choice

   <the choice, in full>

   ## Why

   <why>

   ## Options

   - **<the chosen option> (chosen).** Cost: <its cost>. Overlaps: <the options it overlaps, and how>.
   - **<another option>.** Cost: <its cost>.
   ```

   When the person didn't state it, the first line is `Proposed by <who> on <date>, from <where it came up>.`, with no quote. Every option has its cost, the chosen one included. A cost you proposed, not the conversation, ends with `(proposed by <you>)`. Add `Overlaps:` only to an option that overlaps another. When the decision answers a question with options, list each of the question's options, by its title.
8. Run `mason sync`, then `mason validate`. Fix what it reports about the record you just wrote. Report any other error without editing those records.
9. Report the new decision's ID and title, and show the user the options it records, each with its cost, the chosen one marked. Say it is `proposed`: they accept it with `mason status accepted <id>`, or change it. When it supersedes a decision, say they mark that one `superseded` with `mason status` when they accept the new one.

## Rules

- Write only `proposed`. Never accept, lean, reject or supersede a decision, and never set `decided_by`. Only the person who decides does that.
- Don't change any record but the decision you write.
- Write only with `mason` and your own file edits. No scripts, heredocs or `sed` on record files.
