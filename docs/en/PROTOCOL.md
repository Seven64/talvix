# Protocol

[Deutsch](../PROTOCOL.md) · **English**

**As of:** 2026-12-26, version 0.7.0. For integrators: how your own client talks to the TALVIX server.

| Interface | Address | Purpose |
|---|---|---|
| WebSocket | `/ws` | dialogs: start transactions, fill in screens, post documents |
| REST | `/api/v1`, `/scim/v2/Users` | logon, administration, audit log, connectors, files, POS |

The server is authoritative: it checks permissions, locks and entries itself on every action. For remote access always use `wss` and `https`
([TLS](INSTALLATION.md#tls-and-domain)).

## WebSocket

Every message is a JSON object of at most 1 MiB. The client assigns `req_id`; the response carries the same one.

```json
{ "op": "txn.start", "req_id": "1", "channel": "dialog", "payload": { "action_code": "MM01" } }
{ "op": "response", "req_id": "1", "payload": { "txn_id": "…", "screen": { } } }
{ "op": "error", "req_id": "1", "error": { "code": "LOCK_CONFLICT", "message": "…" } }
```

| `op` | Purpose |
|---|---|
| `auth.login`, `auth.logout` | log the connection on, end the session |
| `session.language` | switch the language |
| `txn.catalog` | list transactions that can be started |
| `txn.start`, `txn.end` | start a transaction, end and unlock it |
| `txn.resume` | continue open transactions after a lost connection |
| `screen.input`, `screen.render` | send entries, fetch the screen again |
| `valuehelp.query` | values for a field of the screen |
| `script.start`, `script.end` | register and complete a script run |
| `admin.create_user`, `admin.lock_user` | create, lock and unlock users |

`list.render` and `list.action` are reserved and return no data.

### Rules

- The token is never in the address but in the first message. Foreign browser origins must be in `TALVIX_ALLOWED_ORIGINS`; the server's own address is always allowed.
- Logon within 5 s: `auth.login` with `{ "token": "…", "language": "de" }`, response `auth.ok` with
  `{ "scripting": false }` (switch `TALVIX_UI_SCRIPTING`).
- Language: `de` (default) or `en`, per connection. `session.language` with `{ "language": "en" }` switches; after that,
  `screen.render` with `txn_id` returns every open screen in the new language. All fixed texts are translated, never
  entries and master data. HTTP responses follow `Accept-Language`.
- Numbers: fields and columns of type `DEC` accept only non-negative numbers (`1234,5`, `1234.5`, `1.234,50`, at most
  `decimals` decimal places), `NUMC` digits only. The server checks this independently of the client.
- The server pings every 30 s and disconnects after 60 s without a sign of life. An operation may take 30 s.
- Token and account status are checked on every operation.
- `txn.start` returns the `txn_id`. `screen.input` uses it; without it, the one started last applies.
  Unknown IDs result in `TXN_NOT_ACTIVE`; at most 50 transactions per connection are open (`TXN_LIMIT`).
- `txn.catalog` (without payload) returns `{ "items": [{ "code", "alias", "title", "group" }], "familiar": true }`, only
  transactions with the permission `transaction/<code>/execute`. `code` is displayed, `alias` is the other code that can be started.
- `txn.start` accepts familiar short codes and TALVIX's own codes. With `TALVIX_FAMILIAR_CODES=false`, `alias` is empty, short codes
  result in `TXN_UNKNOWN_CODE` and screen IDs carry the own code. Permissions always depend on the registered short code.
- Unknown codes result in `TXN_UNKNOWN_CODE`, known ones without permission in `AUTHZ_DENIED`. A code is known if it has a program
  or an authorization object `transaction/<code>` created in the client.
- `txn.end` with `{ "txn_id": "…" }` ends and unlocks, also repeatedly without an error and also for waiting transactions
  of the same session.
- The OK codes `CANCEL`, `F12`, `EXIT`, `/N`, `/NEX` also end the transaction; the response contains
  `"navigate": { "action": "back" }`. `BACK` and `F3` go back one screen and only end the transaction on the first one.
- `screen.input` carries `field_values`, for editable tables `table_control_data: { "name": [["cell", …], …] }`
  (all rows, column order) and for `PICK` `pick: { "table": "…", "row": 0 }` (index according to the server).
- A screen field with `scan` offers the camera: `fill` only fills the field, `enter` then sends `ENTER`, `series` sends `ENTER` after
  every code and keeps reading. At most one field per screen has `series`. A hand-held scanner does not need this, it types.
- Operating errors are not protocol errors: the response is the same screen with the entries and a message of type `E`.
- `valuehelp.query` with `{ "txn_id", "name", "query" }` returns `{ "values": [{ "value", "text" }] }`, at most 100.
  Only helps of the current screen are allowed, otherwise `TXN_REJECTED`.
- `step` counts the dialog steps carried out. `txn.start` returns 0, every response to `screen.input` the new count.
  If the client sends `step` in `screen.input` and it differs, the server carries out nothing: `TXN_OUT_OF_SYNC`.
- Lost connection: open transactions including locks wait 2 minutes for their session, at most 50 per user
  (the oldest gives way) and 2000 per server. `txn.resume` with `{ "txn_ids": ["…"] }` returns
  `{ "txns": [{ "txn_id", "screen", "step" }], "missing": ["…"] }`. Client, user and session must match,
  otherwise the ID is in `missing`. If a connection whose loss went unnoticed still holds the transaction, it is disconnected.
- The client never repeats by itself. Same `step`: the last action did not arrive. Higher `step`: it was
  carried out, and the screen returned applies. In `missing`: the result is unknown and must be checked by the user.
- Transactions end immediately when the client closes with code 1000 or 1001, on `auth.logout`, with an invalid
  session and when the server shuts down. The session itself stays valid after disconnecting.
- UI scripting plays back entries through `txn.start` and `screen.input`, with the permissions, locks and checks of the user.
  `script.start` with `{ "name", "steps" }` (name up to 80 printable characters, 1 to 200 steps) returns `{ "run_id" }`;
  `script.end` takes `{ "run_id", "result", "steps_done" }` with `done`, `stopped` or `failed`. Both write to the audit log
  (`script_start`, `script_end`), never field values; if the connection ends during the run, the server enters `disconnected`.
  Without the switch: `SCRIPT_DISABLED`. One run per connection (`SCRIPT_RUNNING`). During a run, `SU01` and `admin.*` result in
  `SCRIPT_FORBIDDEN`. The server cannot distinguish entries from a script that reports no run from manual entries.
- `admin.lock_user` locks, `"lock": false` unlocks. In both cases deleted users result in
  `CONFLICT_USER_DELETED`, through REST (`/admin/users/{id}/lock` and `/unlock`) with status 409.

## REST

REST is under `/api/v1` (plus `/scim/v2/Users`). Errors: `{ "code", "message", "type" }`. Examples:
`CONFLICT_DUPLICATE` (409), `MFA_ALREADY_ENABLED` (409), `VALIDATION_INVALID_VALUE` and `VALIDATION_SECRET_ENV` (400)
and `AUTHZ_SESSION_REQUIRED` (MFA administration and password change not by API key).

- `POST /auth/password` with `{ "current_password", "new_password" }` changes your own password and ends all other
  sessions of the user; response `{ "status": "password_changed" }`. Errors: `VALIDATION_REQUIRED` and
  `VALIDATION_PASSWORD_POLICY` (400), `AUTHN_INVALID_CREDENTIALS` (401), `AUTHZ_EXTERNAL_USER` (403, account from OIDC, LDAP
  or SCIM without a local password), `RATE_LIMITED` (429, after 5 attempts in 15 minutes per user).
- `GET /admin/audit` and `/admin/audit/export` return the user name for `actor` in `actor_name` (CSV: last column).
  The filter `actor` accepts a user name or ID. The export has no upper limit; if it fails on the way, the
  server aborts the connection instead of delivering a shortened file.

`server/proto/openapi.yaml` so far only describes health, logon, user creation, files and POS. There is no OData.

### Files

Files go through REST, not through the WebSocket. The upload returns an `id`; it is the value of the file field in `screen.input`.

| Call | Purpose |
|---|---|
| `POST /files?code=ZIMPORT&name=customers.csv` | upload a file. The body is the raw content, not a form |
| `GET /files/{id}` | download a file |

- **Upload:** `code` is the transaction the file is intended for, as a short code or own code. `transaction/<code>`
  `execute` is required. At most 20 MiB. `name` is cleaned and shortened, paths are dropped. Response 201:
  `{ "id", "name", "mime", "size", "sha256" }`; for uploads, `mime` is always `application/octet-stream`.
- **Download:** the response is always an attachment (`Content-Disposition: attachment`) with a restrictive `Content-Security-Policy`.
- Uploaded files and files created by transactions expire after 7 days, files in the document archive do not. Only the person who
  uploaded a file can see it.

| Status | Code | Cause |
|---|---|---|
| 400 | `VALIDATION_REQUIRED` | `code` is missing or unknown |
| 400 | `FILE_EMPTY`, `VALIDATION_INVALID_BODY` | empty file, content not readable |
| 401 | `AUTHN_*` | not logged on |
| 403 | `AUTHZ_DENIED` | permission for the transaction is missing (upload only) |
| 404 | `NOT_FOUND` | file is missing, has expired, belongs to another client or the permission is missing; the download does not distinguish these |
| 413 | `FILE_TOO_LARGE` | more than 20 MiB |

### POS

`POST /pos/sales`, `GET /pos/sales` and `GET /pos/products` connect a point-of-sale system: [POS.md](POS.md#interface). They need
`transaction/ZKASSE` `execute`, and API keys also the scope `pos`. A key that only has `pos` receives 403 `AUTHZ_API_KEY_SCOPE` on all other
paths. Errors of their own: `POS_RECEIPT_CONFLICT` (409) and `POS_INVALID_SALE` (422).

## Error codes

| Prefix | Meaning |
|---|---|
| `AUTHN_*` | not logged on, token invalid or expired, second factor needed |
| `AUTHZ_*` | no authorization |
| `VALIDATION_*` | entry rejected |
| `FILE_*` | file empty or too large |
| `POS_*` | POS sale rejected |
| `NOT_FOUND` | does not exist or is not visible |
| `CONFLICT_*` | record exists or has been deleted |
| `LOCK_CONFLICT` | someone else is editing the object |
| `TXN_*` | transaction unknown, not active, rejected or out of sync |
| `SCRIPT_*` | scripting is off, already running or not allowed here |
| `RATE_LIMITED` | too many requests, try again later |
| `INTERNAL` | internal error; details are in the server log |

New fields and operations can be added at any time. Ignore unknown fields.
