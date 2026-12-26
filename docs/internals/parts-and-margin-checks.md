# How a power path is checked

loremason keeps the numbers from a datasheet in a *part record*, a markdown file. sparky, its electronics program, uses them to work out how much voltage is left at the end of a power path. To use it, read [Adding datasheets and checking a power path](../guide/parts-and-margin-checks.md).

## How it works

Our example is a made-up circuit. An adapter feeds a buffer, a small chip that needs at least 4.5 V. The current goes through a jack, the socket the adapter plugs into, and then a cable. Both resist the current, so some voltage is lost on the way.

### From a PDF to a part record

Claude is told to file the PDF in the workspace, then run three *agents*, one after the other. Yellow is for agents and blue for a command.

```mermaid
flowchart TD
  pdf[("PDF")]
  extract["<b>Extract</b><br/>reads the PDF"]:::agent
  write["<b>Write</b><br/>isn't given the PDF"]:::agent
  part[("Part record")]
  validate["<b>mason validate</b><br/>checks the form,<br/>not the numbers"]:::mason
  spot["<b>Spot check</b><br/>compares a sample<br/>with the PDF"]:::agent
  claude["<b>Claude</b><br/>settles it from<br/>the PDF page"]:::agent
  pdf --> extract -->|"temporary file<br/>of values"| write --> part
  part --> validate
  part --> spot
  pdf --> spot
  spot -->|"what differs"| claude
  classDef agent fill:#ffe9bf,stroke:#b37400,color:#111
  classDef mason fill:#cfe3ff,stroke:#2f6db5,color:#111
```

The writer isn't given the PDF, so that the record holds only what was extracted. The spot check isn't given the first agent's notes, so that it reads the page for itself. These are instructions: both agents have tools that could open any file.

The spot check is told to look at every value the first agent was unsure of, and at least eight others. No agent reads the rest again.

This is the jack's row in the record:

| Item | Value | Condition | Page | Read from |
|---|---|---|---|---|
| Contact resistance | max 30 mΩ | 25 °C | 4 | text |

30 mΩ is 30 thousandths of an ohm, the unit of resistance. `max` is the label the datasheet gives the number. Sheets often print a typical value beside the maximum, and the jack you buy may be worse than typical. A number with no label is written as `unlabelled`.

`Page` counts from the start of the PDF, as a viewer does. The number printed on the page often differs. `Read from` is `text`, `image` for a picture of the page, or `check` if the agent was unsure.

No program compares the row with the PDF. We emptied `Page` and changed `text` to `check`, and `mason validate` and `sparky margin` both accepted it.

### How a number gets into the check

A *chain* record lists what the current passes through, in order. This is the jack's entry:

```yaml
- id: e2
  title: Jack
  role: series
  part: part_a1b2c3
  resistance: {value: 30 mohm, rating: Contact resistance, condition: 25 °C}
```

`rating` and `condition` name a row in the part record, and sparky looks it up. A number can have a `source` instead, which is any text. Orange marks what is left to a person.

```mermaid
flowchart TD
  start(["Does the number name a row or a source?"])
  row(["Is there a row with that item, condition and number?"])
  accepts(["Does the chain accept the condition, if there is one?<br/>Does the design meet it?"]):::person
  label(["Is it labelled as the worst case?"])
  source["Used as it is.<br/>Is it true, and the worst case?"]:::person
  used["Used.<br/>Is it the right row, and read correctly?"]:::person
  warn["Used, with a warning.<br/>Is it the worst case?"]:::person
  no["Not checked"]
  start -->|source| source
  start -->|row| row
  row -->|yes| accepts
  accepts -->|yes| label
  label -->|yes| used
  label -->|unlabelled| warn
  row -->|no| no
  accepts -->|no| no
  label -->|"typical, or<br/>the wrong end"| no
  classDef person fill:#ffd8a8,stroke:#e8590c,color:#1a1a1a
```

The worst case is the maximum for a resistance, a voltage drop or a current rating, and the minimum for a voltage. The number has to be written as in the row, in the same unit and size: `0.03 ohm` doesn't match `30 mΩ`.

The chain accepts a condition by listing it under `accepts`. Whether the design meets it is for a person to judge.

sparky can't tell whether the row is the right one, and it ignores notes beside the number, such as "falls to 3 A above 70 °C". It also ignores a minus sign in the row. A chip's absolute maximum ratings might say `min -0.3 V`. We cited that as the buffer's lowest voltage, written `0.3 V`, and the check passed.

### What is calculated

The voltage lost in a resistance is the resistance times the current. At 4 A, the jack loses 0.03 × 4 = 0.12 V. sparky takes each loss from the voltage before it.

```mermaid
flowchart LR
  supply["<b>Adapter</b><br/>gives 4.75 V"]
  jack["<b>Jack</b><br/>loses 0.12 V"]
  cable["<b>Cable</b><br/>loses 0.11 V"]
  load["<b>Buffer</b><br/>needs 4.5 V"]
  margin(["Margin<br/>0.02 V"])
  supply -->|"4.75 V"| jack -->|"4.63 V"| cable -->|"4.52 V"| load --> margin
```

What is left over is the *margin*. Zero or more passes.

The chain gives the cable's loss in volts, so sparky doesn't work it out from the current. At 6 A it still takes off 0.11 V, though a real cable would lose more.

sparky also compares the chain's current with each current rating it's given. At 6 A, the result is (shortened):

```text
  e1  supply  Adapter  4.75 V  current 6 A of 5 A
      SHORT: 6 A runs through it, above its 5 A rating
  e2  series  Jack     drop 180 mV  leaves 4.57 V  current 6 A
  …
result: short at e1 (Adapter), e4 (Buffer)
```

The jack's line has no `of`, because the chain gives it no rating. sparky doesn't warn about that.

If the row said that the jack's number was typical, sparky wouldn't use it. The voltage after the jack would be unknown, so the buffer would be `not checked` too. When a number just isn't in the row, sparky still uses it to work out the rest, but the result can't be a pass.

### What is never calculated

sparky compares the buffer only with its lowest voltage. With a 12 V adapter, 11.77 V reaches it and the check passes. That would destroy many 5 V chips.

Each chain is checked alone. Two chains of 3 A can both pass on one 5 A adapter. Heat, and short dips or spikes, aren't considered at all.

### When the datasheet changes

If a new PDF replaces the old one, `mason validate` warns. Once someone confirms the change, `mason stale` lists the part record, [as for any outside source](staying-current.md#which-links-carry-a-change).

It never lists the chain, and `mason validate` doesn't run the margin check. `sparky margin` reads only the records, so it still passes until the part record is corrected. Then the chain's 30 no longer matches the row, and the jack is `not checked`.

## Where to look in the code

Start with `Check` in `packs/sparky/margin/check.go`. `quantity.go` beside it reads numbers and labels, and `cmd/sparky/margin.go` prints the report. The steps for a datasheet are in `plugins/core/skills/part-intake/SKILL.md`, and its agents in `plugins/core/agents/`. The example is adapted from `cmd/sparky/margin_test.go`.
