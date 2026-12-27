# Margin checks

`sparky margin <chain>` works out the voltage and current along one power path and compares them with the limits you give it. [Adding datasheets and checking a power path](../guide/parts-and-margin-checks.md) says how to use it, and [How a power path is checked](../internals/parts-and-margin-checks.md) how it works.

**A `pass` doesn't mean the circuit is safe.** Read [what isn't checked](#what-isnt-checked).

## The fields of a chain

A *chain* is a record of one path in series, from a supply to a load. A branch needs a chain of its own. `mason new chain` makes one.

| Field | Holds |
|---|---|
| `current` | The current at full load, such as `4 A`. The check uses it for every element. |
| `accepts` | The conditions the design meets, each written as in the part's row: `[25 °C]`. |
| `elements` | What the current passes through, in order. |

Each element has an `id`, a `title`, a `role` and the numbers its role takes. A number the role doesn't take makes the element `not checked`.

| `role` | Place | Must have | May have |
|---|---|---|---|
| `supply` | first, and only there | `voltage`: the lowest it gives | `current_rating` |
| `series` | between | `resistance` or `drop`, not both | `current_rating` |
| `load` | last; others may come earlier | `voltage`: the lowest it works at, or `total`, or both | `other_rail`, which a `total` needs |

Lowest means nearest zero: for a chip that works from -4.5 V to -5.5 V, it's -4.5 V.

`part` links to a part record. It's needed to cite one, and for a `total`.

### A total across two rails

A `total` is the least a part needs between a positive and a negative rail. Make a chain for each rail. In both, the part's load has the same `part` and `total`, and an `other_rail` with the other chain's ID. The voltages that reach the two loads are added by size.

Otherwise the total is `not checked`. So is one whose supplies have the same sign, or whose other chain doesn't pass, totals aside. A total is also refused from a cell that gives it as `±`, or that has a second minimum or an unread number that may be one.

A load with only a `total` gets a warning, because nothing checks its own rail's limit.

### The fields of a number

Each number is a map, such as `{value: 30 mohm, rating: Contact resistance, condition: 25 °C}`. It needs exactly one of `rating` and `source`.

| Key | Holds |
|---|---|
| `value` | The number and its unit |
| `rating` | The Item of a row in the Ratings table of the element's `part` |
| `condition` | That row's Condition. Leave it out only when the row has none. |
| `source` | Any text saying where the number comes from. Nothing checks that it's right. |

## How to write a number in a chain

Write digits, then a unit: `V`, `A`, `ohm` or `Ω`. The unit may have the prefix `m`, `u`, `µ` or `k`. Capitals matter: `mV` is read, but not `MV` or `4.75 v`. Neither are `.5 A`, `1,000 ohm` and `5 volts`.

A `resistance`, a `total` and the chain's `current` can't be below zero. Other numbers can, and are compared by size, but a load's `voltage` needs the supply's sign. Zero is refused, except for a `resistance` or a `drop`.

## How a part's cell is read

sparky reads every number in a Value cell that has a unit and is written like `5` or `4.5`, those in notes included. Units can be symbols or words, such as `V`, `volts`, `amps` and `Ohms`. AC and DC aren't told apart: `12 VAC` and `12 Vdc` are both 12 V. The prefixes include `m`, `u`, `µ`, `k` and `M`, and words such as `milli`. A chain can't write `M`, so it can't cite megohms.

Other forms, such as `1,5 V`, `1e3 ohm`, `1 000 ohm` and `.5 V`, aren't read. Nor is a number marked unsettled with a `?`, such as `1.250? V`. Citing one is `not checked`, and the message says what to do.

A number needs its own unit, except in a range, so `min 4.5, max 5.5 V` gives only 5.5 V. So does `4.5 ~ 5.5 V`, because a range is written with `to`, a dash, `..`, `...` or `…`, and a `~` can also mean "about".

A number per unit of length, area, temperature or time, or per amp, volt, watt, ohm, hertz or rpm, can't be cited. For one such as `max 13 mΩ/m`, work out the value and give it a `source`.

One case is missed: a slash before any amount but 1 of an amp, volt, watt, ohm, hertz or rpm. `max 5 mV/10 A` is read as a plain 5 mV maximum, with no warning, while `max 5 mV per 10 A` can't be cited.

**A number per anything else is read as a plain value, with no warning.** `max 20 mA per pin` and `max 20 mA/pin` are both 20 mA maximum. If pins or channels share the current, work out their combined limit and give it a `source`.

## How a label is read

A *label* says which value the datasheet gives: `min`, `typ`, `nom` or `max`, or the whole word, in any case. In a part record, write it before each number: `min 4.5 V, max 5.5 V`.

Other forms are read too. The first rule that fits decides:

| Rule | Cell | Read as |
|---|---|---|
| 1. A word just before the number | `max 30 mohm`, `Max.: 30 mohm`, `(max) 30 mohm` | maximum |
| 2. A sign just before the number | `< 5 A`, `≤ 5 A` | maximum |
| | `> 4.5 V`, `≥ 4.5 V` | minimum |
| 3. A word just after the unit | `30 mohm max`, `30 mohm [max]` | maximum |
| 4. The two ends of a range | `4.5 to 5.5 V`, `4.5 V - 5.5 V` | 4.5 minimum, 5.5 maximum |
| 5. Anything else | `30 mohm`, `unlabelled 30 mohm`, `max of 30 mohm` | no label |

In a range, a label belongs only to the end it touches, and the other end gets none. A range from below zero to above it, such as `-5 V to 5 V`, gets no labels.

### A word between two numbers

A word with only spaces around it could belong to either number. It goes to the second, unless the second has its own word after it or starts a range. A word after a comma or semicolon always goes to the second.

| Cell | Read as |
|---|---|
| `4.5 V max 5.5 V` | 4.5 no label, 5.5 maximum |
| `4.5 V min 5 V typ 5.5 V max` | 4.5 minimum, 5 typical, 5.5 maximum |
| `4.5 V min 5 V typ 5.5 V` | 4.5 no label, 5 minimum, 5.5 typical |

The last row is misread: its last number has no word.

## Which label each number needs

A cited number has to be the worst case. A `voltage` or `total` needs `min`. A `resistance`, `drop` or `current_rating` needs `max`.

A number with the label it needs is used, even if it has another label too. One with no label is used, with a warning. One with only other labels is refused, and the element is `not checked`.

Numbers below zero have exceptions. When a cell gives both ends of a negative rating, size decides, whatever the labels say. In `min -5.5 V, max -4.5 V`, the minimum is -4.5 V, and -5.5 V is refused as a `voltage`. A negative `voltage` whose cell gives only one end is used, with a warning. So is a `drop` or `current_rating` that is either limit of a cell like `min -2 A, max 3 A`.

To use a typical value on purpose, give it a `source` that says why.

## What a citation must match

- **The table.** The part has a `## Ratings` section, and its first table has the columns Item, Value and Condition.
- **The Item and the Condition.** They match the row's text, capitals included. Only extra spaces are ignored.
- **The condition is accepted.** It's listed in the chain's `accepts`.
- **The number.** The cell holds the same number, sign, unit and prefix. `30 mohm` matches `30 mΩ`, but `0.03 ohm` doesn't, nor does `0.3 V` match `min -0.3 V`. A `±` number matches either sign.

## What each result means

| Result | Meaning |
|---|---|
| `pass` | Every element passed, and the chain is in order |
| `pass, with 1 warning` | The same, but a `WARNING` line says what to check by hand, such as a number with no label, a load with only a `total`, or warnings in the other rail's chain |
| `short at …` | A load gets less than its `voltage` or `total`, a drop is bigger than the voltage reaching it, or the current is above a `current_rating` |
| `not checked` | Something is missing, unreadable, refused, unmatched or out of order |

A pass, with or without warnings, exits 0, and anything else doesn't. Zero margin passes. `short` wins over `not checked`, and the line then names the elements of both kinds.

**Read the lines above the result too.** An element that is short, and also has something missing or unreadable, counts as `not checked`. So the result can be `not checked` with a `SHORT` line above it.

When a supply's voltage, a resistance or a drop is missing, unreadable or refused, every voltage after it is unknown. When it only doesn't match its row, the check still calculates with it, but the result isn't a pass.

If the chain's file has errors, there is no result. Errors in a part's file don't stop it, so run `mason validate` too.

## What isn't checked

- **Too much voltage.** Nothing compares a load with its maximum.
- **A missing `current_rating`.** There's no warning.
- **Whether `current` is the full load.** Set too low, it makes a pass worthless.
- **Whether a `source` is true,** or its number the worst case.
- **Whether the row is the right one,** agrees with the datasheet, or has a note that limits it.
- **Whether the design meets a condition** in `accepts`.
- **The current behind a `drop`.** It isn't scaled, so a drop measured below the chain's current is too small.
- **What isn't in the chain,** such as a cable, the return wire or another chain on the same supply.
- **Heat, short dips or spikes,** and whether the part is obsolete.
- **Later changes.** `mason stale` doesn't list a chain when its part changes. Run the check again.
