# Procedural documentation (template)

[Deutsch](../GOBD-VERFAHRENSDOKUMENTATION.md) · **English**

Template according to the GoBD (German rules for proper electronic bookkeeping), section 10.1. **It does not make operation compliant by itself.**
Every company adds its own procedures, has the text checked by its tax advisor and keeps it up to date. Fill in the places marked `[…]`. The
information about the system describes what TALVIX does and applies to the version this file was shipped with.

This translation helps with understanding. For a German tax audit, use the German version.

| | |
|---|---|
| Company | […] |
| Responsible | […] |
| TALVIX version | […] |
| Valid from | […] |
| Date of this documentation | […] |

## 1. General description

- Business activity and locations: […]
- Processes in TALVIX: […] (e.g. purchasing, sales, warehouse, general ledger, payments)
- Upstream and secondary systems (cash register, payroll, online shop, bank): […]
- Tax advisor and data exchange: […]

## 2. User documentation

### 2.1 From business transaction to document

| Step | Transaction | Result | Responsible |
|---|---|---|---|
| Purchase order | `ME21N` | no posting yet | […] |
| Goods receipt | `MIGO` | debit inventory, credit GR/IR clearing | […] |
| Incoming invoice | `MIRO` | debit clearing and input tax, credit payables | […] |
| Sales order | `VA01` | no posting yet | […] |
| Goods issue | `VL01N` | debit cost of goods sold, credit inventory | […] |
| Outgoing invoice | `VF01` | debit receivables, credit revenue and output tax; invoice file | […] |
| Payment | `F-28`, `F-53` | clearing of open invoices, cash discount with tax correction | […] |
| Other posting | `FB50` | document in the general ledger | […] |
| Advance return | `FOTV` | boxes, submission only with your own setup | […] |

`FLOW` and the function “Document flow” show how the documents are related, in both directions.

### 2.2 Receipt and filing of documents

- Paper documents: receipt […], check […], digitization with […], destruction after […]
- Electronic invoices: received through […]. The file must be kept as it arrived.
- Who files them in TALVIX and when: […]

System behavior: e-invoices read in `MIRO` are placed in the archive unchanged when posting. The user adds other files to the
document. **TALVIX does not enforce an attachment** and does not check whether a scan is readable or complete.

### 2.3 Deadlines

Entry of documents within […] days, completion of the period by […], locking in `OB52` by […].

## 3. Technical system documentation

- Server (Go), PostgreSQL database, clients for Windows, macOS and Linux and the browser
- Operation: […] (own server, data center, operator)
- Encryption of the transmission: […]
- Clients (tenants): every table carries the client. The database additionally separates them with row-level security, provided the server runs with a role
  without special rights (`TALVIX_REQUIRE_RLS`).

### 3.1 Immutability

- Accounting documents, invoices, goods movements, payments and attachments cannot be changed or deleted through the application. Triggers in
  the database reject it. Exceptions are status details such as “reversed”.
- The audit log has no such trigger. The application only appends to it; the hash chain makes changes recognizable (3.3).
- Corrections are made with an offsetting document. Original and reversal stay visible and refer to each other.
- Master data can be changed. Every change is in the audit log with its old and new state.
- **Limit:** anyone managing the database as a superuser can bypass triggers. TALVIX does not prevent this, but makes changes to the audit log
  and attachments largely recognizable (3.3). The check does not detect changes made directly to posting lines. Access to the database: […]

### 3.2 Document numbers and time reference

- Accounting documents are numbered consecutively per fiscal year. The number is created in the same database transaction as the document.
- Every document carries document date, posting date, time of entry and user.
- Locked periods (`OB52`) reject postings and reversals.
- Debit and credit must be equal, otherwise nothing is posted.

### 3.3 Log and verification

The audit log records time (UTC), user, action, object and the old and new state. Every entry contains the hash of the previous one. The
SHA-256 of every archived file is in the entry of its document.

`server audit-verify` recalculates the chain and files. Interval: […], responsible: […], evidence: […]

Anyone who recalculates all entries from a certain point or removes the last ones is not detected this way. Regularly keeping the last hash
outside the system helps against this: […]

### 3.4 Interfaces

| Output | Transaction | Evidence |
|---|---|---|
| DATEV files | `ZDATEV` | audit log with period, number, SHA-256 |
| Auditor export | `ZGOBD` | audit log and `SHA256SUMS.txt` in the ZIP |
| Advance return | `FOTV` | record, status and transfer ticket in the database |

Other connectors and imports: […]

## 4. Operating documentation

### 4.1 Access

- Logon with user name and password, optionally through a directory service or single sign-on: […]
- Permissions depend on roles and apply per transaction. Granted and withdrawn by: […]
- Separation of duties: […] TALVIX does not enforce a four-eyes principle for postings.

### 4.2 Data backup

For the procedure see [BACKUP.md](BACKUP.md). Interval: […], target: […], retention: […], last restore test: […]

### 4.3 Retention

- The company defines the periods: […] (books and financial statements, accounting documents, business letters)
- TALVIX does not delete posted documents and attachments, not even after a period has expired. Exports and unused uploads expire after 7 days.
- When changing or switching off the system: […]

### 4.4 Changes to the system

Updates are installed by […], after testing on […]. Versions and dates: […]. After every update: `server audit-verify`.

## 5. Data access by the tax authorities

| Access | Implementation |
|---|---|
| Z1 direct | separate user with a role that contains only display transactions: […] |
| Z2 indirect | evaluation by […] as specified by the auditor |
| Z3 handover | `ZGOBD`, for the content see [GERMAN-FINANCE.md](GERMAN-FINANCE.md#auditor-export-zgobd) |

The export contains personal data and the audit log. Handover to […] on […], encrypted with […].

## 6. Internal control system

| Control | Frequency | Responsible | Evidence |
|---|---|---|---|
| Reconcile open items (`FBL5N`, `FBL1N`) | […] | […] | […] |
| Check the GR/IR clearing account | […] | […] | […] |
| Reconcile the bank with the bank statement | […] | […] | […] |
| Reconcile tax accounts with the advance return | […] | […] | […] |
| Check user permissions | […] | […] | […] |
| `audit-verify` and backup log | […] | […] | […] |

## 7. Change history

| Date | Version | Change | Approval |
|---|---|---|---|
| […] | […] | […] | […] |
