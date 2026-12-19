---
name: review-design
description: Review an electrical design record (a chain, a part's use, a margin) against its intent, through the core plugin's `loremason:reviewer` agent with sparky's checklist (every value cites its source; the worst case is used where a limit matters). Use when a design record is written or changed, before anything is built from it. Pass the record's ID and what it is meant to show.
argument-hint: "<record id> [what the design is meant to show]"
---

# Review a design

This is sparky's lens on the core's `loremason:reviewer` agent: the reviewer reviews any work against its intent, and this skill adds the checks sparky knows about electrical design.

1. **Check that the core plugin is installed.** If `loremason:reviewer` isn't among the agents you can start, say: "The loremason core plugin isn't installed, so there's no reviewer to run. Install it with `claude plugin install loremason@loremason`." Then stop: start no agent, report no review and write no record.
2. **Start the `loremason:reviewer` agent** with this brief, and nothing about why the author made their choices:
   - **Intent:** what the design is meant to show, from $ARGUMENTS or the record's own body, read with `mason show <record>`.
   - **What to read:** the record, and the part records and evidence it links to.
   - **Checklist**, word for word:
     1. Every value cites its source: a part record's page, a measurement, or a record that derives it. Name each value that cites none.
     2. Where a limit matters, the worst case is used, not the typical: the minimum or maximum the source gives over the conditions the design meets. Name each typical value used against a limit.
3. **Pass the reviewer's report back unchanged.** Don't fix anything it finds, and write no record.
