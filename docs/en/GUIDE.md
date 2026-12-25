# Quick start: from logon to a posted invoice

[Deutsch](../GUIDE.md) · **English**

**As of:** 2026-12-25, version 0.5.0. Takes about 10 minutes. Everything else is in the [user manual](USER-MANUAL.md).

You buy 100 screws at EUR 2.50, sell 40 of them at EUR 4.00 and look at the resulting postings.
Please practice in a test client: posted documents cannot be deleted, only reversed.

**What you need:** address, client, user name and password from your administrator, and permissions for all transactions
mentioned here.

**Three rules for all screens**

- **Start:** type the code into the “Command” field at the top left and press `Enter`. Each transaction opens its own tab, at most
  six at a time. `F12` ends the current one.
- **Check:** `Enter` in a field checks and completes the entries but saves nothing.
- **Save:** “Save” or “Post” at the bottom of the screen, or `Ctrl+S`. Only the message marked “S” confirms the step.

The system assigns document numbers. Yours will differ from the examples.

## 1. Log on

Start the desktop app or open the server address in the browser. Choose the system, enter client, user and password, then
“Log On”. If two-factor authentication is active for you, you are asked for the 6-digit code.

## 2. Prepare the accounts (`FB50`, once per client)

Start `FB50` and check which button appears at the bottom:

| Button | What to do |
|---|---|
| Create initial chart of accounts | click it; message “Initial chart of accounts created with … accounts” |
| Add standard accounts | click it; message “… standard accounts added” |
| neither | nothing, the accounts are complete |

## 3. Create a material (`MM01`)

| Field | Entry |
|---|---|
| Material number | `SCREW-M8` (leave empty to have a number assigned) |
| Description | `Hexagon screw M8` |
| Material type | Trading goods |
| Price | `2.50` |

“Save”. Message: “Material SCREW-M8 was created”.

## 4. Purchase

**Order (`ME21N`)**

1. Choose “Create supplier”, enter a name, “Save”. The new number then appears in the purchase order.
2. In the first row enter material `SCREW-M8` (or `F4` to search) and quantity `100`, then `Enter`. Description, unit
   and price are filled in; the total value is 250.00.
3. “Save”. Message: “Purchase order 4500000013 created, total value 250.00 EUR”.

**Goods receipt (`MIGO`)**

1. Double-click the purchase order under “Open”. The open quantity is already filled in.
2. “Post”. Message: “Goods receipt 5000000020 posted, accounting document 50/2026”.

**Incoming invoice (`MIRO`)**

1. Double-click the purchase order under “Open”.
2. Enter the supplier's invoice number, for example `INV-0013`. As a check, enter the gross amount `297.50`, then `Enter`.
   Net 250.00, tax 47.50 and gross 297.50 appear.
3. “Post”. Message: “Incoming invoice 5100000007 posted, accounting document 51/2026”.

## 5. Sell

**Sales order (`VA01`)**

1. Choose “Create customer”, enter a name, “Save”.
2. Material `SCREW-M8`, quantity `40`, price `4.00`, `Enter`. The total value is 160.00.
3. “Save”. Message: “Sales order 10 created, total value 160.00 EUR”.

**Goods issue (`VL01N`)**

Double-click the order under “Open”, then “Post”. Message: “Goods issue 4900000006 posted, accounting document 52/2026”.

**Billing document (`VF01`)**

Double-click the order under “Open”; `Enter` shows net 160.00, tax 30.40 and gross 190.40. “Post”. Message:
“Billing document 9000000006 posted, accounting document 53/2026”.

## 6. View the result

**Document flow:** choose “Document flow” in the posted billing document. You see the order, goods issue, billing document and the
accounting documents. A click opens a document, “Back” (`F3`) returns.

![Document flow of the billing document](../images/belegfluss.png)

**Account balances (`FBL3N`):** “Execute” shows all accounts with postings. In an empty client, these steps result in:

| Account | Closing balance | Meaning |
|---|---:|---|
| 1110 Forderungen an Kunden (receivables) | 190.40 | owed to you by the customer |
| 1150 Vorsteuer (input tax) | 47.50 | tax from the purchase |
| 1310 Warenbestand (inventory) | 150.00 | 60 screws at 2.50 |
| 2010 Verbindlichkeiten an Lieferanten (payables) | -297.50 | owed by you to the supplier |
| 2050 Umsatzsteuer (output tax) | -30.40 | tax from the sale |
| 2110 WE/RE-Verrechnung (GR/IR clearing) | 0.00 | goods receipt and invoice offset each other |
| 4010 Umsatzerlöse (sales revenue) | -160.00 | revenue from the sale |
| 5010 Materialaufwand (cost of materials) | 100.00 | 40 screws sold at 2.50 |

The accounts are created with German names. Credit balances are negative. Double-click an account for its line items, and
again for the document. If you reversed something while practicing, “Reversed documents: Show” displays those documents; the closing
balances stay the same.

## If something gets stuck

| Message | Remedy |
|---|---|
| Account … is missing | go back to step 2 |
| … is required | fill in the field named; required fields carry an asterisk |
| Invoice amount … does not match the total … | check the check amount or the items |
| insufficient stock | post the goods receipt first or reduce the quantity |
| unknown transaction code | check the spelling of the code |
| no authorization for this transaction | ask your administrator for the permission |
| The server no longer knows this transaction | choose “Reopen with entries”; after a posting, look under “Posted” first |

Payments, dunning and year-end closing are described in the [user manual](USER-MANUAL.md). The system is not audited
accounting software ([limits](USER-MANUAL.md#10-limits)).
