# Adding datasheets and checking a power path

`sparky`, loremason's electronics program, works out whether enough voltage reaches a chip ([how](../internals/parts-and-margin-checks.md)).

**A pass doesn't mean it's safe to switch on.** Read [what a pass doesn't say](#what-a-pass-doesnt-say).

## Add a datasheet

With loremason's core plugin and Poppler's PDF tools, ask Claude:

```text
Add a part record from this datasheet: ~/Downloads/ac100.pdf
```

Claude writes a [*part record*](../reference/parts-and-boms.md) with a ratings table, like this made-up power jack's:

| Item | Value | Condition | Page | Read from |
|---|---|---|---|---|
| Contact resistance | max 30 mΩ | 25 °C | 4 | text |

Compare each number you rely on, its label (`max`) and condition with the PDF. Page means your PDF viewer's page. Start with rows marked `check`, where Claude was unsure. A second agent checks only a sample.

A request can name an initiative and role:

```text
Add this datasheet for desk-lamp, as the power jack: ~/Downloads/ac100.pdf
```

The part joins that initiative's [bill of materials](../reference/parts-and-boms.md#bills-of-materials) line "power jack" as a `candidate`. Claude makes the line if there's none, asking first on a near match. A filed part's datasheet isn't reread.

## Describe the power path

Make an empty *chain* record with `mason new chain --title "5 V rail" --part-of <initiative>`. List what the current passes through, in order:

```yaml
current: 4 A
accepts: [25 °C]
elements:
  - id: e1
    title: Adapter
    role: supply
    voltage: {value: 4.75 V, source: datasheet minimum}
    current_rating: {value: 5 A, source: label}
  - id: e2
    title: Jack
    role: series
    part: part_a1b2c3
    resistance: {value: 30 mohm, rating: Contact resistance, condition: 25 °C}
  - id: e3
    title: Buffer
    role: load
    voltage: {value: 4.5 V, source: datasheet minimum}
```

`current` is the most that ever flows.

**A part record's number** needs `rating`, the row's Item. Copy the row's condition, if any, into `condition`, and into `accepts` to say your design meets it (sparky doesn't check). Put quotes around a condition with a comma. sparky ignores Value column notes like "falls to 3 A above 70 °C".

**Any other number** needs a `source`, and must be the worst case: the lowest voltage (nearest zero on a negative rail) the supply gives or the chip works at, the highest resistance or drop. sparky doesn't check this.

## Run the check

Run `sparky margin <chain>`. The output ends (shortened):

```text
  e3  load    Buffer   4.63 V reaches it  needs 4.5 V  margin 130 mV

result: pass
```

Any margin from zero up passes; decide whether yours is enough. [Other results](../reference/margin-checks.md#what-each-result-means):

- **`short`**: too little voltage arrives or too much current flows. Change the design.
- **`not checked`**: a number is missing or can't be used. A `NOT CHECKED` line says why.
- **`pass, with 1 warning`**: check by hand what each `WARNING` line describes.

## What a pass doesn't say

**Whether the voltage is too high.** This chain passes with a 12 V adapter too, which can destroy a 5 V chip. Compare the supply's highest voltage with the chip's maximum.

**Whether the numbers are right.** sparky accepts any `source` text, and can't spot a wrong row.

**Whether every part can carry the current.** Parts without a `current_rating`, like this jack, get no warning.

**What you left out.** Cables and return wires count only if listed. sparky never adds up chains on one supply, or checks heat or brief dips.

**Whether it's still true.** Rerun the check when a number changes. If [a datasheet](staying-current.md) changes, correct the part record first.

With the sparky plugin, Claude can "review the design of <chain>". Before switching on, have someone who understands the circuit review it.
