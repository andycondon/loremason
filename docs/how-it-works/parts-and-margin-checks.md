# Parts and margin checks

## What it is

The numbers that decide whether a circuit works are spread over datasheets, the documents in which manufacturers describe their parts. A PDF can tell you a number, but it doesn't know which of your designs relies on it or whether the design still fits.

loremason copies those numbers into a *part record*, a markdown file that says which page a number came from. sparky, its electronics pack, uses them to follow the power through a design and work out whether enough voltage arrives at the far end. It also compares the current with any limits you give it.

A pass means the arithmetic works out for the numbers it was given. It doesn't mean the circuit works or is safe.

## How to use it

Give Claude the datasheet. The `loremason:part-intake` skill does the work, and needs the PDF tools from Poppler:

```text
Add a part record from this datasheet: ~/Downloads/ac100.pdf
```

Then describe the power path in a *chain* record. `mason new chain --title "5 V rail" --part-of <initiative>` makes an empty one for an initiative, the piece of work it belongs to. No skill fills it in, so write it yourself or ask Claude to. Then check it:

```text
sparky margin <chain ID>
```

The command exits with 0 only on a pass, so a script can use it. `mason validate` doesn't run this check.

## How it works

Our example is adapted from sparky's own tests. A wall adapter feeds a buffer, a small chip that needs at least 4.5 volts. The current goes through a jack, the socket the adapter plugs into, and then a cable. Metal contacts and wires resist current, so some voltage is lost on the way. We want to know if 4.5 volts are left at the end.

The jack is an Acme AC100, and the number we need from its datasheet is its contact resistance. The part is made up, so no agent read a datasheet for this example, and the next section describes what the agents are told to do. The output from `sparky` and `mason` is real.

### From a datasheet to a part record

Claude first looks for the part and the PDF among the records, so the same sheet isn't filed twice. If it's new, Claude copies the PDF into the workspace and makes an artifact record for it. `mason rehash` stores the file's *checksum* there, a code calculated from its contents, so a later change to the file will show.

Then three agent runs share the work:

1. **Extract.** An agent reads the PDF and writes the values to a temporary file.
2. **Write.** A second run of the same agent turns that file into the part record. It isn't given the datasheet and is told never to open it.
3. **Spot check.** A different agent, on a stronger model, compares some of the record with the PDF.

The split between the first two means the record should hold only what the extraction found, with nothing added while writing. Leaving the reading to agents also keeps a long PDF out of your own conversation. The third agent is given only the PDF and the record, not the first agent's notes, so that it reads the page for itself. These limits are instructions. The writer has the tools to open the PDF, and no program stops it.

For our jack, the result is this row in the record's Ratings table:

```text
| Item               | Value     | Condition | Page | Read from |
| ------------------ | --------- | --------- | ---- | --------- |
| Contact resistance | max 30 mΩ |           | 1    | text      |
```

30 mΩ is 30 thousandths of an ohm, the unit of resistance (sparky also reads `mohm`). `max` is the label the datasheet gives the number. It matters because sheets often print a typical value beside the maximum, and the jack you buy may be worse than typical. If the sheet gives no label, the agent writes `unlabelled` and is told not to guess.

A *condition* is what the sheet says must hold for the value, such as a temperature. `Read from` says how the agent got it: `text` for clean text from the PDF, `image` for a picture of the page, and `check` if it's still unsure.

### How far to trust a value

The page number lets anyone open page 1 and compare. The checksum shows whether it's still the same file.

The spot check looks at all the values marked `check` and at least eight others. If it reports one as wrong, Claude looks at the page and corrects the record where the spot check is right. The report is saved as evidence, and the record's Extraction section says how many values were checked. The others haven't had a second reader.

No program compares a value with the PDF. We blanked the page number in our row and changed `text` to `check`. `mason validate` reported nothing, and `sparky margin` still passed. So before you rely on a number that matters, open the page.

### Describing the power path

A chain lists the *elements* the current passes through, in order. This is ours, without the header lines that don't matter here:

```yaml
title: 5 V rail
current: 4 A
elements:
  - {id: e1, title: Wall adapter, role: supply, voltage: {value: 4.75 V, source: bench measurement}, current_rating: {value: 5 A, source: label}}
  - {id: e2, title: Jack, role: series, part: part_a1b2c3, resistance: {value: 30 mohm, rating: Contact resistance}}
  - {id: e3, title: Cable, role: series, drop: {value: 0.11 V, source: 16 AWG}}
  - {id: e4, title: Buffer, role: load, voltage: {value: 4.5 V, source: datasheet}}
```

`current` is the most current that will flow, and sparky uses that one number for the whole chain. A chain is a single path, so a branch needs a chain of its own. sparky doesn't add chains together. Two branches of 3 amps can both pass on a 5 amp adapter that can't supply both, so where they share a part, work out the total yourself.

The role tells sparky what it needs. A `supply` needs the voltage it gives, and a `load` the lowest voltage it can work with. A `series` element, one the current passes through on the way, needs a resistance or the voltage it loses, called its *drop*. A supply or series element can also have a current rating, the most current it can carry.

The values come from two kinds of places. The jack's says `rating`, so sparky looks up that row in the part record. It checks that the same number is there, written in the same unit: `0.03 ohm` doesn't match `30 mΩ`. The label also has to be the worst case for its use. That's the maximum for a resistance, drop or current rating, and the minimum for a voltage. If the row has a condition, the chain must name it and list it under `accepts`. That's you saying the design meets the condition, and sparky takes your word for it.

The other values say `source`, and those are somebody's word. sparky insists that there is a source, prints it, and uses the number. We changed the cable's source to "somebody said so" and it still passed. Even "datasheet", as the buffer has here, is only text. To have the number compared with a record, make a part record for the buffer and cite its row.

### What it calculates

```text
$ sparky margin chain_c1c1c1
chain_c1c1c1  chain  -  5 V rail
current  4 A

  e1  supply  Wall adapter  4.75 V  stated: bench measurement  current 4 A of 5 A
  e2  series  Jack          drop 120 mV (30 mohm × 4 A; Contact resistance, part_a1b2c3)  leaves 4.63 V  current 4 A
  e3  series  Cable         drop 110 mV (stated: 16 AWG)  leaves 4.52 V  current 4 A
  e4  load    Buffer        4.52 V reaches it  needs 4.5 V (stated: datasheet)  margin 20 mV  current 4 A

result: pass
```

The voltage lost in a resistance is the resistance times the current, so the jack loses 0.03 × 4 = 0.12 volts. sparky subtracts the drops one after another. 4.52 volts reach the buffer, which leaves a *margin* of 0.02 volts, or 20 mV. Any margin that isn't below zero passes, so it's up to you to decide whether 20 mV is enough.

It also compares the current with the ratings it was given. The adapter's line says `4 A of 5 A`. The jack's has no `of`, because the chain gives no current rating for it. sparky doesn't point that out.

### When it doesn't pass

If the design draws 6 amps instead, two things go wrong (shortened):

```text
  e1  supply  Wall adapter  4.75 V  stated: bench measurement  current 6 A of 5 A
      SHORT: 6 A runs through it, above its 5 A rating
  …
  e4  load    Buffer        4.46 V reaches it  needs 4.5 V (stated: datasheet)  margin -40 mV  current 6 A
      SHORT: 4.46 V reaches it, below its 4.5 V minimum, short by 40 mV

result: short at e1 (Wall adapter), e4 (Buffer)
```

The third result is `not checked`, for when a value is missing or can't be used. Suppose the jack's row said `typ 30 mΩ, max 50 mΩ`. The chain's 30 is then only the typical value, and sparky won't use it:

```text
  e2  series  Jack          drop ? (30 mohm × 4 A; Contact resistance, part_a1b2c3)  leaves ?  current 4 A
      NOT CHECKED: `resistance` of e2 (Jack) is 30 mohm, which part_a1b2c3 labels typical in `Contact resistance`; the chain needs its maximum: …
  …
result: not checked: e2 (Jack), e4 (Buffer)
```

The buffer is listed too, because the voltage reaching it is now unknown. You can still use a typical value by stating it with a `source` that says why.

If the record says `unlabelled`, sparky uses the number and prints a warning. The result can then be `pass, with 1 warning`, which still exits with 0, so read the lines above it.

### When the datasheet changes

Say Acme publishes a new version, and the contact resistance is now at most 60 mΩ. Nothing watches the manufacturer's site, so somebody has to notice and put the new PDF in place of the old one. After that, `mason validate` warns (shortened):

```text
datasheets/acme-ac100.pdf has changed since its checksum was recorded …; re-read part_a1b2c3, then run mason rehash art_aaaaaa -m "<why>"
```

`mason rehash` records the new checksum, and from then on `mason stale` lists the part until it's been re-checked. [How it notices something is out of date](staying-current.md) explains those two stages. Claude is told to have the sheet read again and the record revised before it closes the re-check.

All this time, `sparky margin` still says `pass`. It reads only the records, and doesn't look at the PDF or at whether the part needs a re-check. Once the record says 60, the chain's 30 no longer matches it:

```text
      NOT CHECKED: part_a1b2c3's value for `Contact resistance` is `max 60 mΩ`, which doesn't hold 30 mohm
```

With 60 in the chain as well, 4.4 volts reach the buffer, and the result is `short at e4 (Buffer)`. By these numbers, the design no longer works with that jack.

You only find that out by running the check again. A changed part doesn't put the chain in `mason stale`. `mason show part_a1b2c3` lists the chains that use the part, so you know which to run.

### What it can't tell you

sparky doesn't check for too much voltage. It compares the load only with its minimum. We changed the adapter to 12 volts, and the check passed with a margin of 7.27 V. Many chips made for 5 volts would be destroyed by that. Compare the highest voltage the supply can give with the load's maximum yourself.

It knows only what's in the chain. A connector, a circuit board trace or the wire back to the supply counts only if you list it. Heat, power, short spikes and dips, and other branches on the same supply aren't calculated at all.

It can't tell whether the numbers describe your design either. One measurement of an adapter isn't the lowest voltage it can ever give. And a drop is used as written, whatever the current: at 6 amps, our cable was still down for 0.11 volts, although a real one would lose more.

For a second look at the sources, `sparky:review-design` has an agent go through the chain and name values with no source, or typical values used where a limit matters. That is another agent's reading, not proof. Someone who understands the circuit still has to review the design, and measure the real thing under load.

## Where to look in the code

The instructions for intake are in `plugins/core/skills/part-intake/SKILL.md`, and the agents are `part-intake.md` and `part-spot-check.md` in `plugins/core/agents/`. They belong to the core, so they work without sparky's plugin. The form of a part record is under `part` in `schema/types.yaml`.

For the check, start with `Check` in `packs/sparky/margin/check.go`. `quantity.go` beside it reads numbers, units and labels, and `cmd/sparky/margin.go` prints the report. The chain's fields are in `packs/sparky/schema/chain.json`, and the example comes from `cmd/sparky/margin_test.go`.
