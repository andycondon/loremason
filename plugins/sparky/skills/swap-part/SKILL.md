---
name: swap-part
description: "Swap a newly selected part into a KiCad drawing and its intended circuit, and hand the result to a person for review. Use once a person has selected a part on a line of the bill of materials and wants it in the design, as in 'swap the new buffer into the board'. Pass the line and the board if you know them."
argument-hint: "[BOM line] [schematic]"
---

# Swap a part

A person has selected a part on a line of the bill of materials (BOM). You put it in the drawing and the intended circuit, and hand the result to them for review. Run this in the session, not as a fork.

The request: $ARGUMENTS

The *old part* is the one drawn now, the *new part* the selected one. Beside `<board>.kicad_sch` are `<board>.circuit.yaml`, the intended circuit, and `<board>.swap.yaml`, the list of matched pins. The drawing and these files are in a product's repository. The records are in the workspace.

## Rules

- From the selection to the hand-over, ask the person to approve nothing. The one thing you may ask is which line and board they mean.
- Never select a part, set one aside or edit the BOM line, even when another part looks better.
- Never commit, and never restore with git.
- Never run or answer the command that accepts a drawing's change: it needs a person. Name it only if `sparky --help` lists it.

## 1. Before changing anything

Settle which line and board are meant.

Check the tools. If one is missing, say what to install and stop:

- `mason`, and a `sparky` whose `sparky check --help` lists `--swap`: `go install github.com/andycondon/loremason/cmd/...@latest` (Go 1.21 or newer). If the command is then not found, run `export PATH="$(go env GOPATH)/bin:$PATH"`.
- `kicad-cli`: it comes with KiCad and has to be on the PATH.
- `git`.

Then stop, saying why, if any of these holds:

- The line has no selected part, or two.
- The selected part is already drawn.
- The parts drawn for the line aren't all one other candidate of that line. That candidate is the old part.
- The record of the old or new part doesn't say what each of its pins does. Point to `loremason:part-intake`. If that skill isn't available, say: "The loremason core plugin isn't installed. Install it with `claude plugin install loremason@loremason`."
- The intended circuit isn't committed.
- The schematic, circuit or list has uncommitted changes that this swap didn't make.
- KiCad has the board open (look for `~*.lck` files beside the project).

Then settle which voltage chains step 2 will rewrite. `mason show <old part>` lists the records that use it. Of the chains in the line's initiative with an element whose `part` is the old one, take only those about this board and line. An element names a part, not a line, so judge by its title and the chain's path:

- A chain about another use stays as it is.
- Where another chain already covers the path with the new part, use that one and leave the old one.
- Rewrite every other chain about this use.

If you can't tell which use a chain is about, stop and say why. Stop too if a chain to rewrite is untracked, or has uncommitted changes that this swap didn't make.

Ask git about the board's files in the product's repository, and about the chains in the workspace's: a finished swap overwrites a chain, and only a commit keeps the earlier one.

Now copy the board's files (every sheet, the circuit, the list, and the project's files and libraries), and each chain to rewrite, to a new scratch folder. Note which files don't exist yet. Run KiCad's electrical check on the old drawing and keep its report there:

```bash
kicad-cli sch erc --exit-code-violations --severity-all --output <scratch>/erc-before.rpt <schematic>
```

**From here on, any stop goes to [step 5](#5-or-put-it-back).**

## 2. Voltage, then pins

### Voltage

Before editing the first chain, run `mason sync --dry-run`. A sync also refreshes any other record with an unsynced edit: copy each one the dry run names to the scratch folder. Leave those edits alone, and don't stop over them.

Update each chain to rewrite:

- Edit the chain's file directly. It needs `mason revise` first only when a record pins it, which `mason sync` reports.
- Change only the elements that stand for the swapped part, and cite the new part's rows in them.
- Wherever the title, an element's title or the body describes the old part as being in the path, describe the new one. History and comparisons may still name the old part.
- Remove from `accepts` a condition that only the old part's rows used, and keep one that another element still cites. Add to it only what the records show the design meets.

Then run `mason sync` and `mason validate`.

Go on only when `sparky margin <chain>` passes on each chain you revised or used instead.

### Pins

Write the matched pins in `<board>.swap.yaml`, each new pin against the old pin it replaces:

```yaml
old_part: part_a1b2c3
pins:
  U3.Y: U1.2Y    # new pin: old pin
  U4.Y: U1.2Y    # one old pin may be replaced by several new ones
```

Here `old_part` is the old part's record ID, and a pin is `<reference>.<pin>`, both as the intended circuit writes them.

- Match by what the records say a pin does, not by its number or by its name alone. An enable that is active at the other level is another function.
- Channels that are alike aren't a doubt: take them in order, keeping each channel's pins together.
- A new pin that matches no old one, or could match two that differ, stops the swap.

## 3. Change and check

Change the drawing as [drawing.md](drawing.md) says. A symbol library of the project's own may need the new symbol too.

In the intended circuit, change only the swapped part, its replacements (on the same line) and the connections the list calls for. When one part is replaced by one, it keeps its reference.

Then run both checks, `sparky` from the workspace:

```bash
sparky check --swap <schematic>
kicad-cli sch erc --exit-code-violations --severity-all --output <scratch>/erc-after.rpt <schematic>
```

Without `--exit-code-violations`, KiCad's check exits 0 even with violations. It also exits 5 when only old violations are left, so go by the two reports, not the exit code. Compare them by the kind and cause of each violation, not by the reference it names. A footprint library that KiCad couldn't find before, and can't find now, is the same violation on the new part.

If either check finds a fault of the swap, make at most three rounds of fixing and checking, within what the swap may change. Correct the list only when the records show it wrong, never to get a pass. A fault outside the swap stops it, as does one that is left after the third round.

The swap is finished when `sparky check --swap` says so and exits 0, and KiCad reports no violation of a new kind or cause.

## 4. Hand over

Export the new drawing to a file outside the repository, such as:

```bash
kicad-cli sch export pdf --output <scratch>/<board>.pdf <schematic>
```

Tell the person:

- The matched pins, and what each does.
- The connected old pins that nothing replaces.
- Where the drawing is, as a file to open.
- Every warning, from `sparky` and from KiCad.
- The commit the circuit was compared with.
- Each voltage chain you changed, any text citing it that no longer fits, and each chain left alone because it's about another use.
- The other records that `mason sync` refreshed.
- A quantity on the BOM line that no longer fits.
- What no check covers: signal levels, speed, too high a voltage, how the footprint fits, and whether each new chip has its own bypass capacitor.

Say that the swap **awaits their review**, not that it is approved, and that nothing is committed. Say too that once the circuit is committed, `sparky check --swap` has no earlier one to compare with, and its answer no longer counts.

## 5. Or put it back

On any stop after step 1:

1. Restore every file from the copies, the records `mason sync` refreshed included.
2. Remove the files the swap added, and `<board>.kicad_prl` if `kicad-cli` made it.
3. Run `mason validate`.

Then say why it stopped, and that everything is as it was. If something couldn't be restored, say which file, and where its copy is.
