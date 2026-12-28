# How a power path is checked

loremason keeps the numbers from a datasheet in a *part record*, a markdown file. sparky, its electronics program, uses them to work out how much voltage is left at the end of a power path. To use it, read [Adding datasheets and checking a power path](../guide/parts-and-margin-checks.md).

## How it works

In our made-up example, an adapter feeds a buffer, a chip that needs at least 4.5 V. The current goes through a jack, the socket the adapter plugs into, and then a cable. Both resist the current, so some voltage is lost on the way.

### From a PDF to a part record

Claude is told to file the PDF, then start one *agent*, the coordinator, for each part to be read. It runs three more agents in turn, and a command to write the record. Parts from different sheets run together. Yellow is for agents, blue for a command and orange for a person.

```mermaid
flowchart TD
  pdf[("PDF")]
  extract["<b>Extract</b><br/>reads the PDF"]:::agent
  mark["<b>Coordinator</b><br/>records the sheet's<br/>decimal marker"]:::agent
  complete["<b>Complete</b><br/>reads the PDF again<br/>for what was missed"]:::agent
  write["<b>mason write-part</b><br/>writes from the file,<br/>not the PDF"]:::mason
  part[("Part record")]
  validate["<b>mason validate</b><br/>checks the form,<br/>not the numbers"]:::mason
  spot["<b>Spot check</b><br/>compares a sample<br/>with the PDF"]:::agent
  settle["<b>Coordinator</b><br/>settles it from<br/>the PDF page,<br/>or holds it"]:::agent
  user["<b>The user</b><br/>is asked about each<br/>held number"]:::person
  pdf --> extract --> mark -->|"extraction file<br/>of values"| complete --> write --> part
  pdf --> complete
  part --> validate
  part --> spot
  pdf --> spot
  spot -->|"what differs"| settle
  settle -->|"if held"| user
  part -->|"if held"| user
  classDef agent fill:#ffe9bf,stroke:#b37400,color:#111
  classDef mason fill:#cfe3ff,stroke:#2f6db5,color:#111
  classDef person fill:#ffd8a8,stroke:#e8590c,color:#1a1a1a
```

`mason write-part` never takes a value from the PDF, and for a new part it uses only the extraction file. When a filed part is read again, it also keeps the old record's datasheet links, the title's words and a lifecycle the file doesn't give. Rows that are certainly the same keep their old names, but take the new values. A rating in the title that it can't be sure of keeps its old value, and is listed.

The second reader gets the first one's file, to add what isn't there. The spot check isn't given the readers' notes, so that it reads the page for itself. For the agents these are instructions: they could open any file.

The spot check is told to look at every value the readers were unsure of, and at least eight others. The rest get no independent check. When a part is read again, the coordinator is told to compare the new record with the old one first, so that what it puts back can be sampled.

The coordinator is told to record the sheet's *decimal marker*, a point or a comma, on the PDF's own record. A number that can still be read two ways is *held*, as in `1,250? V (unsettled)`. A check that cites it can't pass until it's settled.

This is the jack's row in the record:

| Item               | Value     | Condition | Page | Read from |
| ------------------ | --------- | --------- | ---- | --------- |
| Contact resistance | max 30 mΩ | 25 °C     | 4    | text      |

30 mΩ is 30 thousandths of an ohm, the unit of resistance. `max` is the label the datasheet gives the number. Sheets often print a typical value beside the maximum, and the jack you buy may be worse than typical. A number with no label is written as `unlabelled`.

`Page` counts from the start of the PDF, as a viewer does. `Read from` is `text`, `image` for a picture of the page, or `check` if the agent was unsure.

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

`rating` and `condition` name a row in the part record, and sparky looks it up. A number can have a `source` instead, which is any text.

```mermaid
flowchart TD
  start(["Does the number name a row or a source?"])
  row(["Is there a row with that item, condition and number?"])
  accepts(["Does the chain accept the condition, if there is one?<br/>Does the design meet it?"]):::person
  label(["Does the row give it as the worst case?"])
  source["Used as it is.<br/>Is it true, and the worst case?"]:::person
  used["Used.<br/>Is it the right row, and read correctly?"]:::person
  warn["Used, with a warning.<br/>Is it the worst case?"]:::person
  no["Not checked"]
  start -->|source| source
  start -->|row| row
  row -->|yes| accepts
  accepts -->|yes| label
  label -->|yes| used
  label -->|"unlabelled, or its<br/>sign leaves doubt"| warn
  row -->|no| no
  accepts -->|no| no
  label -->|"typical, or the wrong<br/>end by label or size"| no
  classDef person fill:#ffd8a8,stroke:#e8590c,color:#1a1a1a
```

The worst case is the maximum for a resistance, a voltage drop or a current rating, and the minimum for a voltage. Both go by size, the distance from zero: in `min -5.5 V, max -4.5 V`, the minimum is -4.5 V, whatever the labels say. A lone `max -4.5 V` [leaves doubt](../reference/margin-checks.md#which-label-each-number-needs) about which end it is, and `min -5 A, max 5 A` about which end is the limit.

The number needs the row's sign, unit and prefix: `0.03 ohm` doesn't match `30 mΩ`, and `0.3 V` doesn't match `min -0.3 V`.

The chain accepts a condition by listing it under `accepts`. sparky ignores notes beside the number, such as "falls to 3 A above 70 °C".

### What is calculated

The voltage lost in a resistance is the resistance times the current. At 4 A, the jack loses 0.03 × 4 = 0.12 V.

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

The cable's loss is given in volts, so at 6 A sparky still takes off 0.11 V, though a real cable would lose more.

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

Each chain is checked alone, except for a load's [`total`](../reference/margin-checks.md), what its part needs across a positive and a negative supply. sparky adds what reaches it on both supplies' chains, by size. If the other chain doesn't pass, its own totals aside, the total is `not checked`. Two chains of 3 A can both pass on one 5 A adapter. Heat, and short dips or spikes, aren't considered.

### When the datasheet changes

If a new PDF replaces the old one, `mason validate` warns. Once someone confirms the change, `mason stale` lists the part record, [as for any outside source](staying-current.md#which-links-carry-a-change).

It never lists the chain, and `mason validate` doesn't run the margin check. `sparky margin` reads only the records, so it still passes until the part record is corrected. Then the chain's 30 no longer matches the row, and the jack is `not checked`.

## Where to look in the code

Start with `Check` in `packs/sparky/margin/check.go`. `quantity.go` beside it reads numbers and labels, and `cmd/sparky/margin.go` prints the report. For a datasheet, Claude's own steps are in `plugins/core/skills/part-intake/SKILL.md`, and the coordinator's in `plugins/core/agents/part-coordinator.md`, beside its agents. `cmd/mason/writepart.go` writes the record, through `internal/extraction` for a new part and `internal/reread` for a filed one, and `cmd/mason/filespotcheck.go` files the spot check, through `internal/spotcheck`.
