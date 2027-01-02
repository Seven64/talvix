# Finance functions for Germany

[Deutsch](../DACH-FINANZEN.md) · **English**

E-invoicing, document archive, DATEV export, auditor export and advance VAT return. Austria and Switzerland have their own
rules and formats. There is nothing specific to them here.

**None of these functions is certified or approved by DATEV, the tax authorities or an auditor.** Agree assignments and
results with your tax advisor before first use.

**Terms:** DATEV is the accounting software most German tax advisors use. GoBD are the German rules for proper electronic
bookkeeping. ELSTER is the online portal of the German tax authorities, ERiC its software library. XRechnung and ZUGFeRD are
German e-invoice formats.

## Runs natively, needs external parts

| Function | Runs natively | Needs external parts | Test status |
|---|---|---|---|
| Invoice as PDF/A-3 | yes | – | own tests; veraPDF checks in CI |
| XRechnung (UBL, CII), ZUGFeRD | create, read, check core rules | delivery channel (e-mail, portal, Peppol) | own tests; CI starts the KoSIT validator |
| Document archive | yes | backup | own tests, `audit-verify` |
| DATEV export | create files | consultant and client number, import at the tax advisor | totals check against the general ledger; **no** import into DATEV checked |
| Auditor export Z3 | ZIP with CSV and `index.xml` | the DTD of the tax authorities if needed | `index.xml` against CSV; **not** read with audit software |
| Advance return: values | yes, 2026 and 2027 forms | – | own tests |
| Advance return: submission | test mode only | ERiC, helper program, certificate, manufacturer ID | contract test with a substitute program; **never** checked with ERiC |

## Setup

1. **`OBY6` company profile:** company, address, VAT ID, tax number, bank details, contact person. For the advance return also
   the 13-digit tax number.
2. **`BP` partners:** address, VAT ID, Leitweg-ID (routing ID of public-sector buyers) or buyer reference, electronic address (otherwise the e-mail applies) and
   personal account. If left empty, it comes from the number range: customers 10000–69999, suppliers 70000–99999.
3. **`FTXP` tax codes:** for each code the DATEV BU key, box of the advance return, category of the e-invoice and reason for exemption.
   `A19`, `A07`, `V19`, `V07` and `V00` are preset. **`A00` “No output tax” deliberately is not**, because exempt, not taxable
   and reverse charge belong in different boxes.
4. **`ZDATEV`:** settings, assign accounts, assign personal accounts.

All these transactions belong to the role `ACCOUNTING_LEAD`.

## Outgoing invoice (`VF01`)

Posting creates a PDF/A-3 and places it in the document archive. The field **Invoice format** adds an XRechnung (XML next to the PDF)
or turns the PDF into ZUGFeRD (profile EN 16931, XML inside the PDF).

- If details are missing, posting still takes place. The message names what is missing. After maintaining it, choose **Create invoice** in the document.
- Each format exists once per invoice. Archived files cannot be replaced.
- Reversal and credit note have type 381 with positive amounts. A reversal invoice follows the format of the original.
- Mandatory fields and calculation rules are checked, not all code lists. TALVIX does not send the files.
- Foreign currency: the tax amount in euros required in Germany is missing on the invoice because TALVIX keeps no exchange rates.

## Incoming invoice (`MIRO`)

**Read e-invoice** accepts XRechnung (UBL, CII) and ZUGFeRD PDF. Then:

1. Look at the check result, amounts and lines, confirm the purchase order number.
2. **Compare with purchase order** fills in the posting screen and names differences in issuer, quantity, unit, price, tax and total.
3. Check and post. Nothing is posted automatically. The original is placed in the document archive unchanged.

Lines are matched by order item, your own article number, then identical description. `MIRO` does not accept credit notes (381).
If the supplier calculates tax per line instead of on the total, the amount can differ by cents. The check total then raises an error.
Limits: 20 MB per file, 10 MB XML, 2000 lines, no document types (DOCTYPE).

## Document archive

Attachments belong to an invoice and accounting document (`VF01`, `MIRO`, `FBL3N`). **Add attachment** also works for posted documents, in `FBL3N`
only with the permission for `FB50`. External files stay unchanged and are not labeled as PDF/A.

The database rejects changes and deletion. The SHA-256 of every file is in the audit log. `server audit-verify` recalculates the audit chain,
compares every file with its logged hash and ends with exit code 1 on a difference.

## DATEV export (`ZDATEV`)

Creates posting batches (category 21), customers/suppliers (16) and account descriptions (20) in EXTF 700 format.

- **If an assignment is missing, there is no file**, but a list.
- The suggestions for the standard charts of accounts SKR03 and SKR04 avoid automatic accounts. The assignment rejects known automatic accounts; the list is not complete.
- Tax is given as a gross posting with a BU key if DATEV can calculate it from that to the cent. Otherwise the export posts directly to the
  tax account and reports the number.
- The document date is the posting date. A different document date and the TALVIX number are in the document information.
- Document field 1 is your own invoice number or the supplier's; characters that are not allowed become “-”.
- Closing entries are left out unless selected. Foreign currency documents are always left out; both are reported.
- If F-28 applies a credit note to an invoice, both are on the same personal account. The balances are correct, but the
  application itself is missing from the batch and is reported; the open items must be cleared by hand in DATEV.
- A batch lies within one fiscal year and has at most 99,999 rows.
- The fourth column of the account descriptions (“long”) has not been checked against an official source.

TALVIX does not prevent repeated output. Every export is in the audit log with period and checksums.

## Auditor export (`ZGOBD`)

A ZIP with 18 CSV files, `index.xml`, `LIESMICH.txt` (read me) and `SHA256SUMS.txt`. Movements follow the posting date, master data is
as of today, the audit log runs from the start of the period until now. Limit: 200 MB.

- `gdpdu-01-09-2004.dtd` is not included because its redistribution has not been clarified. If you have it, enter the path in `TALVIX_GDPDU_DTD`.
- Texts starting with `=`, `+`, `-` or `@` get an apostrophe, otherwise a spreadsheet program would execute them as a formula. The number is in
  `LIESMICH.txt`.
- The archived files themselves are not included, only their list with checksums.

## Advance VAT return (`FOTV`)

Determines the boxes per month or quarter from posted invoices, by posting date (accrual basis). Reversal,
credit note and cash discount reduce the taxable amounts. Taxable amounts are cut to full euros.

**Not included**, add in the ELSTER portal if needed:

- cash-basis VAT, VAT on down payments, permanent extension of the filing deadline (box 39)
- intra-Community acquisition and reverse-charge services received under § 13b (boxes 89, 46, 47, 61, 67, 84, 85)
- documents in foreign currency and manual postings to tax accounts; `FOTV` warns about these
- years other than 2026 and 2027: values yes, XML and submission no

### Test mode

Without setup the transmitter is `MOCK`: it checks the structure and sends nothing. Entries are called “TEST, not filed” in the list, database
and audit log and never count as filed. **Create XML** delivers the file. Its structure
was checked on samples against the official 2026 and 2027 schemas (ERiC documentation 45.2.6.0), but not with ERiC itself. Company name, street and
city are cut to the length the schema allows (45, 30 and 30 characters); a phone number or e-mail address that is too long is left out.

The 2027 form has the same boxes as 2026
([letter of the Federal Ministry of Finance, December 2026](https://www.bundesfinanzministerium.de/Content/DE/Downloads/BMF_Schreiben/Steuerarten/Umsatzsteuer/2026-12-22-vordruckmuster-USt-voranmeldung-2027.html),
III C 3 - S 7344/00039/008/033). The changed rule for boxes 76/80 concerns farmers and foresters; TALVIX does not use these boxes.

### ERiC

TALVIX does not ship ERiC. ERiC and a manufacturer ID are only available after registering with ELSTER.

| Variable | Meaning |
|---|---|
| `TALVIX_ELSTER_PROVIDER` | `mock` (default) or `eric` |
| `TALVIX_ERIC_BRIDGE` | your own helper program that loads ERiC |
| `TALVIX_ERIC_HOME` | ERiC folder, also the working directory of the helper program |
| `TALVIX_ELSTER_CERT` | certificate file |
| `TALVIX_ELSTER_PIN` | PIN of the certificate |
| `TALVIX_ELSTER_HERSTELLER_ID` | five digits |
| `TALVIX_ELSTER_TEST` | only `false` submits for real |

If something is missing, `FOTV` refuses the submission and names the variables. Certificate and PIN apply to the whole server, that is to **all**
clients.

For 2027 the ERiC you use must know the data type `UStVA_2027`. It is included in the documentation of ERiC 45.2.6.0.

The helper program starts without arguments and reads a JSON request from standard input:

```json
{"action": "validate|submit", "data_type": "UStVA_2027", "test": true, "payload": "<base64>", "eric_home": "…",
 "certificate": "…", "pin": "…", "manufacturer_id": "12345"}
```

It answers with `{"ok": true, "ticket": "…", "message": "…"}`. `"rejected": true` means definitely not accepted. Everything else counts as an open
outcome, as do an abort, a 45-second timeout or a missing transfer ticket. The PIN is only in this request, not in
arguments, environment, database or log.

**Open outcome:** TALVIX then does not send again. Check in the ELSTER portal, click the entry in `FOTV` and record the result.
