# Data import (ZIMPORT)

[Deutsch](../IMPORT.md) · **English**

`ZIMPORT` (own code `SY.IMP.010`) imports materials, customers, suppliers and
opening stocks from CSV or XLSX. The template role `ACCOUNTING_LEAD` contains the permission;
existing clients grant it themselves.

## Procedure

1. Choose the data type and get the matching CSV file with **Download template**. The
   second row is an example and must be replaced.
2. Choose the file and decide what happens with keys that already exist: report as
   an error or skip. Nothing is ever overwritten.
3. **Check (test run)** saves no master data and posts nothing. The log lists
   error, warning, new or existing for each row, on the screen (at most 500 rows,
   errors first) and in full as CSV.
4. **Import** only appears after a test run without errors. The file is recognized by
   its SHA-256 checksum and checked once more. If the result differs from the
   test run, for example because someone has created the same number in the meantime, nothing is
   imported. It is all or nothing.

The same checks apply as in MM01 and BP. Every record created is listed individually
in the audit log, plus one entry for the import with file name and checksum.

## File format

| | |
|---|---|
| CSV | UTF-8 with or without BOM, or Windows-1252; separator `;` `,` tab or `\|`, detected from the first row |
| XLSX | first worksheet; for formulas, the stored value. XLS is not read |
| Header row | mandatory. German name from the template or technical name, any order, unknown columns are an error |
| Numbers | `1234,5`, `1234.5` or `1.234,50`. `1.234` in a CSV file is taken as a decimal number and produces a warning |
| Selection fields | key (`RAW`) or German text (`Rohstoff`) |

Limits: 20 MB per file, 10,000 data rows, 60 columns, 5,000 characters per field; for XLSX
additionally 64 MB unpacked per part, 32 MB of text and 1,000 entries in the archive. DTDs and
error values such as `#REF!` are rejected.

Spreadsheet programs remove leading zeros from numbers. In XLSX, format numbers such as `000123`
as text.

## Data types

**Materials:** material number, description and material type are mandatory. Without an entry,
the unit `ST` (piece), the currency `EUR` and the weight unit `KG` apply. The column
`Barcode` is optional; a code may only appear once. Format it as text in Excel,
otherwise leading zeros are lost and long codes are rounded.

**Customers and suppliers:** number and name are mandatory. The number comes from the file;
the number range is raised above the highest number imported (up to nine digits).
The import assigns an empty personal account itself; one that is given must be free and within
the range (customers 10000–69999, suppliers 70000–99999).

**Opening stocks:** material number, quantity in the base unit of measure and the total value
(not the price per unit). One movement per currency is posted on the posting date given:
inventory against the *opening balance account* (account determination `OPENING`, default 3090).
This is only allowed for materials without any goods movement. The interface has no reversal for
opening stock; corrections are made with normal movements.

Open items, G/L account balances, bills of material and price lists cannot be imported.
