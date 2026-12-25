# Prices, partial quantities, returns and production

[Deutsch](../LOGISTIK-ERWEITERT.md) · **English**

Supplements the instructions in `docs/en/transactions/`. New transactions:

| Code | Own code | Task | Template role |
|---|---|---|---|
| VK11, VK13 | SD.PRS.010, .030 | Maintain, display sales prices | SALES (VK13 also DISPLAY) |
| ME11, ME13 | MM.PRS.010, .030 | Maintain, display purchase prices | PURCHASING (ME13 also DISPLAY) |
| ZRET | SD.RET.010 | Return receipt | WAREHOUSE |
| CS01, CS02, CS03 | PP.STL.010, .020, .030 | Bill of material | PRODUCTION (CS03 also DISPLAY) |
| CO01, CO02, CO03 | PP.AUF.010, .020, .030 | Production order | PRODUCTION (CO03 also DISPLAY) |
| CO11N | PP.RUE.010 | Confirmation | PRODUCTION |

Template roles are created with a new client. In existing clients, administrators
grant the permissions.

## Pricing and discounts

A price applies to a material, a currency, a period and from a certain quantity, in general
or for one partner. The search uses the document date: partner price, then general list,
then material price, on each level the highest scale reached. If no scale is reached
for the partner, the next level counts. Prices apply per base unit of measure; if the unit
of the item differs, the price must be entered by hand.

The column *Price source* shows where the price comes from. A changed price is
*Manual* and is kept. Automatic prices are determined again, with a notice, when quantity,
material, unit, partner, currency or document date change. Clearing the price
determines it again. Once an item has been delivered or invoiced, its price is fixed.

Discounts exist per item and in the header, as a percentage and as an amount (both together
are possible, first the percentage, then the amount). The header discount is distributed to the items
to the cent; the sum of the items is always the total value. More than 100 % or a
negative value is not possible. Valuation, invoices and document flow use the value
after discount. The last partial quantity takes the rounding remainder: all partial deliveries and
partial invoices together add up to exactly the order value.

## Partial deliveries and partial invoices

- MIGO, VL01N, ZRET, MIRO and VF01 show the ordered, delivered, invoiced and
  open quantity and the status for each item. The selection lists open orders with the number of open
  items, and for movements also the next delivery date and the backlog in days.
- *Final delivery* closes the remaining quantity of the item when posting. Reversing this
  movement opens it again.
- In ME22N and VA02, a remaining quantity can also be closed without a delivery and opened
  again (*Remainder closed*). Closed quantities no longer count in MMBE.
- It is not possible to deliver more than ordered, or to invoice more than delivered.

## Returns and credit memos

VA01 has the order types *Standard*, *Return* and *Credit memo request*. The last
two refer to a billing document; what is still open is proposed.

| | Return | Credit memo request |
|---|---|---|
| Goods | come back through ZRET, at the average value of the original deliveries | no movement |
| VF01 | credit note for the quantity taken back | credit note immediately |

Limits per item of the billing document: quantities count per order type, the value counts jointly. After
a credit memo for part of the value, the goods may still come back, but only
at the remaining value. Anyone granting several price reductions on the same item must
split the quantity accordingly.

The credit note is stored in the database with negative quantities and amounts. The
tax code and tax rate of the original billing document apply, even if the rate has since
been changed. All credit notes together add up to its tax to the cent. There is no cash
discount. It appears as negative in FBL5N. In F-28 it is applied to open invoices
or, if selected on its own, refunded. The dunning run deducts open credit notes and
does not dun if nothing is open any more. *Clear all* does not select credit notes.

A billing document with an effective return or credit memo cannot be reversed. Returns and
credit memos do not exist for suppliers yet.

## Bills of material and production

There is one bill of material per material: base quantity and components with quantity, scrap in
percent and validity. A material must not be contained in itself on any level;
this is checked regardless of validity. Services are not allowed.

CO01 copies the components valid on the start date into the order. Later changes
to the bill of material do not affect it. Requirement = quantity · order quantity / base quantity ·
(1 + scrap), rounded up. Missing quantities are a warning. In MMBE the order counts as
*On order* and its open requirement as *Reserved*.

CO11N confirms a yield, also in parts, and proposes the withdrawals proportionally;
they can be changed. The following is posted in one step:

| Movement | Debit | Credit |
|---|---|---|
| Component issue, at moving average | Work in process (`WIP`, 1320) | Inventory |
| Production receipt, at the value of this withdrawal | Inventory | Work in process |

Wages, machine costs and surcharges are not included, nor are planned costs and
variances. Stock can never become negative. A double-click on a confirmation
reverses it; both movements get offsetting documents. CO02 completes orders, reopens them and
reverses orders without confirmations. The order quantity is fixed after creation.
