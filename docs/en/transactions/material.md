# Material master and labels: MM01, MM02, MM03, ZLABEL

[Deutsch](../../transactions/material.md) · **English**

**As of:** 2026-12-26, version 0.7.0. General operation: [TRANSACTIONS.md](../TRANSACTIONS.md).

| Code | Purpose |
|---|---|
| MM01 | Create material |
| MM02 | Change, block, unblock material |
| MM03 | Display material |
| ZLABEL | Print barcode labels |

## Create material (MM01)

1. Start MM01.
2. Enter a material number or leave it empty. If empty, the system assigns the next free number from 1000001.
3. Fill in the description and other fields.
4. Save (Ctrl+S). The message names the number; an empty screen is then ready for the next material.

The Enter key checks the entries but saves nothing.

The symbol next to “Barcode” reads the code with the camera, see [SMARTPHONE.md](../SMARTPHONE.md).

After saving, “Print label” prints the label for the new material.

Scanning is even shorter: if a code is unknown, [`ZSCAN`](logistics.md#look-up-and-create-products) opens the screen for creating it with the barcode
already filled in.

[`ZIMPORT`](../IMPORT.md) imports many materials at once.

## Change material (MM02)

1. Start MM02 and enter the material number (value help F4), then Enter.
   Alternatively enter part of the number or description in the search field, press Enter and double-click the row
   in the result list. “Search” without a search term lists all materials.
   If both number and search are filled in, Enter opens the number.
2. Change fields. The material number is fixed.
3. Save (Ctrl+S). The screen stays open with the new state.
4. Back (F3) returns to the initial screen and releases the material for others. The application asks before discarding
   unsaved entries.

“Block” and “Unblock” take effect immediately, without saving. They save only the block indicator; other open
entries stay on the screen and must be saved.

## Display material (MM03)

Initial screen and search as in MM02. All fields are read-only. It also shows who created the material and last changed
it, and when.

## Fields

| Field | Required | Rules |
|---|---|---|
| Material number | no | at most 18 characters: A-Z, 0-9 and `- _ . /`; lower case is converted; unique per client |
| Description | yes | at most 80 characters |
| Material type | yes | raw material, semi-finished product, finished product, trading goods, service (default: raw material) |
| Material group | no | at most 20 characters, free text |
| Barcode | no | code on the goods or packaging, at most 80 characters without umlauts; unique per client and not the number of another material. A 12-digit UPC code is stored as EAN-13 with a leading 0 |
| Base unit of measure | yes | selection list (default: piece) |
| Price | no | 0 or greater, at most 2 decimal places; empty results in 0. Applies if no price list matches |
| Currency | yes | EUR, USD, CHF, GBP (default: EUR) |
| Net weight | no | 0 or greater, at most 3 decimal places; empty results in 0 |
| Weight unit | yes | kilogram or gram (default: kilogram) |
| Note | no | several lines, at most 4000 characters |
| Block indicator | – | only MM02 and MM03; in MM02 through “Block”/“Unblock” |
| Created/changed on, by | – | only MM03; time zone of the server |

Numbers: `1234,5`, `1234.5` or `1.234,50`. A single point without a comma counts as the decimal separator.

## Messages

| Message | Meaning |
|---|---|
| Material … was created / changed / blocked / unblocked | saved |
| No changes were made | nothing written |
| The other changes have not been saved yet | block indicator saved, other entries still open |
| Material … already exists | choose another number or leave the field empty |
| Barcode … already belongs to another material | find the other material by searching for the barcode |
| Barcode … of material … is also the number of material … | use another barcode or number; otherwise scanning could not tell which one is meant |
| Material … does not exist | check the number or search |
| … is currently being edited by another user | try again later; MM03 is still possible |
| Material … has been changed in the meantime | nothing saved; go back, reopen and repeat the change |
| Material … is used in bills of material, open production orders or price lists … | as a component or in a price list, remove it there first. Its own bill of material cannot be deleted: create a new material in that case |
| There are more than 100 results | narrow the search |

## Print labels (ZLABEL)

Stickers for your own products. When scanned, they lead back to the material. The picture shows the German interface.

![Create and print labels, with the finished label below](../../images/etiketten.png)

1. Start ZLABEL, or choose “Print label” in `MM01`, `MM03` or when looking up a product in `ZSCAN`.
2. Scan materials or type their numbers, and enter the count per material. 0 removes a row.
3. Under “Label”, choose the size of the roll in the printer.
4. “Create labels”, then “Print”. On a phone and in older browsers, download the PDF file and print from there.
5. In the print dialog, choose the label printer, **the same label size** and **100 %** (“Actual size”). “Fit to page” shrinks the bars, and not
   every scanner can read them any more.

| DYMO number | Size | Suitable for |
|---|---|---|
| 11354 | 57 × 32 mm | default, most products |
| 99012 | 89 × 36 mm | long descriptions and codes |
| 99010 | 89 × 28 mm | shelves |
| 11352 | 54 × 25 mm | small products |
| 11355 | 51 × 19 mm | very small products, short codes |
| 99015 | 70 × 54 mm | crates |
| 99014 | 101 × 54 mm | boxes |

- The label shows the description, the bars, the code as text and the material number.
- If the material has a barcode, that one is printed: 13 or 8 digits with a correct check digit as EAN, everything else as Code 128. Without a
  barcode, the material number is printed as Code 128. Every scan in TALVIX finds both.
- If a code does not fit the size in a readable way, TALVIX rejects it and asks for a larger label.
- Each label is one page of the PDF file. Other printers work too if they can print one of these sizes. TALVIX does not talk to a driver or program
  from DYMO directly.
- At most 500 labels at a time. Print and scan one first as a test.

## Permissions

Each action code needs the permission `transaction` / `MM01`, `MM02`, `MM03` or `ZLABEL` / `execute`. “Print label” only appears with the
permission for `ZLABEL`. It is checked at every
dialog step. MM02 includes blocking and unblocking.

Creating, changing, blocking and unblocking are in the audit log, from the first change with the old and new state.

## Limits

- Materials cannot be deleted, only blocked. Blocked materials are missing from the value help of
  documents and are rejected by the common material check. MM02 and MM03 still show them.
- Result list and value help show at most 100 entries.
- Stock is in `MMBE` ([logistics.md](logistics.md)). After the first goods movement, the base unit of measure and a switch
  to or from “Service” are locked, and also while the material is in a bill of material, an open production order or a
  price list: quantities and prices there apply per base unit of measure.
- No conversion of units, no check of the material group against a list.
- The change history cannot be viewed in MM03, only creation and last change.
