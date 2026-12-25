# Stock, delivery and invoice (MIGO, MIRO, VL01N, VF01, MMBE, MB51)

[Deutsch](../../transactions/logistik.md) · **English**

**As of:** 2026-12-25, version 0.5.0

| Code | Function | Posting (debit / credit) |
|---|---|---|
| `MIGO` | Goods receipt for purchase order | inventory / GR/IR clearing |
| `MIRO` | Incoming invoice for purchase order | GR/IR clearing, input tax / payables |
| `VL01N` | Goods issue for sales order | cost of goods sold / inventory |
| `VF01` | Billing document for sales order | receivables / sales revenue, output tax |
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

## Document flow

“Document flow” (`FLOW`) is available in `ME23N`, `VA03`, all four steps, `MB51` and `FBL3N`, among others. A double-click shows a document read-only,
“Back” returns. Documents without display permission are missing; the screen points this out.

| Document type | One of these permissions is enough |
|---|---|
| Purchase order / sales order, return, credit memo request | `ME23N`, `ME22N` / `VA03`, `VA02` |
| Goods receipt / goods issue | `MIGO`, `MB51` / `VL01N`, `MB51` |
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

## Permissions

Per code `transaction` / code / `execute`. Anyone who may post a step may also reverse it. Existing clients receive the
new permissions through role maintenance. All postings and reversals are in the audit log.

## Limits

- Accounting posts payments with `F-28` and `F-53`; dunning is done with `F150`, see
  [accounting.md](accounting.md).
- A paid invoice can only be reversed after the payment has been reversed.
- No storage location, no batch, no stocktaking, no transfer posting, no goods issue without an order.
- No returns or credit memos for suppliers. `MIRO` does not accept credit notes.
- No conversion of units or currencies.
- Tax rates and account determination can only be changed with SQL. No incidental purchase costs, no tax by country.
- If the supplier's tax differs by one cent, it cannot be overridden.
- Invoices are not sent. There is no delivery note or purchase order form.
