# Stock, delivery and invoice (MIGO, MIRO, VL01N, VF01, ZSCAN, MB1C, MB1A, MMBE, MB51)

[Deutsch](../../transactions/logistik.md) · **English**

**As of:** 2026-12-26

| Code | Function | Posting (debit / credit) |
|---|---|---|
| `MIGO` | Goods receipt for purchase order | inventory / GR/IR clearing |
| `MIRO` | Incoming invoice for purchase order | GR/IR clearing, input tax / payables |
| `VL01N` | Goods issue for sales order | cost of goods sold / inventory |
| `VF01` | Billing document for sales order | receivables / sales revenue, output tax |
| `ZSCAN` | Scan goods, with or without a purchase or sales order | as for the activity chosen |
| `MB1C` | Goods receipt without purchase order | inventory / income |
| `MB1A` | Goods issue without order | expense / inventory |
| `MMBE` | Stock overview | – |
| `MB51` | Material movements | – |

Return receipt (`ZRET`), production (`CO11N`), prices and discounts: [LOGISTICS-ADVANCED.md](../LOGISTICS-ADVANCED.md).
PDF, XRechnung and ZUGFeRD in `VF01` and `MIRO`: [GERMAN-FINANCE.md](../GERMAN-FINANCE.md#outgoing-invoice-vf01).

The standard accounts are required: in `FB50` “Create initial chart of accounts” or, if accounts already exist,
“Add standard accounts”.

## Post (`MIGO`, `MIRO`, `VL01N`, `VF01`)

1. Enter the order number or double-click it under “Open”. Only items with an open quantity appear.
2. Check quantities. The default is the open quantity; empty or 0 means: do not post the item. Partial quantities are allowed.
3. `ENTER` checks and calculates, “Post” (Ctrl+S) posts and shows the document.

Setting “Final delivery” to “Yes” closes the remaining quantity of the item when a goods movement is posted. Reversing this movement opens it again.

| Step | Quantity allowed |
|---|---|
| Goods receipt | ordered − delivered, no overdelivery |
| Goods issue | ordered − delivered, at most the stock on hand |
| Invoice, billing document | delivered − invoiced |

`MIRO` requires the supplier's invoice number. It may be effective only once per supplier (upper and
lower case do not matter), and can be used again after a reversal. If “Gross invoice amount (check)” is filled in, it must match the total
exactly. The net amount per item can be changed; an amount that was only proposed follows the quantity, also when posting directly.

For returns and credit memo requests from `VA01`, `VF01` posts a credit note instead of a billing document.

## Reverse

Open the document (number or “Posted”), “Reverse”, check the date, “Post reversal”. An offsetting document is created; nothing is ever
deleted. A goods movement followed by an invoice for the same item that has not been reversed is locked. Reverse the invoice first.
Accounting documents of these steps cannot be reversed individually in `FBL3N`.

In `MIRO` and `VF01`, reversed invoices and their reversal documents are missing from the “Posted” list. Setting “Reversed documents” to
“Show” displays them.

## Scan goods (`ZSCAN`)

Step-by-step operation with the phone: [SMARTPHONE.md](../SMARTPHONE.md).

1. Choose the activity. Only those you have the permission for are offered.
2. Open the purchase order or sales order: scan the number, type it or choose it in the list. Without an order this step is omitted.
3. Scan codes. Each scan adds “Quantity per scan”; the value applies until you change it. “Counted” can also be corrected by hand.
4. “Post”. Only now is a document created; nothing is saved before.

- The “Barcode” field of the material master is searched first, then the material number. Twelve-digit UPC codes count as EAN-13 with a leading zero.
- Unlike `MIGO` and `VL01N`, nothing is filled in: only what has been counted is posted.
- If a material appears more than once in the order, scans fill the items one after the other. You cannot count more than is open.
- A code that has been typed but not yet counted holds up posting.
- “Final delivery” is only available in `MIGO` and `VL01N`.

Posting, valuation and reversal work as in `MIGO`, `VL01N`, `MB1C` and `MB1A`. The documents are the same.

| Input | Requirement |
|---|---|
| Camera | browser and HTTPS (or `localhost`), see [camera](../INSTALLATION.md#camera-for-the-barcode-scanner) |
| Photo of the code | browser, also without HTTPS |
| Hand-held scanner over USB or Bluetooth | must type like a keyboard and finish with `Enter`, see [hand-held scanners](#hand-held-scanners). Also in the Windows app |
| Typing | always |

EAN-13, EAN-8, UPC, Code 128, Code 39, Code 93, ITF-14, DataBar, QR code, Data Matrix and PDF417 are read. Recognition runs in the
browser; images do not leave the device. TALVIX does not evaluate the contents of GS1 codes (batch, weight, best before date).

### Look up and create products

- **Look up** (permission for `MM03`): scan a code, and TALVIX shows master data, price and, with permission for `MMBE`, the stock. This works right in
  the menu of `ZSCAN`, without choosing an activity. From there, “Print label” and “Create material” lead on.
- **Create** (permission for `MM01`): if the code is unknown, the screen for creating a material opens with the scanned barcode. Add a description,
  “Save”. “Back” cancels. This also applies when counting in `MB1C`: you then continue there, and the new product is already counted.
- Without permission for `MM01`, when counting for an order, and in `MB1A`, you only get the message “There is no material for …”.

### Hand-held scanners

USB, radio and Bluetooth scanners from any manufacturer work without a driver if they type like a keyboard (the factory setting of most devices)
and send `Enter` at the end.

- The cursor does not have to be in the field: TALVIX recognizes the scanner by its speed and directs the code to the scan field of the open
  transaction.
- If no transaction is open, a scan opens `ZSCAN` and shows the product.
- If the cursor is in a field for codes, such as “Barcode” in `MM01`, the code stays there. TALVIX does not interfere with password fields and open dialogs.
- If characters arrive swapped, such as `y` instead of `z`: set the scanner to the same keyboard language as the computer. The code for this is in
  the manual of the scanner.
- If the transfer stalls in the middle of a code, for example with a weak radio signal, TALVIX does not take half a code: no tone means scan again.
- Codes of 4 or more characters are recognized. Read shorter codes, and those sent very slowly, with the cursor in the scan field.

## Without a purchase or sales order (`MB1C`, `MB1A`)

For samples, found goods, breakage or own consumption. Scan or type the material, check the quantity, fill in “Reason”, “Post”.
Quantity 0 removes a row. “Documents” shows posted documents; they can be reversed there.

| | `MB1C` receipt | `MB1A` issue |
|---|---|---|
| Value | “Price per unit”; empty: moving average, or the price from the material master if there is no stock. 0 means without value, with a warning and without an accounting document | moving average |
| Offsetting account | `FREE_RECEIPT`, default 4510 | `FREE_ISSUE`, default 5910 |
| Quantity | any | at most the stock on hand |
| Blocked material | no | yes, so that remaining stock can leave |

The reason is mandatory and appears in the document, the auditor export and the audit log. TALVIX does not post VAT here. It can be due on
withdrawals for private purposes, gifts and samples: clarify this with your tax advisor first.

## Document flow

“Document flow” (`FLOW`) is available in `ME23N`, `VA03`, all four steps, `MB51` and `FBL3N`, among others. A double-click shows a document read-only,
“Back” returns. Documents without display permission are missing; the screen points this out.

| Document type | One of these permissions is enough |
|---|---|
| Purchase order / sales order, return, credit memo request | `ME23N`, `ME22N` / `VA03`, `VA02` |
| Goods receipt / goods issue | `MIGO`, `MB51` / `VL01N`, `MB51` |
| Goods receipt without purchase order / goods issue without order | `MB1C`, `MB51` / `MB1A`, `MB51` |
| Return receipt | `ZRET`, `MB51` |
| Incoming invoice / billing document, credit note | `MIRO` / `VF01` |
| Production order | `CO03`, `CO02` |
| Component issue, production receipt | `CO11N`, `MB51` |
| Opening stock | `MB51`, `ZIMPORT` |
| Accounting document | `FBL3N` |

## Stock

| Column in `MMBE` | Meaning |
|---|---|
| On hand | posted stock |
| On order, Reserved | open quantities from purchase orders, sales orders and production orders, calculated at every display; closed remainders do not count |
| Available | on hand − reserved; can be negative |

Reservations do not hold goods: a goods issue may take stock that is reserved for another order.
Services and items without a material have no stock. Their receipt posts expense against GR/IR clearing; their issue
posts nothing but counts as delivered.

## Valuation and rounding

- Receipt: share of the quantity in the order value after discount, rounded to the cent; the last delivery takes the rest. Issue: moving average (stock value ÷ quantity).
- The last issue takes the entire remaining value with it. No value is ever left without a quantity.
- Valuation follows the order of posting, not the posting date.
- Price variance of the invoice: the difference from the goods receipt value goes to “Price differences”; the stock value stays.
  `ENTER` warns beforehand. Cent differences from partial deliveries also end up there.
- GR/IR clearing: a partial invoice clears the share of the quantity, the last one the rest.
- Reversal of a goods receipt: at the original value. If the stock value is not enough for that or the whole quantity leaves, at the
  moving average; the difference goes to “Price differences”.
- Tax: per tax code on the net total of the invoice, commercially rounded, not per item.

## Tax codes and accounts

`V19`, `V07`, `V00` (input tax, account 1150) and `A19`, `A07`, `A00` (output tax, account 2050) are in `tax_code`, the accounts in
`account_determination`, per client. The defaults are created when one of the four steps is first started.

| Step | Account | Step | Account |
|---|---|---|---|
| `STOCK` Inventory | 1310 | `REVENUE` Sales revenue | 4010 |
| `GR_IR` GR/IR clearing | 2110 | `COGS` Cost of goods sold | 5010 |
| `PAYABLE` Payables | 2010 | `EXPENSE` Non-stock expense | 5910 |
| `RECEIVABLE` Receivables | 1110 | `PRICE_DIFF` Price differences | 5020 |
| `WIP` Work in process | 1320 | `OPENING` Opening balance account | 3090 |
| `FREE_RECEIPT` Receipt without purchase order | 4510 | `FREE_ISSUE` Issue without order | 5910 |
| `POS_CASH` [till](../POS.md), cash | 1010 | `POS_CARD` till, card | 1030 |

`FTXP` assigns BU key, box and e-invoice category to the codes, see
[GERMAN-FINANCE.md](../GERMAN-FINANCE.md#setup). Rates and new codes cannot be maintained there.

## Messages

| Message | Remedy |
|---|---|
| Account … is missing | “Add standard accounts” in `FB50` or create the account |
| insufficient stock | reduce the quantity or post a goods receipt first |
| unit … differs from the base unit of measure … | enter the order item in the base unit of measure |
| Material … is valuated in … | enter the purchase order in the valuation currency; it can only change when stock is empty |
| … has been changed in the meantime | go back and reopen |
| There is no material for “…” | enter the barcode in `MM02`, create the material or type the material number |
| Material … is not open in … | it does not belong to this order or is already fully delivered |
| only … are open, you cannot record more | check the count and “Quantity per scan” |
| “…” has not been counted yet | press `Enter` or clear the field |
| The materials are valued in different currencies | post separately per currency |

## Permissions

Per code `transaction` / code / `execute`. Anyone who may post a step may also reverse it. Existing clients receive the
new permissions through role maintenance. `ZSCAN` alone posts nothing: it also needs the permission for the activity, that is `MIGO`,
`VL01N`, `MB1C`, `MB1A`, `MM03` or `MM01`. By default only `WAREHOUSE_LEAD` may post without an order. All postings and reversals are in the audit log.

## Limits

- Accounting posts payments with `F-28` and `F-53`; dunning is done with `F150`, see
  [accounting.md](accounting.md).
- A paid invoice can only be reversed after the payment has been reversed.
- No storage location, no batch, no stocktaking, no transfer posting.
- No returns or credit memos for suppliers. `MIRO` does not accept credit notes.
- No conversion of units or currencies.
- Tax rates and account determination can only be changed with SQL. No incidental purchase costs, no tax by country.
- If the supplier's tax differs by one cent, it cannot be overridden.
- Invoices are not sent. There is no delivery note or purchase order form.
