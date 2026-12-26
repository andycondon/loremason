# Adding datasheets and checking a power path

`sparky`, loremason's electronics program, works out whether enough voltage reaches a chip. [How a power path is checked](../internals/parts-and-margin-checks.md) explains how.

**A pass doesn't mean the circuit is safe to switch on.** Read [what a pass doesn't say](#what-a-pass-doesnt-say).

## Add a datasheet

With the core loremason plugin and Poppler's PDF tools installed, ask Claude:

```text
Add a part record from this datasheet: ~/Downloads/ac100.pdf
```

Claude writes a [*part record*](../reference/parts-and-boms.md), a file with a table of the part's ratings. This row is for a made-up power jack:

| Item | Value | Condition | Page | Read from |
|---|---|---|---|---|
| Contact resistance | max 30 mΩ | 25 °C | 4 | text |

Compare every number you rely on with the PDF, and its label (`max`) and condition. Page 4 is your PDF viewer's page 4. Start with rows that say `check`, where Claude was unsure. A second agent checks only a sample.

## Describe the power path

Make an empty *chain* record with `mason new chain --title "5 V rail" --part-of <initiative>`. Then list what the current passes through, in order:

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

`current` is the most that will ever flow.

**A number from a part record** needs `rating`, the row's Item. If the row has a condition, copy it into `condition`, and into `accepts` to say your design meets it. sparky doesn't check that. Put quotes around a condition with a comma. sparky ignores notes in the Value column, like "falls to 3 A above 70 °C".

**Any other number** needs a `source`, and has to be the worst case: the lowest voltage the supply gives, the lowest the chip works at, the highest resistance or drop. sparky doesn't check this either.

## Run the check

Run `sparky margin <chain>`. The output ends with the result (shortened):

```text
  e3  load    Buffer   4.63 V reaches it  needs 4.5 V  margin 130 mV

result: pass
```

Any margin from zero up passes. Decide whether yours is enough. [Other results](../reference/margin-checks.md#what-each-result-means):

- **`short`**: too little voltage arrives or too much current flows. Change the design.
- **`not checked`**: a number is missing or can't be used. A `NOT CHECKED` line says why.
- **`pass, with 1 warning`**: a part record's number has no label. Find out if it's the worst case.

## What a pass doesn't say

**Whether the voltage is too high.** With a 12 V adapter this chain still passes, and 12 V can destroy a 5 V chip. Compare the supply's highest voltage with the chip's maximum yourself.

**Whether the numbers are right.** sparky accepts any text as a `source`, and can't tell if you cited the wrong row.

**Whether every part can carry the current.** Parts with no `current_rating`, like this jack, get no warning.

**What you left out.** Cables and the return wire count only if you list them. sparky never adds up chains on one supply, or checks heat or brief dips.

**Whether it's still true.** Run the check again when a number changes. If [a datasheet](staying-current.md) changes, correct the part record first.

With the sparky plugin, Claude can also "review the design of <chain>". Have someone who understands the circuit review it before you switch on.
