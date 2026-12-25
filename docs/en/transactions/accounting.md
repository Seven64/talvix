# Accounting: documents, open items, payments, periods and year-end closing

[Deutsch](../../transactions/buchhaltung.md) · **English**

**As of:** 2026-12-25, version 0.5.0. General operation of the screens: [TRANSACTIONS.md](../TRANSACTIONS.md).

| Code | Name | Purpose |
|---|---|---|
| `FB50` | Post G/L document | post documents, create accounts |
| `FBL3N` | Account balances | display balances, line items and documents, reverse documents and payments |
| `F-28` | Post incoming payment | clear open billing documents of a customer, cash discount, down payments |
| `F-53` | Post outgoing payment | clear open incoming invoices of a supplier, cash discount, down payments |
| `FBL5N` | Customer open items | open billing documents and down payments at the key date, with due date |
| `FBL1N` | Supplier open items | the same for incoming invoices |
| `F150` | Dunning run | dun overdue billing documents, display and print dunning notices |
| `FF_5` | Import bank statement | import CAMT.053, assign transactions to invoices and post |
| `BP` | Maintain business partners | change and block customers and suppliers, payment terms |
| `OB52` | Maintain posting periods | lock and open months for postings |
| `FC10` | Balance sheet and P&L | display assets, liabilities and result per currency |
| `FAGLGVTR` | Year-end closing | test run, closing and reopening of a fiscal year |

Company profile `OBY6`, tax codes `FTXP`, DATEV export `ZDATEV`, auditor export `ZGOBD`, advance VAT return `FOTV` and the
document archive: [GERMAN-FINANCE.md](../GERMAN-FINANCE.md).

## FB50: Post G/L document

### Post a document

1. Start `FB50`. Document date and posting date are preset to today.
2. Fill in the header, then for each item the account (value help F4) and an amount in debit **or** credit.
3. ENTER checks the entries, fills in the account descriptions and calculates totals and difference. Nothing is posted.
4. “Post” (Ctrl+S) posts. The message names document number and year; the screen is then empty.

Document numbers start at 1 in each fiscal year and have no gaps. The fiscal year is the calendar year of the posting date.
Posted documents cannot be changed or deleted, only reversed (see FBL3N).

| Field | Required | Content |
|---|---|---|
| Document date | yes | YYYYMMDD or DD.MM.YYYY |
| Posting date | yes | determines the fiscal year and period in the balances |
| Reference | no | at most 30 characters |
| Header text | no | at most 80 characters |
| Currency | yes | EUR, USD, CHF or GBP; applies to the whole document |
| Total debit, Total credit, Difference | display | as of the last check with ENTER |

| Column | Required | Content |
|---|---|---|
| Item | display | row number |
| Account | yes | existing account that is not blocked |
| Account description | display | filled in with ENTER |
| Debit, Credit | exactly one | amount greater than 0, at most 2 decimal places, e.g. `1234,50` or `1.234,50` |
| Text | no | at most 80 characters |

Empty rows are skipped. A document has 2 to 500 items.

### Create an account

“Create account” opens a separate screen. After “Save” or “Back”, the document reappears with the previous entries.

| Field | Required | Content |
|---|---|---|
| Account number | yes | 4 to 10 digits, unique per client |
| Description | yes | at most 80 characters |
| Account type | yes | assets, liabilities, equity, revenue or expense |

### Create the initial chart of accounts

The function only appears while the client has no account. It creates 25 general accounts, including cash,
bank, receivables, payables, input tax, output tax, equity, sales revenue and expense accounts.
Numbers and texts are TALVIX's own and do not correspond to any published chart of accounts. The texts are German.

If accounts already exist but default accounts are missing, “Add standard accounts” appears instead. Since 0.5.0 these include 1320 “Fertigung in
Arbeit” (work in process) and 3090 “Eröffnungskonto” (opening balance account). Without them, `CO11N` and the import of opening stocks reject the posting.

## FBL3N: Account balances

1. Fill in the selection and choose ENTER or “Execute”.
2. A double-click on an account shows the line items with a running balance.
3. A double-click on a line item shows the document with all items.
4. “Back” (F3) goes up one level each time.

| Field | Required | Content |
|---|---|---|
| Date from, Date to | yes | period by posting date, default current calendar year |
| Currency | yes | only documents in this currency count |
| Account number | no | a single account; the value help also contains blocked accounts |
| Reversed documents | no | default “Hide”: document and reversal document are missing from debit, credit and line items |

| Column | Meaning |
|---|---|
| Opening balance | debit minus credit of all postings before “Date from” |
| Debit, Credit | postings in the period |
| Closing balance | opening balance + debit − credit; credit balances are negative |

Without an account number, only accounts with postings in the period or an opening balance other than 0 appear. The totals are
fields above the table. The line item list shows at most the first 500 items and points out if it has been shortened;
totals and closing balance in the header still contain all items. If an item has no text, the header text appears.

A reversal pair is only hidden if both documents are within the period and cancel each other exactly on every account. Opening
and closing balances are therefore the same with “Hide” and “Show”. Nothing is deleted.

### Reverse a document

1. Display the document and choose “Reverse”.
2. Check the reversal date. The default is today, or the posting date if that is later. It must not be before the posting date.
3. “Post reversal” confirms. An offsetting document with swapped sides is created in the fiscal year of the reversal date.

The original then shows “Reversed by document”, the offsetting document “Reversal of document”. Each document can be reversed only
once, a reversal document not at all. A reversal is also possible if an account has been blocked in the meantime.

## BP: Maintain business partners

1. Enter the role (customer or supplier) and, if needed, a search term, “Execute”, then double-click the partner.
2. Change the details and save. If someone else has saved in the meantime, this is rejected: go back and reopen.

| Field | Content |
|---|---|
| Payment term (days) | 0 to 365, from the invoice date; 0 means due immediately |
| Discount period (days), Discount % | period from the invoice date, at most the payment term; rate with two decimal places |
| Address, VAT ID, buyer reference, electronic address, personal account | for e-invoices and DATEV, see [GERMAN-FINANCE.md](../GERMAN-FINANCE.md#setup) |
| Blocked | no new purchase or sales orders; payments and reports remain possible |

`VF01` and `MIRO` fix due date and cash discount on the invoice when posting. Later changes to the partner only affect
new invoices. Invoices from before payment terms existed count as due on the invoice date, without cash discount.

## FBL5N and FBL1N: Open items

Without a partner, all customers (`FBL5N`) or suppliers (`FBL1N`) appear. The key date counts by posting date: invoices,
payments and reversals after the key date are not considered. “Include cleared items” additionally shows the settled items.

- “Days overdue” counts from the due date to the key date. “Discount until” is the last day with cash discount.
- Open down payments are in the list with a negative amount and reduce “Total open”. “Of which overdue” counts invoices only.
- Credit notes appear in `FBL5N` with a negative amount.
- The kind “Payment” appears if a payment was posted before the invoice it clears.
- A double-click opens the document flow. At most 500 items are shown; the totals contain all of them.

## F-28 and F-53: Post a payment

1. Enter customer (`F-28`) or supplier (`F-53`) and currency, then “Open invoices”.
2. Check posting date and cash account. Account 1020 is proposed if it is an asset account that can be posted to.
3. In the “Payment” column enter the amount for each invoice. “Clear all” takes over all open amounts
   and proposes the agreed cash discount within the period.
4. ENTER checks and adds up, “Post” posts one document for all invoices.

| Step | Debit | Credit |
|---|---|---|
| Incoming payment | cash account | receivables, one item per invoice |
| Outgoing payment | payables, one item per invoice | cash account |
| Cash discount on incoming payment | discounts granted (net) and output tax | receivables |
| Cash discount on outgoing payment | payables | discounts received (net) and input tax |
| Down payment from a customer | cash account | down payments received |
| Down payment to a supplier | down payments made | cash account |

- A smaller amount is a partial payment; the invoice stays open with the rest. More than the open amount is rejected.
- **Cash discount** is a gross amount in its own column; payment and discount together clear the invoice. The tax is corrected
  proportionally per tax code of the invoice; rounding remainders go into the net part. The proposal only applies to invoices with no
  payment yet and until “Discount until”. Different amounts are possible; ENTER warns about them.
- **Down payment and overpayment:** enter the amount without an invoice in “Down payment (without invoice)”, alone or in addition to
  invoices. It is then under “Open down payments” and can be applied to invoices there, also in parts.
  If the application covers everything, the document moves no money and needs no cash account.
- A down payment that has been applied can only be reversed once the document applying it has been reversed.
- `F-28` applies **credit notes** to open invoices; selected on their own, they are refunded. “Clear all” does not
  select them.
- Clearing uses the account the invoice was posted to, even if the account determination has since been changed.
- `VF01` and `MIRO` show “Paid” and “Open” on the invoice; the document flow shows the payment.
- A payment is reversed in `FBL3N` like any other document. The invoices are then open again.
- An invoice with an effective payment cannot be reversed. Reverse the payment first.

## F150: Dunning run

1. Check dunning date and minimum interval (default today, 14 days), enter a customer if needed, “Create proposal”.
2. A proposal is created per customer and currency, with the overdue invoices below it. Setting “Dun” to “No” leaves a customer out.
3. “Create dunning notices” saves the letters. A double-click opens a letter, “Print” in the toolbar prints it.

- Each invoice goes up one level per dunning notice: payment reminder, second notice, final notice. The letter carries the highest level
  of its invoices. After that, the invoice is not dunned again.
- Before the minimum interval has passed, a dunned invoice does not appear in the proposal.
- If something has changed since the proposal, for example through a payment, the run is rejected.
- Dunning notices cannot be changed. “Show dunning notices” lists earlier ones. The letter is always in German and sets a period of 10 days.
- Open credit notes are deducted. Open down payments are not: apply them in `F-28` first.

## FF_5: Import bank statement

1. Open the CAMT.053 file (XML) from the bank in a text editor, copy everything and paste it into the field.
2. Choose the cash account, “Import”. The IBAN is permanently assigned to this account; this can be corrected until something has been posted through it.
3. Open a transaction with a double-click, check the partner, “Assign”. The payment screen of `F-28` or `F-53` appears prefilled.
4. Check the distribution, “Post”. Only now is a document created. Payment amount and bank transaction must match.

- Open invoices whose number is in the purpose text are proposed, for suppliers also by their invoice number
  from 4 characters. If the amount matches exactly with cash discount, the discount is applied; an excess becomes a down payment.
- Importing again does not create existing transactions a second time. Pending transactions are skipped.
- Fees and transfers: post them with `FB50` and mark the transaction with “Mark as done without payment”.
- If the payment is reversed in `FBL3N`, the transaction is open again.

## OB52: Posting periods

A period is a calendar month of the posting date. Without an entry it is open.

1. Enter the fiscal year; ENTER loads the twelve periods with number of documents and last change.
2. Set the status to locked or open and save.

The lock applies to every posting: `FB50`, payments, deliveries, invoices and all reversals. A document from a locked
period can be reversed with a reversal date in an open period. Locked periods can be opened again;
every change is in the audit log. Only a few people should have the permission for `OB52`.

## FC10: Balance sheet and P&L

Choose period, key date and currency, “Execute”. Without a currency all appear; there is no conversion.

| Table | Content |
|---|---|
| Totals by currency | revenue, expense and result of the period; assets, liabilities and equity at the key date |
| Profit and loss statement | income statement accounts with postings from “Period from” to the key date, without closing documents |
| Balance sheet | balance sheet accounts with a balance at the key date, with all earlier postings |

Amounts have their usual sign; a loss is negative. “Result not yet closed” is the balance of all income statement accounts
that no year-end closing has set to zero yet. The following applies: assets = liabilities + equity + result not yet closed.

## FAGLGVTR: Year-end closing

1. Lock all twelve periods of the year in `OB52`.
2. Start `FAGLGVTR`, enter the fiscal year, “Test run”. It shows balance sheet and P&L and names all obstacles. Nothing is posted.
3. Check the figures, “Close year”.

The closing posts one document per currency dated 31 December. It sets all revenue and expense accounts to zero; the difference goes to
the retained earnings account (default 3020). The following year therefore starts at 0 on these accounts. If the account is missing, choose
“Add standard accounts” in `FB50`. Requirements:

- The year has ended, and all twelve periods are locked.
- Every earlier year with postings is closed.
- Nothing has changed since the test run.

After that, `OB52` keeps the periods of the year closed, and the closing document cannot be reversed individually in `FBL3N`.

**Undo a closing:** open the year in the test run, “Reopen year”, then “Post reversal of closing”. Offsetting documents
dated 31 December are created; the periods stay locked until you open them in `OB52`. If several years are closed, reopen the most recent
first. Closing and reopening are in the audit log.

## Messages

| Message | Remedy |
|---|---|
| Item n: account is missing / does not exist / is blocked | choose the account with F4 or create it |
| Item n: please fill either debit or credit … | fill exactly one side with an amount greater than 0 |
| A document needs at least two items | add the offsetting item |
| Debit and credit do not balance: difference … | correct the amounts until the difference is 0 |
| Account number: please enter 4 to 10 digits | correct the number |
| Account … already exists | choose another number |
| Accounts already exist; nothing was created | someone else has created accounts in the meantime |
| List truncated … | shorten the period |
| The reversal date must not be before the posting date of the document | enter a later date |
| Posting period … is locked | choose a posting date in an open period or have the period opened in `OB52` |
| payment … exceeds the open amount … | reduce the amount; enter the excess as a down payment |
| Account … is not a cash account | choose a bank or cash account (assets), not the receivables account |
| The text is not a valid CAMT.053 bank statement | copy the file completely; above 400,000 characters, request a shorter period |
| Payment amount … and bank transaction … differ | adjust the amounts or enter the rest as a down payment |
| The open invoices of customer … have changed | go back, create the dunning proposal again |
| discount … exceeds the agreed discount … | only a notice: check the amount, posting remains possible |
| the down payment has been applied by document … | reverse the document named in `FBL3N` first |
| … has been changed in the meantime | reopen the partner in `BP` and repeat the change |
| Invoice … has been paid or reversed in the meantime | go back and load the open invoices again |
| … cannot be reversed: it is cleared by the payment in document … | reverse this payment in `FBL3N` first |
| Only … of 12 posting periods are locked | lock the missing periods in `OB52` |
| Fiscal year … contains postings and is not closed yet | close the earlier year named first |
| Fiscal year … is closed (in `OB52`) | reverse the closing in `FAGLGVTR` first |
| Fiscal year … is closed (when posting) | choose a posting date after the closed year; earlier years are closed by this too |
| Documents have been posted since the test run | recalculate with ENTER and check the figures again |
| The document has already been reversed / Document … has already been reversed by document … | nothing to do, display the document again |
| No authorization (transaction, execute) | ask your administrator for the permission for `FB50` |

## Permissions and log

| Activity | Permission (`transaction`, `execute`) |
|---|---|
| Post, create account, initial chart of accounts | `FB50` |
| Display balances, line items, documents | `FBL3N` |
| Reverse, including payments | `FBL3N` and `FB50` |
| Incoming payment, outgoing payment | `F-28`, `F-53` |
| Customer, supplier open items | `FBL5N`, `FBL1N` |
| Dun, display dunning notices | `F150` |
| Import bank statement, view and complete transactions | `FF_5` |
| Assign and post transactions | `FF_5` and `F-28` or `F-53` |
| Change and block partners | `BP` |
| Lock and open posting periods | `OB52` |
| Display balance sheet and P&L | `FC10` |
| Company profile, tax codes | `OBY6`, `FTXP` |
| DATEV export, auditor export, advance return | `ZDATEV`, `ZGOBD`, `FOTV` |
| Year-end closing and reopening | `FAGLGVTR` |

Without the permission for `FB50`, “Reverse” is not offered. Postings, reversals and every account created are in the audit log.

## Limits

- Payments only clear invoices from `VF01` and `MIRO`. Payments posted with `FB50` do not change the open amount.
- **VAT on down payments is not posted.** Where tax is due on receipt of a down payment (§ 13 of the German VAT Act), the tax and
  the down payment invoice must be recorded by hand, for example with `FB50`, and taken back with the final invoice.
- A partner has exactly one cash discount level. A down payment cannot be tied to a particular invoice or order.
- Repayment of a down payment: as a reversal in `FBL3N`; partial repayment is not provided for.
- Dunning notices: no charges or default interest, no sending, no dunning block, no withdrawal, fixed German text.
- Bank statement: only CAMT.053, at most 400,000 characters and one account per import, no connection to the bank. One partner per transaction.
  If the bank gives no reference of its own, two completely identical transactions of one day from **different** files count as one.
- No payment file.
- Periods only lock whole months for everyone; no special periods and no lock per account type.
- The year-end closing only carries over the result. Depreciation, provisions and valuations must be posted in `FB50` beforehand;
  there is no structure according to HGB, no E-Bilanz (electronic balance sheet) and no appropriation of profit.
- No automatic tax in `FB50`: input tax and output tax must be entered as separate items.
- No currency conversion; balances apply per currency.
- Documents from deliveries and invoices name their origin (“Created by transaction”) and can only be reversed there,
  see [logistics.md](logistics.md).
- Accounts can neither be changed nor blocked here.
- No statement on GoBD compliance. What exists technically and what the business must regulate itself:
  [procedural documentation](../GOBD-PROCEDURES.md).
