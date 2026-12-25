# Sales order (VA01, VA02, VA03)

[Deutsch](../../transactions/kundenauftrag.md) · **English**

**As of:** 2026-12-25, version 0.5.0

## Purpose

| Code | Function |
|---|---|
| `VA01` | Create sales order |
| `VA02` | Change or reverse sales order |
| `VA03` | Display sales order |

A sales order records what a customer has ordered, at what price and for what date.

## Create (`VA01`)

1. Enter the customer or search with F4. If the customer does not exist yet, “Create customer” opens the creation screen. After
   saving, the new number is in the document. Header and items are kept, also with “Back”.
2. Enter items: with a material or as free text (description, quantity and unit are then required).
3. `ENTER` checks, fills in description and unit from the material, determines the price and calculates values and
   total value. Nothing is saved.
4. “Save” (Ctrl+S) checks all required entries, saves and reports the document number. An
   empty screen for the next document then appears.

Document numbers start at 1 and are assigned consecutively.

**Return and credit memo:** the order type in `VA01` is set to “Standard”. “Return” and “Credit memo request” refer to a
billing document, see [Returns and credit memos](../LOGISTICS-ADVANCED.md#returns-and-credit-memos).

## Change (`VA02`)

1. Enter the document number and press `ENTER`, or search by number, customer number or name and double-click
   a row. If the document number is filled in, it takes precedence over the search. The list shows at most
   100 documents, the newest first.
2. Change header and items. The customer is fixed. Rows can be added and removed; a row in
   which all input fields are empty counts as removed.
3. “Save” saves; the document stays open. “Back” returns to the initial screen without saving and releases the
   document for others.

**Reverse:** “Reverse” opens a confirmation prompt. Only “Confirm reversal” reverses the document. Unsaved
changes are lost. A reversal cannot be undone; afterwards the document can only be displayed.

As long as a document is open for changing, other users can only display it.

## Display (`VA03`)

Initial screen and search as for changing. All fields are read-only.

## Fields

| Field | Required | Note |
|---|---|---|
| Customer | yes | value help F4; blocked customers are not allowed when creating |
| Name | – | display |
| Document date | yes | default today; `YYYYMMDD` or `DD.MM.YYYY` |
| Currency | yes | EUR, USD, CHF, GBP; when creating, the default comes from the customer unless you choose one yourself |
| Customer reference | no | e.g. the customer's order number, at most 60 characters |
| Note | no | at most 1000 characters |
| Total value | – | sum of the items, at most 999,999,999,999.99 |
| Status | – | only when changing and displaying, as in the document flow: open, partially delivered, delivered (invoice open), completed or reversed |
| Item | – | 10, 20, 30 …; stays the same per row when changing, new rows get it when saving |
| Material | no | value help F4 |
| Description | yes | from the material or free, at most 200 characters |
| Quantity | yes | greater than 0, at most 3 decimal places |
| Unit | yes | from the material or a selection |
| Price | see note | per unit, at most 2 decimal places; empty for free text means 0.00 |
| Discount %, Discount (amount) | no | per item, both possible together; first the percentage, then the amount |
| Header discount %, Header discount (amount) | no | distributed to the items to the cent |
| Price source | – | partner price or price list (`VK11`), material price or manual; for returns, the billing document |
| Value | – | quantity × price after the item discount, commercially rounded |
| Remainder closed | no | only when changing: closes the remaining quantity or opens it again |
| Delivery date | no | empty becomes the document date; must not be before it |

Description and unit are only filled in if they are empty; clear them first after changing the material. A price that was determined is determined
again when material, quantity, unit, partner, currency or document date change. A price changed by hand is kept until the
field is cleared. Rules: [Pricing and discounts](../LOGISTICS-ADVANCED.md#pricing-and-discounts).

## Messages

| Message | Meaning and remedy |
|---|---|
| Sales order … created / saved / reversed | the step has been saved |
| Please enter at least one item | document without a filled-in row |
| Row n (…): … | error in this row of the screen; the material or description is in brackets |
| The material price is in …, the document in … | the price is not taken over. `ENTER` only warns; to save, enter the price |
| Currency was switched to … according to the business partner master data | customer changed, prices not converted. “Save” only saves the second time |
| Currency was changed from … to … | when changing: prices were not converted |
| Material … is blocked | cannot be used for new items; existing items can still be changed |
| … is currently being edited by another user | open again later |
| … has been changed in the meantime | go back and reopen |
| Sales order … is reversed and can only be displayed | no more changes possible |

## Permissions

Each code needs the permission `transaction` / code / `execute`. “Create customer” and “Reverse” have
no permission of their own: anyone who may execute `VA01` may also create customers; anyone who may execute `VA02` may
also reverse. Creating, changing and reversing are in the audit log with the old and new state.

## Limits

- Goods issue and billing document: [logistics.md](logistics.md). After a goods movement, the currency and the material and unit
  of the item are fixed, the item stays, and the quantity must not fall below the delivered quantity. Reversal is only possible again once
  all movements have been reversed.
- No currency conversion, no printing or sending of the document.
- At most 500 rows per document.
