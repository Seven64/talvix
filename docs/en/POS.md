# Connecting a point-of-sale system

[Deutsch](../KASSE.md) · **English**

TALVIX takes over the sales of an existing point-of-sale (POS) system, posts them and updates the stock. There are two ways: an interface
that the POS system calls itself, and a file to read in `ZKASSE`.

> **TALVIX is not a cash register.** Receipts, individual records, the cash book and the German technical security device (TSE) stay with the
> POS system, and so does their retention. The process has not been reviewed for tax purposes: agree it with your tax advisor first.

There is no ready-made add-on for particular tills. Any POS system with an interface or a CSV export can be connected.

## What TALVIX posts

Each receipt is posted completely or not at all.

| Part of the receipt | Posting |
|---|---|
| Cash payment | to account 1010 “Kasse” (purpose `POS_CASH`) |
| Card payment | to account 1030 “Kartenzahlungen unterwegs” (purpose `POS_CARD`) until the money is in the bank |
| Revenue and VAT | taken out of the gross amount per tax rate, with the codes `A19`, `A07` and `A00` |
| Goods sold | goods issue at moving average |
| Goods returned (negative quantity) | goods receipt at moving average |

Lines without a code are sales without goods, such as carrier bags, deposits or a discount. This way a whole daily closing can be sent as one
“receipt” with one line per tax rate; the stock then does not change. The currency is always EUR.

## Set up

1. **Permissions:** the roles `ACCOUNTING` and `ACCOUNTING_LEAD` of new clients have `ZKASSE`. In existing clients, grant it by hand after the
   update: [permissions after the update](INSTALLATION.md#permissions-after-the-update).
2. **Accounts:** if account 1030 is missing, use “Add standard accounts” in `FB50`.
3. **Material:** the code on the receipt must exist in TALVIX as a barcode or material number.
4. Create a key for the interface:
   1. Under “Administration → Roles”, create two roles: `KASSE` with `transaction` / `ZKASSE` / `execute`, and `API_KEY` with
      `apikey` / `*` / `create`.
   2. In `SU01`, create a separate user per till and give it both roles.
   3. Log on as this user, create a key with the scope `pos` under “Administration → API keys” and enter it in the POS system. It is shown only once.
   4. Take the role `API_KEY` away from the user in `SU01`. The key stays valid.

The key acts on behalf of this user, which is also what the audit log shows. With the scope `pos` alone it reaches only the three calls below.
If it is lost: “Revoke”. If the user is locked, the key stops working too. Connect to the server over HTTPS only.

## Interface

All calls use `Authorization: Bearer <key>`. Amounts and quantities use a point as decimal separator, as a number or as text.

### Send a sale

`POST /api/v1/pos/sales`

```json
{
  "register": "KASSE1",
  "receipt": "4711",
  "date": "2026-12-24",
  "lines": [
    { "code": "4006381333931", "description": "Highlighter", "quantity": 2, "gross": 5.00, "tax_rate": 19 },
    { "code": "", "description": "Carrier bag", "quantity": 1, "gross": 0.50, "tax_rate": 19 }
  ],
  "payments": [{ "method": "cash", "amount": 5.50 }]
}
```

| Field | Rule |
|---|---|
| `register`, `receipt` | mandatory, at most 20 and 40 characters. Unique together: if the till starts at 1 again, include the year in the number |
| `date` | day of sale, not in the future; it is also the posting date |
| `currency` | may be omitted, otherwise `EUR` |
| `lines` | 1 to 500. `code` and `description` may be omitted |
| `quantity` | in the base unit of measure, at most 3 decimal places, not 0; negative for returns |
| `gross` | amount of the whole line including tax, after discount; negative for returns |
| `tax_rate` | percent; an output tax code for it must exist |
| `payments` | `cash` or `card`. The total must equal the total of the lines: amount paid without change |

Response:

```json
{ "register": "KASSE1", "receipt": "4711", "status": "POSTED", "message": "", "gl_document": "6/2026" }
```

| HTTP | Meaning | What the POS system should do |
|---|---|---|
| 201 | newly saved | done |
| 200 | already there; an open sale was tried again | done |
| 400 | no valid JSON or an unknown field | correct the program |
| 401, 403 | key invalid, scope `pos` or permission for `ZKASSE` missing | check key and role |
| 409 | a different sale is stored under this number | check the number range, do not repeat |
| 422 | the sale is wrong in itself, `message` gives the reason; nothing saved | correct the sale |
| 5xx, no response | unclear | send the same sale again, unchanged |

**Repeating is always safe.** The same sale is posted only once. `status` is `POSTED`, `OPEN` (saved, waiting to be sorted out), `REVERSED` or
`DISCARDED`. With `OPEN`, too, TALVIX has the sale safely; accounting deals with the rest. The reason in `message` is then always in German.

Try it in PowerShell:

```powershell
$sale = '{"register":"TEST","receipt":"1","date":"2026-12-24","lines":[{"description":"Test","quantity":1,"gross":1.19,"tax_rate":19}],"payments":[{"method":"cash","amount":1.19}]}'
Invoke-RestMethod https://erp.example.com/api/v1/pos/sales -Method Post -ContentType application/json -Headers @{ Authorization = "Bearer $env:TALVIX_KEY" } -Body $sale
```

This really posts. Reverse it in `ZKASSE` afterwards or use a test client.

### Query a sale

`GET /api/v1/pos/sales?register=KASSE1&receipt=4711` returns the same response, 404 means: not known.

### Fetch products

`GET /api/v1/pos/products?limit=500` returns the materials that are not blocked, for the product list of the till:

```json
{ "products": [{ "number": "1000001", "barcode": "4006381333931", "description": "Highlighter", "unit": "ST", "net_price": "2.10", "stock": "48.000" }], "next": "1000001" }
```

If `next` is not empty, continue with `&after=<next>`. `net_price` is the general sales price **without tax** from `VK11`, otherwise the price from
the material master, and `null` without a price in EUR. The till sets the shelf price including tax. `stock` is `null` for services.

## Import a file

Without the interface: export the sales from the till and upload them in `ZKASSE` with “Import file” (CSV or XLSX). “Template” creates a sample.
The column names are German in every language.

```text
Kasse;Bon;Datum;Code;Bezeichnung;Menge;Brutto;Steuersatz;Zahlart
KASSE1;4711;24.12.2026;4006381333931;Textmarker;2;5,00;19;BAR
KASSE1;4711;24.12.2026;;Tragetasche;1;0,50;19;BAR
KASSE1;4712;24.12.2026;1000001;Rückgabe;-1;-9,98;19;KARTE
```

- One row per item. The same till (`Kasse`) and the same receipt (`Bon`) belong together, even if part is paid in cash (`BAR`) and part by card (`KARTE`).
- At most 500 receipts per file. If a row contains an error, **nothing** is taken over; the message names the row.
- Receipts already known are skipped. Reading the same file twice therefore does no harm.

## Sort out open sales (`ZKASSE`)

When opened, `ZKASSE` shows what has not been posted yet, with the reason in “Note”.

| Note | Remedy |
|---|---|
| Material is missing or unknown | enter the barcode in `MM02` or create the material |
| Insufficient stock | post a goods receipt |
| No output tax code for … % | check the tax rate in the POS system |
| Posting period is locked | open it in `OB52` |
| Account … is missing | “Add standard accounts” in `FB50` |

Then open the receipt and “Post”, or “Post all open”.

- **Discard** puts away an open sale that is not to be posted. The reason is mandatory, and it cannot be undone.
- **Reverse** creates offsetting documents for the posting and the goods movements. The receipt stays stored and is not posted again under the
  same number.

Check regularly: the “Open” list should be empty, and the daily total has to match the closing of the till.

## Money from the card to the bank

When the card provider pays out, post it in `FB50`: bank as debit, account 1030 as credit, fees to an expense account as debit. `FB50` also posts
cash paid from the till into the bank.

`ZDATEV` and `ZGOBD` include the POS sales. In the auditor export they are in `kassenumsaetze.csv`, `kassenpositionen.csv`,
`kassenzahlungen.csv` and `kassensteuern.csv`. This does not replace the export of the POS system itself.

## Limits

- EUR only, cash and card only. Do not post vouchers, tips and down payments through the interface; clarify them with your tax advisor.
- Receipts have no customer: no invoice, no open items.
- The till calls TALVIX, not the other way round. TALVIX does not send prices and products by itself.
- Not tried with a real POS system, only with simulated calls.
