# TALVIX ERP user manual

[Deutsch](../BENUTZERHANDBUCH.md) · **English**

**As of:** 2026-12-26, version 0.7.0. For users without prior knowledge. To try it out: [quick start](GUIDE.md).

**Important:** TALVIX is not audited accounting software. What is missing is listed under [Limits](#10-limits).

The screenshots show the German interface. You can switch the language at logon or under “System → Options”.

## Contents

1. [Basic terms](#1-basic-terms)
2. [Logging on](#2-logging-on)
3. [Interface](#3-interface)
4. [Working with screens](#4-working-with-screens)
5. [Messages](#5-messages)
6. [Password, screen lock and logging off](#6-password-screen-lock-and-logging-off)
7. [Transactions](#7-transactions)
8. [Administration](#8-administration)
9. [Options, scripting and diagnostics](#9-options-scripting-and-diagnostics)
10. [Limits](#10-limits)
11. [Glossary](#11-glossary)

## 1. Basic terms

Every task is a **transaction** with a short code, such as `ME21N` for “Create purchase order”. A transaction shows one
or more **screens** with fields and tables. Whatever you save or post becomes a **document** with its own number.
All data belongs to your **client**; other clients cannot see it.

This is how the steps fit together:

| Purchasing | Sales | Effect |
|---|---|---|
| `ME21N` purchase order | `VA01` sales order | intention, no posting yet |
| `MIGO` goods receipt | `VL01N` goods issue | stock and accounting change |
| `MIRO` incoming invoice | `VF01` billing document | a receivable or payable including tax is created |
| `F-53` outgoing payment | `F-28` incoming payment | the invoice is cleared, the bank account changes |

## 2. Logging on

Start the desktop app or open the server address in the browser, for example `https://erp.firma.de`. Both
show the same interface. In the browser the system is already entered.

![Logon screen](../images/anmeldung.png)

1. Choose the **system**, that is, the server you work with.
2. Enter **client**, **user** and **password**. You get these from your administrator.
3. Choose the **language** if needed, then “Log On”.

“Cancel” resets the entries. “Remember password” is only available in the desktop app; the password is stored there encrypted with
Windows data protection.

### Two-factor authentication (2FA)

If 2FA is active for your account, the logon asks for the 6-digit code from your authenticator app after the password.
“Verify” completes the logon. 2FA currently cannot be switched on or off in the interface, only through the
REST interface. Contact your administrator for this.

### Messages at logon

| Message | Remedy |
|---|---|
| invalid credentials | check client, user and password; the account may be locked |
| invalid or expired code | wait for the next code of the authenticator app |
| MFA challenge invalid or expired / too many attempts | “Cancel” and log on again |
| too many requests | wait briefly |
| Session expired — please log on again | log on again; unless the server is set differently, a session ends after 8 hours |

### Connections

![Connection management](../images/verbindungen.png)

“Connections” in the logon screen or “Goto → Connections” opens the list of your systems.

| Function | Effect |
|---|---|
| Add system | name and server URL are required; client, environment (DEV, QA, PROD) and folder help with sorting |
| Color mark | Stone, Slate, Lagoon or Clay; “by environment” chooses the color itself |
| Log On | selects the system; the actual logon follows on the logon screen |
| Ping | checks whether the server answers |
| Star | keeps a system at the top of the list |
| Edit, Delete | “Delete” takes effect immediately and without asking |
| Export, Import … | save or load the list as JSON, XML or CSV |

The list is stored only on your computer. If you change the system during a session, this applies from the next logon.
`Esc` or the cross at the top right closes the window.

## 3. Interface

![Start page after logging on](../images/startseite.png)

| Area | Purpose |
|---|---|
| Strip at the very top | color of the system, so that you do not confuse test and live operation |
| Title bar | current transaction, system and environment; a live system is called “Production system” there |
| Menus | Menu, Edit, Goto, System, Help |
| Toolbar | Back, Exit, Cancel, Save, Print, Help, Administration |
| Command | type in transactions and commands |
| Tabs | open transactions, appear from the first one |
| Easy Access | favorites and all transactions you have permission for; show and hide with the button at the top right; drag the width at the right edge, double-click resets it |
| Work area | screen with fields, tables and messages |
| Footer of the screen | functions of the screen, such as “Post” |
| Status bar | last message on the left; client, user, system and screen on the right |

“Print” in the toolbar prints the whole screen. Only `VF01` creates an invoice form as a PDF.

**Favorites:** hover over a transaction in the tree and click the star to add or remove it. With the
keyboard, `Right arrow` reaches the star. Favorites apply per user and client and are stored only on this computer.

### Starting a transaction

There are three ways: click the entry in the Easy Access tree, type the code into the command field, or search by name or code with
`Ctrl+K`. The search also finds functions such as “Connections” and changing the theme.

### Command field

Upper and lower case do not matter. `Up arrow` brings back earlier commands, `F4` shows them as a list. They are remembered per user on
this computer, and only if they were actually executed.

| Entry | Effect |
|---|---|
| `ME21N`, `/oME21N` | starts the transaction in a new session |
| `/nME21N` | closes the current session and starts the transaction |
| `/n` | ends the current transaction; other sessions stay open |
| `/o` | shows the list of open sessions: switch or close |
| `/i` | deletes the current session |
| `/nend` | logs off, asking first if entries have not been saved |
| `/nex` | logs off immediately, **without** asking |
| `SAVE`, `BACK`, `FLOW` … | executes the function of the open screen, if it is offered there |

There is no debugger (`/h`).

Every transaction also has its own TALVIX code, for example `MM.MAT.010` for `MM01`. Your administrator can set
that only these own codes apply.

### Tabs and sessions

Every open transaction is a **session** and has a tab with a number. At most six are open at the same time, including the same
transaction several times. A click or `Alt` and the number switches, the cross closes. A pencil in the tab means that entries there have
not been saved yet. Reloading and logging off close all sessions.

### On a smartphone

Open the address of the server in the browser of the smartphone. The interface detects the size of the window and rearranges itself, also
when you rotate the device; entries are kept. Unfolded foldables and tablets from 700 px in width show the usual layout.

| You want to | How |
|---|---|
| start a transaction | the button at the top left opens Easy Access, the magnifying glass searches by name or code |
| open a menu | the three dots at the top right list all menus one below the other, including “Print” and “Log off” |
| go back one screen | arrow to the left of the command field |
| get help on a field | tap the field, then the question mark next to the command field |
| open a row | tap it once |
| see all columns | swipe the table sideways, hide columns you do not need with the column icon |
| switch sessions | tabs appear as soon as more than one session is open |

“User information” in the menu shows client and user.

Tables in which you only enter quantities or prices, for example in `MIGO`, `VL01N`, `MIRO` and `CO11N`, appear as cards one below the
other: one card per item, no sideways swiping. The same applies in landscape below 480 px in height.

**Barcodes:** the barcode symbol next to a field opens the camera. To post goods in and out: [`ZSCAN`](#scan-goods-zscan).
Everything about working with the phone, short and made for the small screen: **[TALVIX on a smartphone](SMARTPHONE.md)**.

### Keyboard

| Key | Effect |
|---|---|
| `Enter` in a field | check and complete without saving |
| `Ctrl+S` | save or post |
| `F1` | in a field: description, technical name, type, length and whether it is required; otherwise keys and commands |
| `F3` | back one screen; in the administration: close the administration |
| `Shift+F3` | end the transaction, like the “Exit” button |
| `F4` | value help in fields and tables, the calendar in date fields, the history in the command field |
| `F8` | “Execute”, in search screens “Search” |
| `F12` | cancel the transaction |
| `Alt+1` to `Alt+6` | session by its number |
| `Ctrl+Tab`, `Ctrl+Shift+Tab` | next or previous session, only in the desktop app |
| `Ctrl+Y` | select a block in a table, see [Lists and tables](#lists-and-tables) |
| `Ctrl+K` | search for transactions and functions |
| Arrow keys, `Enter` | choose and open a row in a list |

## 4. Working with screens

**Fields:** an asterisk marks required fields; gray fields are display only. You can write amounts as `1234.50`, `1234,50` or
`1.234,50`.

**Checking and saving:** `Enter` checks the entries and fills in, for example, description and price. Nothing is saved until you choose
“Save” or “Post”. While the screen is waiting for the server, “One moment …” appears at the top.

**Value help:** fields with a small arrow offer a search. `F4` or a click on the arrow opens it. Type part of the number
or description, choose with the arrow keys, `Enter` takes it over. Please check the highlighted row before taking it over: the entry you
are looking for is not always at the top. The help shows at most 100 hits.

**Earlier entries:** while you type, a field suggests what you have already used there successfully. `Down arrow` chooses, `Enter`
takes over, `Esc` hides. This is remembered per client and user only on this computer, never for passwords and not in tables.
Switching off and deleting: see [Options](#9-options-scripting-and-diagnostics).

![Value help for the material](../images/wertehilfe.png)

**Working at the same time:** whoever opens a document to change or post it locks it for others. You then see “… is currently
being edited by another user”. Back or Exit releases it.

### Lists and tables

A double-click or `Enter`, or a single tap with the finger, opens a row if there is a document for it. The tools of a table are above it; a right-click offers the
same functions. Point at a symbol to see its name.

![Material movements, grouped by transaction with subtotals](../images/alv-grid.png)

| Task | How to do it |
|---|---|
| Sort | click the heading, again for the opposite direction. `Shift` adds another level |
| Filter | field below the heading. Text filters as you type; for numbers and dates enter “From” and “To”. “Reset filters” shows everything again |
| Group | “Sort and group”, then choose a column under “Group by”. A click on the group collapses it |
| Totals | “Show/hide totals”. With grouping, subtotals are added |
| Columns | “Columns” hides, fixes, and changes width and position. With the mouse: move the heading, drag the edge |
| Export | “Export as CSV” or “Export as Excel file”, with the filtered rows and visible columns, without totals |
| Print | “Print list” prints only this table, with groups and totals |
| Copy | “Copy” takes the current row or the selected block |

**Totals:** amounts are added separately by currency or unit, so that EUR and USD are not mixed. Prices and running balances
get no total.

**Selecting a block (`Ctrl+Y`):** choose a range with the mouse or `Shift` and arrow keys; `Ctrl+C` copies it, for example for
Excel. `Esc` ends the selection.

**Layouts:** your settings only apply while the screen is open. “Layouts” saves columns, sort order, grouping,
filters and totals under a name. With “Default”, a layout applies automatically the next time; “Initial layout” restores the
original. Layouts apply per user, client and table and are stored only on this computer.

**Tables with input fields** offer only columns, block selection and copying. “Add row” adds a row, the cross at the
end of the row removes it. Empty rows are skipped.

### Unsaved entries

If entries would be lost, TALVIX asks first: when you go back from an entry screen, close a session,
log off, reload or close the window. “Keep editing” keeps the entries, “Discard” deletes them. Only `/nex` never asks.

## 5. Messages

Messages appear on the screen and in the status bar. For field errors the cursor jumps to the field. A click on the status bar
shows the full text, the error code, advice and the latest messages since you logged on.

| Sign | Meaning |
|---|---|
| S | done, for example saved or posted |
| I | information |
| W | warning; please read before you continue |
| E | error; the step was not carried out |

These messages can occur anywhere:

| Message | Remedy |
|---|---|
| … is required | fill in the field |
| 6 sessions are already open | close a session, `/o` shows the list |
| unknown transaction code | the code does not exist; check the spelling |
| no authorization for this transaction | ask your administrator for the permission |
| No function has been assigned to … yet | the code is only a placeholder |
| … has been changed in the meantime | go back and reopen the document; your change was not saved |
| No connection to the server | wait briefly and repeat; your entries stay in place |
| The server no longer knows this transaction | choose “Reopen with entries”, see below |

**Connection interrupted:** TALVIX reconnects by itself. For up to two minutes you continue in the same place, and
the document stays locked for you. If an action was under way, the screen then shows whether it was carried out. TALVIX
never repeats an action by itself.

After a longer interruption or a server restart, your entries stay visible. “Reopen with entries” starts the
transaction again and carries them over without saving. If someone has changed the document in the meantime, the old tab stays open for
comparison. Passwords have to be entered again. If the message says that the result of the last action is unknown, first check in the
“Posted” list whether the document already exists.

## 6. Password, screen lock and logging off

“System → Change password” asks for the current password and twice for the new one. Your other sessions end. After five
failed attempts, changing is blocked for 15 minutes. If you log on through your company's logon service, change
the password there.

The automatic lock is off at first. Under “System → Options” choose 1, 5 or 15 minutes without
input. “Session locked” then appears. With your password and “Unlock” you continue in the same place. Reloading
does not lift the lock. It cannot be triggered by hand; lock Windows when you leave your desk or
log off.

“Log Off” at the top right ends the session and closes all your open transactions. TALVIX first names those with unsaved entries.

## 7. Transactions

You need a separate permission for each transaction. All fields, rules and messages are in the linked instructions.
All codes at a glance: [TRANSACTIONS.md](TRANSACTIONS.md).

### Material: `MM01`, `MM02`, `MM03`

**Purpose:** create, change and display articles and services. Details: [material.md](transactions/material.md).

- **Create (`MM01`):** enter description, material type, unit and price, “Save”. Without a material number the system assigns one.
- **Change (`MM02`):** enter the number and `Enter`, or find it with the search field and “Search”. “Block” and “Unblock” take effect immediately.
- **Display (`MM03`):** like changing, but read-only.

| Important field | Note |
|---|---|
| Material type | “Service” has no stock |
| Barcode | optional, needed for scanning; the symbol next to it reads it with the camera |
| Base unit of measure | fixed after the first goods movement, and also while a bill of material, production order or price list uses it |
| Price | proposal for purchase orders **and** sales orders as long as no [price list](#prices-and-discounts-me11-vk11) matches |

| Message | Remedy |
|---|---|
| Material … already exists | choose another number |
| Material … does not exist | check the number or search |
| Material … has goods movements: the base unit of measure … can no longer be changed | create a new material |

### Print labels: `ZLABEL`

**Purpose:** your own barcode stickers for the products you created, in the sizes of common DYMO rolls.
Sizes and details: [material.md](transactions/material.md#print-labels-zlabel).

1. “Print label” in `MM01`, `MM03` or `ZSCAN`, or start `ZLABEL` and scan materials.
2. Choose the size of the roll in the printer, enter the count, “Create labels”.
3. “Print”. In the print dialog, choose the same size and **100 %**.

When scanned, the label leads back to the product. Without a barcode of its own, TALVIX prints the material number as a bar code.

### Prices and discounts: `ME11`, `VK11`

**Purpose:** store prices per material, in general or for one partner, with validity period and quantity scale. `ME11` applies to purchasing,
`VK11` to sales; `ME13` and `VK13` display. Details:
[LOGISTICS-ADVANCED.md](LOGISTICS-ADVANCED.md#pricing-and-discounts).

Documents look for the partner price first, then the general list, then the material price. “Price source” shows which applies. Enter discounts per
item or in the header, as a percentage and as an amount.

### Purchase order: `ME21N`, `ME22N`, `ME23N`

**Purpose:** record what you order from a supplier. Details: [purchase-order.md](transactions/purchase-order.md).

1. In `ME21N` enter the supplier, search with `F4` or create a new one with “Create supplier”.
2. Enter material and quantity; `Enter` fills in the rest. Free text without a material is possible.
3. “Save” and note the number.

![Create purchase order](../images/bestellung-anlegen.png)

`ME22N` changes or reverses, `ME23N` displays and offers the document flow.

| Important field | Note |
|---|---|
| Currency | comes from the supplier; prices are not converted |
| Price | comes from the price list or material; a price you enter yourself is kept |
| Delivery date | empty means document date |

| Message | Remedy |
|---|---|
| Row …: Quantity is required | enter a quantity |
| quantity must not fall below the delivered quantity … | choose a higher quantity |
| Purchase order … cannot be reversed: … goods movements | reverse the invoice and goods receipt first |

### Sales order: `VA01`, `VA02`, `VA03`

**Purpose:** record what a customer has ordered. Details: [sales-order.md](transactions/sales-order.md).

Operation, fields and messages are the same as for the purchase order, with a customer instead of a supplier. There is also the customer reference.
Here too, the price comes from the price list or material.

### Return and credit memo

**Purpose:** take goods back or grant a price reduction. Details:
[LOGISTICS-ADVANCED.md](LOGISTICS-ADVANCED.md#returns-and-credit-memos).

1. In `VA01` choose the order type “Return” or “Credit memo request” and give the billing document.
2. For a return, post the receipt of the goods in `ZRET`. A credit memo moves no goods.
3. Post the credit note in `VF01`. `F-28` applies or refunds it.

This does not exist for suppliers yet.

### Goods receipt: `MIGO`

**Purpose:** accept delivered goods for a purchase order. Details: [logistics.md](transactions/logistics.md).

1. Double-click the purchase order under “Open”, or enter the number and `Enter`.
2. Check the quantity. Partial quantities are allowed; empty or 0 leaves the item out. “Final delivery” closes the rest of the item.
3. “Post”. The document also names the accounting document.

| Message | Remedy |
|---|---|
| Overdelivery is not allowed; open: … | reduce the quantity or first increase the order quantity in `ME22N` |
| Purchase order … is fully delivered | nothing to do |
| Account … is missing | choose “Add standard accounts” in `FB50` |

### Scan goods: `ZSCAN`

**Purpose:** count and post incoming and outgoing goods by barcode, with the phone or a hand-held scanner.
Details: [logistics.md](transactions/logistics.md#scan-goods-zscan). With the phone: [SMARTPHONE.md](SMARTPHONE.md).

![Choose the activity, count, posted document](../images/scannen.png)

1. Choose the activity: receipt or issue, with or without a purchase or sales order.
2. Open the order. The symbol next to the number reads it from the delivery note.
3. Tap “Scan” and hold the codes inside the frame one after the other. Each code counts once; for another piece of the same item, take it away
   briefly and hold it up again. A high tone means counted, a low tone rejected.
4. “Post”. Nothing is saved until then.

**Look up:** a code scanned right in the menu of `ZSCAN` shows the product with price and stock.
**Create:** if the code is unknown, the screen for creating it opens with the barcode filled in. This requires the permission for `MM01`.

**Hand-held scanners (USB, radio, Bluetooth):** plug in and scan; the cursor does not have to be in the field. If no transaction is open, a scan shows
the product. Requirements and help: [hand-held scanners](transactions/logistics.md#hand-held-scanners).

The barcode must be in the material master (`MM01`, `MM02` or [data import](#data-import-zimport)). For boxes, adjust “Quantity per scan”;
the value stays until you change it.

| Message | Remedy |
|---|---|
| The camera only works over HTTPS | “Take photo” or type the code; the [administration](INSTALLATION.md#camera-for-the-barcode-scanner) can fix it permanently |
| The browser has no access to the camera | allow it for this page in the browser settings |
| There is no material for “…” | enter the barcode in `MM02` or create the material |
| only … are open | check “Quantity per scan” and the quantity counted |

### Goods without a purchase or sales order: `MB1C`, `MB1A`

**Purpose:** post goods in (`MB1C`), for example samples or found goods, or out (`MB1A`), for example breakage or own consumption. Both are also in
`ZSCAN`. Details: [logistics.md](transactions/logistics.md#without-a-purchase-or-sales-order-mb1c-mb1a).

Scan or type the material, check the quantity and, for receipts, the price, enter a **reason**, “Post”. The reason is mandatory. To reverse:
“Documents”, open the document, “Reverse”. By default only the role `WAREHOUSE_LEAD` may do this.

### Incoming invoice: `MIRO`

**Purpose:** post the supplier's invoice for the goods delivered. Details: [logistics.md](transactions/logistics.md).

1. Open the purchase order under “Open”. Only what has been delivered can be invoiced.
   If you have an XRechnung or a ZUGFeRD PDF, choose “Read e-invoice” instead: TALVIX fills in the screen and names differences.
2. Enter the supplier's invoice number, check net and tax per item; `Enter` calculates.
3. “Post”.

![Incoming invoice after checking](../images/eingangsrechnung.png)

| Important field | Note |
|---|---|
| Gross invoice amount (check) | optional; if filled in, it must match the total exactly |
| Net per item | can be changed; differences from the goods receipt are posted as a price difference |

| Message | Remedy |
|---|---|
| Invoice amount … does not match the total … | compare amounts and tax codes with the invoice |
| Invoice number … has already been entered as incoming invoice … | the invoice is already posted |

### Goods issue: `VL01N`

**Purpose:** deliver goods for a sales order. Details: [logistics.md](transactions/logistics.md).

Open the order under “Open”, compare quantity and “Stock on hand”, “Post”.

| Message | Remedy |
|---|---|
| insufficient stock; on hand: …, required: … | deliver a partial quantity or post a goods receipt first |
| Sales order … is fully delivered | nothing to do |

### Billing document: `VF01`

**Purpose:** invoice delivered goods to the customer. Details: [logistics.md](transactions/logistics.md).

Open the order under “Open”, check quantity and tax, `Enter` calculates, “Post”. This creates the invoice as a PDF. The field
“Invoice format” adds an XRechnung or turns the PDF into ZUGFeRD. If details of the company or customer are missing, posting still takes place and the
message names them; afterwards choose “Create invoice” in the document. You have to send the file yourself.
Details: [GERMAN-FINANCE.md](GERMAN-FINANCE.md#outgoing-invoice-vf01).

“There is no delivered quantity left to invoice” means: post the goods issue first, or everything has already been invoiced.

### Reversing `MIGO`, `MIRO`, `VL01N` and `VF01`

Open the document by its number or the “Posted” list, “Reverse”, check the reversal date, “Post reversal”. This creates an
offsetting document; the original is kept. Order: first the invoice, then the goods movement. Otherwise “… cannot be
reversed: invoice … followed it” appears.

In `MIRO` and `VF01`, reversed invoices and their reversal documents are missing from the “Posted” list. Set “Reversed documents” to “Show”
and press `Enter` to display them. `MIGO` and `VL01N` always show reversals.

### Document flow (`FLOW`)

**Purpose:** related documents at a glance. “Document flow” is available in displayed purchase and sales orders, in
posted documents and in accounting documents from `FBL3N`. `FLOW` in the command field only works if the screen has this button.

![Document flow of a billing document](../images/belegfluss.png)

At the top is the amount of the document you came from; it is also highlighted in the list. Follow-on documents are indented under
their predecessor. For reversals, the old amount is crossed out, and the reversal document names what it cancels. A click or `Enter`
opens a document for reading; “As table” shows the same documents as a list. If you lack permissions, documents are left out and the screen
points this out. Fully delivered and invoiced orders have the status “Completed”.

### Stock overview: `MMBE`

**Purpose:** what is there, what is on order, what is promised? Details: [logistics.md](transactions/logistics.md#stock).

Without an entry, all materials except services appear. To narrow down, enter a number or description and “Execute”.

![Stock overview](../images/bestandsuebersicht.png)

“Available” is “On hand” minus “Reserved” and can be negative. Reservations do not hold goods back.

### Material movements: `MB51`

**Purpose:** trace all receipts and issues. Enter the period and, if needed, a material, “Execute”. Issues are negative.
A double-click opens the document for reading. How to group by material or transaction is described under
[Lists and tables](#lists-and-tables). “No movements in this selection”: change the period or material.

### Bill of material and production: `CS01`, `CO01`, `CO11N`

**Purpose:** make your own products from components. Details:
[LOGISTICS-ADVANCED.md](LOGISTICS-ADVANCED.md#bills-of-material-and-production).

1. In `CS01` enter the components with quantity and scrap for each product.
2. In `CO01` create a production order with a quantity. Missing components are a warning.
3. In `CO11N` confirm the finished quantity, also in parts. This issues the components and receives the product.

`CS02` and `CO02` change, `CS03` and `CO03` display. TALVIX does not include wages and machine costs. “Account 1320 … is missing”: choose
“Add standard accounts” in `FB50`.

### POS sales: `ZKASSE`

**Purpose:** check and post the sales of a connected point-of-sale system, or import them from a file. TALVIX itself is not a cash register.
Setup, interface and file: [POS.md](POS.md).

When opened, it shows what has not been posted yet, with the reason. Fix the reason, then “Post all open”. “Import file” takes over an export of
the till; the template you can download there shows the layout.

### G/L document: `FB50`

**Purpose:** postings without an order, such as a cash withdrawal. Details: [accounting.md](transactions/accounting.md).

1. Per row enter an account and an amount in debit **or** credit, at least two rows.
2. `Enter` checks. “Document is balanced but not posted yet” means the amounts are right.
3. “Post”.

“Create account” enters a new account. “Create initial chart of accounts” or “Add standard accounts” only appear while
accounts are missing.

| Message | Remedy |
|---|---|
| Item …: account … does not exist | choose the account with `F4` or create it |
| A document needs at least two items | add the offsetting account |
| Debit and credit do not balance: difference … | correct the amounts |

### Account balances: `FBL3N`

**Purpose:** view balances, line items and accounting documents. Details: [accounting.md](transactions/accounting.md#fbl3n-account-balances).

Choose period and currency, “Execute”. A double-click on an account shows the line items, another one the document.

![Account balances](../images/kontensalden.png)

Credit balances are negative. Documents from `FB50` can be undone here with “Reverse” if you also have the permission for `FB50`.
Documents from deliveries and invoices name their origin under “Created by transaction” and can only be reversed there.

By default, reversed documents are hidden if the document and its reversal are within the period and cancel each other exactly. Setting “Reversed
documents” to “Show” displays them. Opening and closing balances are the same in both cases.

### Maintain business partners: `BP`

**Purpose:** change or block customers and suppliers, store address, tax details and payment terms. Choose the role, “Execute”,
double-click, change, “Save”. Payment term and cash discount apply to new invoices; posted ones stay unchanged.

“… has been changed in the meantime”: go back, reopen the partner and repeat the change.

### Open items: `FBL5N` and `FBL1N`

**Purpose:** see who has to pay what by when. `FBL5N` shows customers, `FBL1N` suppliers. Details:
[accounting.md](transactions/accounting.md#fbl5n-and-fbl1n-open-items).

Leave the partner empty for all, choose the key date, “Execute”. Down payments have a minus sign. A double-click opens the document flow.

### Post a payment: `F-28` and `F-53`

**Purpose:** clear open invoices. `F-28` is the incoming payment from the customer, `F-53` the outgoing payment to the
supplier. Details: [accounting.md](transactions/accounting.md#f-28-and-f-53-post-a-payment).

1. Choose the customer or supplier (`F4`), then “Open invoices”.
2. Enter the amounts in the “Payment” column or choose “Clear all”. A smaller amount is a partial payment.
3. Check the cash discount: within the period “Clear all” proposes it, and the tax is corrected too.
4. Check posting date and cash account, “Post”.

Money without an invoice or more than is open? Enter the excess in “Down payment (without invoice)”. Later it appears under “Open
down payments” and is applied to invoices in the “Apply” column. TALVIX does not post VAT on down payments.

The invoice then shows “Paid” and “Open”. Posted incorrectly? Reverse the payment in `FBL3N`, and the invoice is
open again. Paid invoices can only be reversed after that.

| Message | Remedy |
|---|---|
| … has no open invoices in … | check partner and currency |
| payment … exceeds the open amount … | reduce the amount, enter the rest as a down payment |
| the down payment has been applied by document … | reverse the document named first |
| Invoice … has been paid or reversed in the meantime | go back and open it again |

### Dunning run: `F150`

**Purpose:** remind customers of overdue invoices. “Create proposal”, set customers to “No” if needed, “Create dunning
notices”. A double-click opens the letter, “Print” prints it. Details: [accounting.md](transactions/accounting.md#f150-dunning-run).

TALVIX posts no dunning charges or interest and sends nothing.

### Import bank statement: `FF_5`

**Purpose:** post payments from the bank statement. Details: [accounting.md](transactions/accounting.md#ff_5-import-bank-statement).

1. Open the CAMT.053 file (XML) in a text editor, copy everything, paste it, “Import”.
2. Open a transaction with a double-click, check the partner, “Assign”.
3. Check the proposal, “Post”. Nothing is posted without this confirmation.

Post transactions without an invoice, such as fees, with `FB50` and choose “Mark as done without payment”.

### Posting periods: `OB52`

**Purpose:** protect completed months from further postings. Enter the fiscal year, `Enter`, set the status of each month to
locked or open, “Save”. The lock applies to all postings and reversals of the client.

“Posting period … is locked”: choose a posting date in an open month or have the month opened.

### Balance sheet and P&L: `FC10`

**Purpose:** result of a period and assets at the key date per currency. Choose period, key date and currency, “Execute”.
Details: [accounting.md](transactions/accounting.md#fc10-balance-sheet-and-pl).

### Year-end closing: `FAGLGVTR`

**Purpose:** close a finished fiscal year and carry the result forward. Details:
[accounting.md](transactions/accounting.md#faglgvtr-year-end-closing).

1. Lock all twelve months in `OB52`.
2. Enter the fiscal year, “Test run”. Obstacles are listed under “Messages”.
3. Check the figures, “Close year”.

A closed year can only be opened again with “Reopen year”, the most recent first.

### Company, tax and handover: `OBY6`, `FTXP`, `ZDATEV`, `ZGOBD`, `FOTV`

**Purpose:** maintain details for invoices and hand data over to the tax advisor, auditor and tax office. Setup, procedure and limits:
[GERMAN-FINANCE.md](GERMAN-FINANCE.md).

| Code | What you do |
|---|---|
| `OBY6` | enter company, address, tax numbers and bank details. No invoice is complete without them |
| `FTXP` | assign tax codes for DATEV, e-invoices and the advance return |
| `ZDATEV` | set up once and assign accounts, then create the files for DATEV for each period |
| `ZGOBD` | create a ZIP with the data of a period for an audit |
| `FOTV` | determine the advance VAT return. **By default nothing is sent to the tax office**; test mode only checks the structure |

**Attachments:** in `VF01`, `MIRO` and `FBL3N`, “Add attachment” attaches files to posted documents. They cannot be removed.

### Data import: `ZIMPORT`

**Purpose:** import materials, customers, suppliers and opening stocks from CSV or Excel (XLSX). Download the template, fill it in, choose
the file, “Check (test run)”, then “Import”. If the file contains an error, nothing is imported. Details: [IMPORT.md](IMPORT.md).

### Maintain users: `SU01`

**Purpose:** create users, assign roles, block, reset passwords. For administrators only.
Details: [users.md](transactions/users.md).

- **Create:** “Create”, enter the name and the password twice, set roles to “Yes”, “Save”.
- **Change roles:** double-click the user, “Change roles”, choose “Yes” or “No”, “Save”.
- **Block and unblock:** take effect immediately. Blocking ends all sessions of the user.
- **Reset password:** enter the new password twice, “Save”. All sessions of the user end.

After an error message the password fields are empty and must be filled in again.

| Message | Remedy |
|---|---|
| Password: at least … characters | choose a longer password; the default is 8 characters |
| The passwords do not match | fill in both fields again |
| Own user: blocking, removing roles and resetting the password are not possible here | ask another person with administration rights |

You change your own password under “System → Change password”.

## 8. Administration

“Administration” in the toolbar opens the areas for administrators; another click or `F3` closes them. Without permission
the area stays empty and a “no authorization” message appears. There are no confirmation prompts here: “Lock”, “End”, “Revoke” and
“Delete” take effect immediately.

![Roles and permissions](../images/verwaltung-rollen.png)

| Area | Purpose |
|---|---|
| Users | create, lock, unlock; `SU01` offers more functions |
| Roles | create roles, grant permissions, assign roles |
| Clients | create and display clients |
| Sessions | see and end active logons |
| Audit log | trace changes |
| System messages | notices shown briefly to users after they log on |
| API keys | access for other programs |
| Webhooks | notify other systems of events |
| Connectors | read data from other sources |

### Roles

There are ready-made [template roles](transactions/users.md#template-roles) for the usual tasks. To create your own role:

1. Enter a name under “New role”, “Create role”.
2. Choose the role, object type `transaction`, object name for example `MM03`, activity `execute`, then “Grant”. Once per transaction.
3. Choose role and user name, “Assign role”.

The list only shows the number of permissions, not which ones. Taking back a permission or deleting a role is not possible here; you remove the
assignment to a user in `SU01`. Give `*`, permissions on `role` and the role `FULL_ACCESS` only to
administrators: they allow practically everything.

### API keys

Enter name, scopes and validity in days (0 = unlimited), “Create”. The key is shown only once: copy it immediately
and store it safely. `admin` opens the administration interface, `scim` the user synchronization,
`pos` only the [POS interface](POS.md). A key acts
on behalf of the person who created it. It stays valid if that person's password is reset. “Revoke” makes it invalid.

### Webhooks

Enter name and URL, separate events with commas (empty = all), “Create”. “Test” sends a sample. Events are
`user.created`, `user.locked`, `user.unlocked` and `tenant.created`. Actions in `SU01` do not trigger webhooks, and
failed deliveries are not repeated. “Secret env” is the name of an environment variable on the server with the
prefix `TALVIX_CONN_`, not the secret itself.

### Connectors

1. Choose the type. The example configuration is filled in.
2. Adapt name, configuration and, if needed, mapping and interval in minutes (0 = off), “Create connector”.
3. “Test” checks the connection, “Dry run” reads without writing, “Run” really reads the data in. “Runs” shows the log.

Rows read in are stored in a staging area, not directly in materials or documents; they can only be viewed through the
REST interface. Some types in the list are not supported, including Oracle, ODBC, SQLite and IMAP.
Details: [CONNECTOR_API.md](CONNECTOR_API.md).

### Audit log

The view shows the latest 100 entries for the selection. Filters must match exactly; “Actor” is
the user name, upper and lower case do not matter. “Export JSON” and “Export CSV” deliver all entries for the filter. If
an export is interrupted, a message appears and no file is saved.
Logons, failed attempts and the starting of transactions are not recorded.

## 9. Options, scripting and diagnostics

“System → Options” opens all settings. Every change takes effect immediately and applies only to this browser or this app.

![Options](../images/optionen.png)

| Option | Values |
|---|---|
| Theme | System, Light, Dark |
| Accent | Teal, Blue, Orange, Graphite |
| Text size | Small, Normal, Large, Very large |
| Language | Deutsch, English; open screens switch immediately too, your data stays unchanged |
| View after logging on | Start page, Start page without Easy Access, Administration |
| Lock automatically | off, 1, 5, 15 minutes |
| Remember and suggest entries | on or off; “Delete history” removes remembered entries and the command history |
| Record and play scripts | only visible if your administrator allows it |

“Reset” restores the defaults. Language and history stay. “System → User information” shows user,
client and system.

### Scripting

A script repeats entries that you would otherwise make by hand. It is off by default and needs two switches: the administrator
allows it on the server, and you switch it on in the options. “System → Scripts” is then available.

1. Choose “Record” and begin on the start page. The number of steps recorded is shown at the bottom.
2. Start a transaction, fill in fields, trigger a function. Then “Finish recording”.
3. The script appears as text. “Save as file” keeps it; otherwise it is gone after you log off.
4. “Check and play” shows a summary. Only “Play” starts the run.

During the run only “Stop” is available, also with `Esc`. A step already sent is still executed.

**Caution:** a script works with your permissions and posts real documents. Only open files whose origin you know.
Script files contain the values entered.

A run aborts if a different screen appears, the server reports an error or the connection is lost. It never repeats
a posting. After an abort, check what has already been posted. Not possible are confidential fields such as passwords,
user maintenance, the administration and opening list rows. Name, number of steps and result of every run are in the audit log.

The format is JSON. Unknown entries are rejected; at most 200 steps and 64 KB are allowed.

```json
{
  "talvix_script": 1,
  "name": "Create material",
  "steps": [
    { "do": "start", "code": "MM01" },
    { "do": "expect", "screen": "MM01.1" },
    { "do": "set", "field": "description", "value": "Screw" },
    { "do": "press", "code": "SAVE" },
    { "do": "expect", "message": "S" }
  ]
}
```

| Step | Entries | Effect |
|---|---|---|
| `start` | `code` | start a transaction |
| `set` | `field`, `value` | set a field |
| `cell` | `table`, `row` (from 1), `column`, `value` | set a table cell; the row after the last one is created |
| `press` | `code` | trigger a function, such as `ENTER`, `SAVE` or `CANCEL` |
| `expect` | `screen` and/or `message` (`S`, `I`, `W`, `E`) | check the screen or message type; needed after every change of screen |
| `read` | `field` | show the value in the result at the end |
| `pause` | `ms` (at most 10000) | wait |

### Diagnostics file

“Help → Diagnostics file” helps with troubleshooting. You first see the complete content; “Save file” stores it as
`talvix-diagnose.json`. TALVIX sends nothing; you decide who gets the file.

It contains versions of the app and operating system, server address, connection status, response time of the server, your options and
the latest error codes with time. It does not contain passwords, user names, client, field values or documents.

## 10. Limits

TALVIX covers the chain from the order to the paid invoice and does **not** replace **audited accounting software**. No statement is made about
GoBD compliance; there is only a [template for the procedural documentation](GOBD-PROCEDURES.md). Clarify the use with your tax advisor. Missing are:

- VAT on down payments, cash-basis VAT, intra-Community acquisition and § 13b (reverse charge), several cash discount levels, dunning charges, default interest and payment files
- submission of the advance return without your own ERiC and certificate; forms exist for 2026 and 2027
- returns to and credit memos from suppliers
- wages, machine costs and planned costs in production
- import of open items, balances, bills of material and prices
- a direct connection to the bank; bank statements are pasted as CAMT.053
- depreciation, provisions and a balance sheet structure according to the German Commercial Code (HGB)
- approvals, stocktaking, storage locations and batches
- conversion of units and currencies
- sending invoices and documents, forms for purchase order and delivery note
- changing or blocking accounts after they are created
- maintaining tax rates and account determination in the interface; `FTXP` only assigns existing codes

Limits of each step are in the instructions under [Transactions](TRANSACTIONS.md), limits in operation in the
[runbook](RUNBOOK.md#9-known-limits).

## 11. Glossary

| Term | Meaning |
|---|---|
| Account determination | assignment of which step posts to which account |
| Accounting document | entry in accounting, number with year, such as 14/2026 |
| Audit log | record of who changed what |
| Bill of material | components that make up a product |
| Billing document | invoice to the customer |
| Client | self-contained data area, usually one company |
| Connector | connection for reading in external data |
| Credit note | document that reduces a billing document in full or in part |
| Debit and credit | the two sides of a posting; their totals must be equal |
| Document | saved step with a number |
| Document flow | chain of related documents |
| E-invoice | invoice as a structured file: XRechnung (XML) or ZUGFeRD (PDF with XML) |
| GR/IR clearing | intermediate account between goods receipt and invoice; balanced when both are posted |
| Input tax, output tax | tax on purchases, tax on sales |
| Layout | saved view of a table |
| Moving average | stock value divided by quantity; used to value issues |
| Reversal | offsetting document that cancels a posting |
| Role | set of permissions assigned to users |
| Screen | page of a transaction |
| Session | an open transaction with its own tab |
| Transaction | work step with its own code |
| Value help | search for valid values with `F4` |
| Webhook | automatic message to another system |
