# Transactions

[Deutsch](../TRANSACTIONS.md) · **English**

**As of:** 2026-12-26, version 0.7.0. All transactions with their instructions. Basics of operation:
[user manual](USER-MANUAL.md).

## Overview

Every transaction starts with its code or TALVIX's own code. “Roles” names the [template roles](transactions/users.md#template-roles)
that contain the permission; “–” means: no template role, only `FULL_ACCESS` or a role of your own.

### Purchasing

| Code | Own code | Task | Roles | Instructions |
|---|---|---|---|---|
| `ME21N` | `MM.PUR.010` | Create purchase order | `PURCHASING` | [purchase-order.md](transactions/purchase-order.md) |
| `ME22N` | `MM.PUR.020` | Change or reverse purchase order, close remaining quantities | `PURCHASING` | [purchase-order.md](transactions/purchase-order.md) |
| `ME23N` | `MM.PUR.030` | Display purchase order | `PURCHASING`, `WAREHOUSE`, `WAREHOUSE_LEAD`, `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [purchase-order.md](transactions/purchase-order.md) |
| `ME11` | `MM.PRS.010` | Maintain purchase prices | `PURCHASING` | [Prices](LOGISTICS-ADVANCED.md#pricing-and-discounts) |
| `ME13` | `MM.PRS.030` | Display purchase prices | `PURCHASING`, `DISPLAY` | [Prices](LOGISTICS-ADVANCED.md#pricing-and-discounts) |

### Sales

| Code | Own code | Task | Roles | Instructions |
|---|---|---|---|---|
| `VA01` | `SD.AUF.010` | Create sales order, return or credit memo request | `SALES` | [sales-order.md](transactions/sales-order.md) |
| `VA02` | `SD.AUF.020` | Change or reverse sales order, close remaining quantities | `SALES` | [sales-order.md](transactions/sales-order.md) |
| `VA03` | `SD.AUF.030` | Display sales order | `SALES`, `WAREHOUSE`, `WAREHOUSE_LEAD`, `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [sales-order.md](transactions/sales-order.md) |
| `VL01N` | `SD.LIE.010` | Goods issue for sales order | `WAREHOUSE`, `WAREHOUSE_LEAD` | [logistics.md](transactions/logistics.md) |
| `VF01` | `SD.FAK.010` | Billing document and credit note, PDF, XRechnung, ZUGFeRD | `SALES` | [logistics.md](transactions/logistics.md) |
| `ZRET` | `SD.RET.010` | Return receipt | `WAREHOUSE`, `WAREHOUSE_LEAD` | [Returns](LOGISTICS-ADVANCED.md#returns-and-credit-memos) |
| `VK11` | `SD.PRS.010` | Maintain sales prices | `SALES` | [Prices](LOGISTICS-ADVANCED.md#pricing-and-discounts) |
| `VK13` | `SD.PRS.030` | Display sales prices | `SALES`, `DISPLAY` | [Prices](LOGISTICS-ADVANCED.md#pricing-and-discounts) |
| `ZKASSE` | `SD.KAS.010` | Import, check and post sales of the point-of-sale system | `ACCOUNTING`, `ACCOUNTING_LEAD` | [POS.md](POS.md) |

### Material and stock

| Code | Own code | Task | Roles | Instructions |
|---|---|---|---|---|
| `MM01` | `MM.MAT.010` | Create material | `PURCHASING` | [material.md](transactions/material.md) |
| `MM02` | `MM.MAT.020` | Change or block material | `PURCHASING` | [material.md](transactions/material.md) |
| `MM03` | `MM.MAT.030` | Display material | `PURCHASING`, `SALES`, `WAREHOUSE`, `WAREHOUSE_LEAD`, `DISPLAY`, `PRODUCTION` | [material.md](transactions/material.md) |
| `ZLABEL` | `MM.MAT.040` | Print barcode labels, DYMO sizes | `PURCHASING`, `WAREHOUSE`, `WAREHOUSE_LEAD` | [material.md](transactions/material.md#print-labels-zlabel) |
| `MIGO` | `MM.BEW.010` | Goods receipt for purchase order | `WAREHOUSE`, `WAREHOUSE_LEAD` | [logistics.md](transactions/logistics.md) |
| `ZSCAN` | `MM.BEW.030` | Scan goods: receipt and issue by barcode, look up and create products | `WAREHOUSE`, `WAREHOUSE_LEAD` | [logistics.md](transactions/logistics.md#scan-goods-zscan) |
| `MB1C` | `MM.BEW.040` | Goods receipt without purchase order | `WAREHOUSE_LEAD` | [logistics.md](transactions/logistics.md#without-a-purchase-or-sales-order-mb1c-mb1a) |
| `MB1A` | `MM.BEW.050` | Goods issue without order | `WAREHOUSE_LEAD` | [logistics.md](transactions/logistics.md#without-a-purchase-or-sales-order-mb1c-mb1a) |
| `MMBE` | `MM.BST.010` | Stock overview | `PURCHASING`, `SALES`, `WAREHOUSE`, `WAREHOUSE_LEAD`, `DISPLAY`, `PRODUCTION` | [logistics.md](transactions/logistics.md) |
| `MB51` | `MM.BEW.020` | Material movements | `PURCHASING`, `WAREHOUSE`, `WAREHOUSE_LEAD`, `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY`, `PRODUCTION` | [logistics.md](transactions/logistics.md) |

### Production

| Code | Own code | Task | Roles | Instructions |
|---|---|---|---|---|
| `CS01` | `PP.STL.010` | Create bill of material | `PRODUCTION` | [Production](LOGISTICS-ADVANCED.md#bills-of-material-and-production) |
| `CS02` | `PP.STL.020` | Change bill of material | `PRODUCTION` | [Production](LOGISTICS-ADVANCED.md#bills-of-material-and-production) |
| `CS03` | `PP.STL.030` | Display bill of material | `DISPLAY`, `PRODUCTION` | [Production](LOGISTICS-ADVANCED.md#bills-of-material-and-production) |
| `CO01` | `PP.AUF.010` | Create production order | `PRODUCTION` | [Production](LOGISTICS-ADVANCED.md#bills-of-material-and-production) |
| `CO02` | `PP.AUF.020` | Change, complete or reverse production order | `PRODUCTION` | [Production](LOGISTICS-ADVANCED.md#bills-of-material-and-production) |
| `CO03` | `PP.AUF.030` | Display production order | `DISPLAY`, `PRODUCTION` | [Production](LOGISTICS-ADVANCED.md#bills-of-material-and-production) |
| `CO11N` | `PP.RUE.010` | Confirm production, reverse confirmation | `PRODUCTION` | [Production](LOGISTICS-ADVANCED.md#bills-of-material-and-production) |

### Accounting

| Code | Own code | Task | Roles | Instructions |
|---|---|---|---|---|
| `FB50` | `FI.BEL.010` | Post G/L document, create accounts | `ACCOUNTING`, `ACCOUNTING_LEAD` | [accounting.md](transactions/accounting.md) |
| `FBL3N` | `FI.KTO.010` | Account balances, line items, reversal | `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [accounting.md](transactions/accounting.md) |
| `MIRO` | `FI.REC.010` | Incoming invoice for purchase order, read e-invoice | `ACCOUNTING`, `ACCOUNTING_LEAD` | [logistics.md](transactions/logistics.md) |
| `FBL5N` | `FI.OPS.010` | Customer open items | `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [accounting.md](transactions/accounting.md) |
| `FBL1N` | `FI.OPS.020` | Supplier open items | `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [accounting.md](transactions/accounting.md) |
| `F-28` | `FI.ZAH.010` | Incoming payment with cash discount and down payment | `ACCOUNTING`, `ACCOUNTING_LEAD` | [accounting.md](transactions/accounting.md) |
| `F-53` | `FI.ZAH.020` | Outgoing payment with cash discount and down payment | `ACCOUNTING`, `ACCOUNTING_LEAD` | [accounting.md](transactions/accounting.md) |
| `F150` | `FI.MAH.010` | Dunning run | `ACCOUNTING`, `ACCOUNTING_LEAD` | [accounting.md](transactions/accounting.md) |
| `FF_5` | `FI.BNK.010` | Import and assign bank statement | `ACCOUNTING`, `ACCOUNTING_LEAD` | [accounting.md](transactions/accounting.md) |
| `OB52` | `FI.PER.010` | Lock and open posting periods | `ACCOUNTING_LEAD` | [accounting.md](transactions/accounting.md) |
| `FC10` | `FI.BIL.010` | Balance sheet and profit and loss statement | `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [accounting.md](transactions/accounting.md) |
| `FAGLGVTR` | `FI.ABS.010` | Year-end closing | `ACCOUNTING_LEAD` | [accounting.md](transactions/accounting.md) |

### Tax and handover

| Code | Own code | Task | Roles | Instructions |
|---|---|---|---|---|
| `FTXP` | `FI.STK.010` | Assign tax codes for DATEV, e-invoice and advance return | `ACCOUNTING_LEAD` | [Setup](GERMAN-FINANCE.md#setup) |
| `ZDATEV` | `FI.DAT.010` | DATEV export | `ACCOUNTING_LEAD` | [DATEV export](GERMAN-FINANCE.md#datev-export-zdatev) |
| `ZGOBD` | `FI.PRF.010` | Auditor export (Z3) | `ACCOUNTING_LEAD` | [Auditor export](GERMAN-FINANCE.md#auditor-export-zgobd) |
| `FOTV` | `FI.UST.010` | Advance VAT return | `ACCOUNTING_LEAD` | [Advance return](GERMAN-FINANCE.md#advance-vat-return-fotv) |

### Administration

| Code | Own code | Task | Roles | Instructions |
|---|---|---|---|---|
| `BP` | `MD.PAR.010` | Maintain business partners and payment terms | `ACCOUNTING`, `ACCOUNTING_LEAD` | [accounting.md](transactions/accounting.md) |
| `OBY6` | `MD.FIR.010` | Maintain company profile | `ACCOUNTING_LEAD` | [Setup](GERMAN-FINANCE.md#setup) |
| `ZIMPORT` | `SY.IMP.010` | Data import from CSV and XLSX | `ACCOUNTING_LEAD` | [IMPORT.md](IMPORT.md) |
| `SU01` | `SY.BEN.010` | Maintain users | – | [users.md](transactions/users.md) |

Every code needs the permission `transaction/<code> execute`. Administrators grant permissions under “Administration → Roles”.
Existing clients do not receive new permissions automatically: [Permissions after the update](INSTALLATION.md#permissions-after-the-update).
What TALVIX does not cover functionally is listed in the [user manual](USER-MANUAL.md#10-limits).

## Keys on all screens

| Key | Effect |
|---|---|
| Enter in a field | check and complete, saves nothing |
| `Ctrl+S` | save or post |
| Double-click on a row | open the row |
| `F4` | value help |
| `F3` | back one screen; on the first screen, end the transaction |
| `F12` | end the transaction, save nothing |

The app asks before unsaved entries are lost. Number fields accept `1234,5`, `1234.5` or `1.234,50`.
