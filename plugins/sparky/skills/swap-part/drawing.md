# Changing the drawing

For editing a `.kicad_sch` file directly, with the matched pins and both part records at hand. Read the file first, and follow how it already writes each kind of item.

## 1. The symbol

Look for a library symbol with the same pinout before you draw one. A symbol made for another part can stand in when its pins agree.

- Compare each of its pin numbers, and what the pin does, with the new part's record.
- See that every pin is drawn. A stand-in can leave one off, and KiCad's electrical check doesn't say so. If the record lists eight pins and the symbol shows seven, it isn't finished.
- The file carries its own copy of each symbol it uses, under `lib_symbols`. Add the new one there. A symbol built with `(extends ...)` has to be written out there in full.
- If the symbol comes from a library file of the project's own (`.kicad_sym`), add the new one to that file too. Otherwise KiCad's electrical check says that it isn't in the library.
- A part with several units needs each unit placed, the power unit included.

## 2. The part's fields

Set all of these on every unit. None should still describe the old part.

- **Reference and value.**
- **Part number.** `sparky` reads it from the field `MPN`. Give the record's number, or an order code that the record lists.
- **Datasheet link.** `sparky` compares it with the address in the selected part's datasheet artifact, so take it from there.
- **Footprint.** Take the package from the record. A footprint whose name matches may still not fit: compare its pad spacing with the record. When the record doesn't give the spacing, say so at the hand-over.

KiCad takes a symbol's reference from its `(instances ...)` entry, not from the `Reference` property. That entry holds the reference and the unit number of the placed unit. On every unit, make its reference agree with the property and its unit number with the symbol's own `(unit ...)`. A new symbol's entry has the same project name and path as the symbols already on that sheet: the path is the sheet's. When several parts replace one, give each new symbol its own reference, in both places.

## 3. Placing and wiring

Positions are whole steps of 1.27 mm.

Work out where each pin ends from the library symbol. With the symbol placed at (X, Y) and not rotated, a library pin at (x, y) lands at (X + x, Y - y) on the sheet. Rotation is counter-clockwise. Wires and labels have to end exactly there: close isn't joined.

For example, a symbol at (101.6, 50.8) with a pin at (-7.62, 2.54) has that pin end at (93.98, 48.26).

- Put the new part where the old one was, in the way the sheet is already laid out: its regions, its labels, its rows for repeated channels.
- Remove what only the old part used: its symbol, its copy under `lib_symbols`, and wires, labels and flags that now lead nowhere.
- A pin that the circuit lists as unconnected gets a no-connect flag.
- A rail fed only through a passive part, such as a fuse or a diode, needs a `PWR_FLAG`.
- New items get IDs of their own. Never copy another item's. The path in an `(instances ...)` entry isn't an item's ID: it stays the sheet's.

## 4. A small change

Everything the swap doesn't touch stays byte for byte, so that a person can read the difference. Edit the lines you need and don't rewrite or reformat the file.

- Don't run KiCad's `sch upgrade` on the board: it can rewrite the whole file.
- Write no report or export into the board's folder. Put them in the scratch folder. `kicad-cli` still leaves a `<board>.kicad_prl` file beside the board: remove it at the end if it wasn't there before.

Then **look at it.** Export the sheet with `kicad-cli sch export pdf` or `svg`, open the picture and look:

- text over text;
- a wire through a symbol;
- a pin that only seems joined.

A clean electrical check says nothing about values, footprint fit or supply margin, and it can miss a net that nothing drives. Check those against the records and the circuit, not against the absence of errors.
