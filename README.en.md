<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-white.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo-black.svg">
    <img src="docs/assets/logo-black.svg" alt="Talvix" height="64">
  </picture>
</h1>

<p align="center"><a href="README.md">Deutsch</a> · <b>English</b></p>

<p align="center">
  ERP for small and mid-sized businesses in Germany, Austria and Switzerland: SAP-style transaction codes and document chain,<br>
  Go server on your own premises, PostgreSQL with row-level security, hash-chained audit log.
</p>

<p align="center">
  <a href="https://github.com/Seven64/talvix/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Seven64/talvix/ci.yml?branch=main&amp;label=CI&amp;labelColor=0A0A0A&amp;color=5A5A57" alt="CI status"></a>
  <a href="https://github.com/Seven64/talvix/releases/latest"><img src="https://img.shields.io/github/v/release/Seven64/talvix?label=Release&amp;labelColor=0A0A0A&amp;color=5A5A57" alt="Latest release"></a>
  <a href="docs/en/LICENSING.md"><img src="https://img.shields.io/badge/License-free%20for%20private%20use-5A5A57?labelColor=0A0A0A" alt="License: free for private use, companies on request"></a>
  <img src="https://img.shields.io/badge/Status-in%20development-5A5A57?labelColor=0A0A0A" alt="Status: in development">
</p>

<p align="center">
  <a href="#quickstart">Quickstart</a> ·
  <a href="#architecture">Architecture</a> ·
  <a href="#t-codes">T-codes</a> ·
  <a href="#license">License</a> ·
  <a href="#roadmap">Roadmap</a>
</p>

![TALVIX start page](docs/images/startseite.png)

> [!IMPORTANT]
> In development. The accounting is neither audited nor certified and does not replace a tax advisor.
> Read before use: [functional limits](docs/en/USER-MANUAL.md#10-limits) and
> [operational limits](docs/en/RUNBOOK.md#9-known-limits).

The interface is available in English and German. The screenshots show the German interface.

## Overview

| Area | What TALVIX can do |
|---|---|
| **Purchasing and sales** | Purchase order to outgoing payment, sales order to incoming payment, prices and scales, discounts, returns |
| **Materials and production** | Stock at moving average price, bills of material, production orders with confirmation |
| **Accounting** | Automatic postings, open items, cash discount, dunning run, CAMT.053 bank statements, balance sheet and P&L, year-end closing |
| **E-invoicing** | Create and read XRechnung and ZUGFeRD, invoices as PDF/A-3 |
| **DATEV and GoBD** | DATEV export in EXTF 700 format, auditor export with `index.xml`, immutable document archive, [procedural documentation template](docs/en/GOBD-PROCEDURES.md) |
| **VAT** | Calculates the values of the advance VAT return; out of the box, submission runs in test mode only |
| **Command-line backup** | `backup`, `backup-verify` and `restore` with checksums, `audit-verify` checks the hash chain |
| **Your own labels** | Print barcode stickers in DYMO sizes that lead back to the product when scanned: [`ZLABEL`](docs/en/transactions/material.md#print-labels-zlabel) |
| **Point of sale** | Post the sales of a POS system through an interface or from a file, with VAT and stock: [how it works](docs/en/POS.md) |
| **Warehouse by phone** | Read barcodes with the camera or a hand-held scanner, post goods in and out, create new products, with or without an order: [how it works](docs/en/SMARTPHONE.md) |
| **Interface** | Windows app or browser, also on a smartphone, keyboard or touch operation, German and English |
| **Integration** | REST with API keys, webhooks, connectors, data import from CSV and Excel |

The finance functions follow German rules. There is nothing specific to Austria or Switzerland yet. The DATEV, auditor and
ELSTER functions are not certified and have not been checked with the official programs:
[what works and what needs external parts](docs/en/GERMAN-FINANCE.md).

## Quickstart

Requirements: Git and [Docker](https://docs.docker.com/get-docker/).

**1. Start the server**

```sh
git clone https://github.com/Seven64/talvix.git
cd talvix
bash server/scripts/docker-install.sh
```

On Windows, run `server\scripts\docker-install.ps1` in PowerShell instead of the last line. The script generates random passwords,
starts everything and creates the first administrator.

**2. Log on**

Open `http://localhost:8080` in the browser. The client is `DEMO`, the user is `admin`, and the password is in
`server/.env` under `TALVIX_BOOTSTRAP_PASSWORD`. For the Windows app, install
`TALVIX-Setup-<version>.exe` from the [latest release](https://github.com/Seven64/talvix/releases/latest) and enter the same address
under “Connections”. The file is not signed, so Windows shows a warning: [compare the checksum](docs/en/CODE-SIGNING.md#verify).

**3. Back up `server/.env`**

The file contains all passwords of the server. Without it the server can no longer reach its data, and no backup includes it.
[Keep it separate and encrypted](docs/en/INSTALLATION.md#back-up-serverenv).

Continue with the [10-minute tour](docs/en/GUIDE.md), from the first purchase order to the invoice.

### Access on the local network

By default, port `8080` can only be reached on the server itself. Two ways to allow other computers:

| Way | Command | Suitable for |
|---|---|---|
| **SSH tunnel**, encrypted | on the workstation: `ssh -N -L 8080:127.0.0.1:8080 user@server`, then `http://localhost:8080` | browser and Windows app |
| **Open the port**, unencrypted | on the server: `bash server/scripts/docker-install.sh --lan`, then `http://<server IP>:8080` | browser only, trusted network only |

`--lan` (Windows: `-Lan`) writes `TALVIX_BIND=0.0.0.0` to `server/.env`. Passwords and data then cross the network in plain text, so do
not use it on a server with a public IP. For permanent operation set up HTTPS, which also works without a domain:
[all options compared](docs/en/INSTALLATION.md#access-on-your-own-network).

## Architecture

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/architektur-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/architektur-light.svg">
  <img src="docs/assets/architektur-light.svg" alt="The Windows app and the browser, including on a smartphone, talk to the Go server over WebSocket, tills and other programs over REST. The server stores data in PostgreSQL with row-level security and an audit log and reports events to external systems by webhook." width="100%">
</picture>
</p>

- **The server decides.** It checks permissions, locks and entries at every step; the interface only displays.
- **Clients are separated in the database**, not just in the program.
- **Posted documents are immutable.** Corrections are made by reversal; postings and changes are recorded in the audit log.

<details>
<summary><b>Build and test from source</b></summary>

Requirements: Go 1.26, Node 24, pnpm 12, PostgreSQL 16 or later.

```sh
pnpm install
cd server && go run ./cmd/server bootstrap   # once, needs TALVIX_DB_DSN and TALVIX_BOOTSTRAP_PASSWORD
cd server && go run ./cmd/server serve
pnpm --filter talvix-client dev              # http://localhost:5173
```

Server and client together with automatic reload: `node client/scripts/dev-live.mjs`, needs `TALVIX_LIVE_DB_DSN` with
a throwaway database. Build the setup file: `pnpm --filter talvix-client dist`, output in `client/dist/electron`.

```sh
cd server && go vet ./... && go test ./...   # database tests need TALVIX_TEST_DB_DSN (role without superuser)
cd client && pnpm typecheck && pnpm lint && pnpm test
node client/scripts/e2e-electron.mjs         # desktop app against a running test server
```

Server environment variables: [runbook, section 8](docs/en/RUNBOOK.md#8-commands-and-environment-variables). Client: `VITE_API_BASE`,
`VITE_WS_BASE`, and `VITE_DEMO_MODE=true` for the interface without a server.

</details>

## T-codes

Every task has a short code for the command field. Every document knows its predecessors and successors; “Document flow” shows the
whole chain including reversals.

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/belegfluss-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/belegfluss-light.svg">
  <img src="docs/assets/belegfluss-light.svg" alt="Purchasing: purchase order ME21N, goods receipt MIGO, incoming invoice MIRO, outgoing payment F-53. Sales: sales order VA01, goods issue VL01N, billing document VF01, incoming payment F-28. Till: receipt from the POS system, till sales ZKASSE. All steps except purchase order, sales order and receipt post to accounting automatically." width="100%">
</picture>
</p>

| Area | Codes |
|---|---|
| **Purchasing** | `ME21N`–`ME23N` purchase order, `MIGO` goods receipt, `MIRO` incoming invoice, `ME11` prices |
| **Sales** | `VA01`–`VA03` sales order, `VL01N` goods issue, `VF01` billing document, `VK11` prices, `ZRET` returns |
| **Materials** | `MM01`–`MM03` master data, `ZSCAN` scan goods, `MB1C` and `MB1A` receipt and issue without an order, `MMBE` stock, `MB51` movements |
| **Production** | `CS01`–`CS03` bill of material, `CO01`–`CO03` order, `CO11N` confirmation |
| **Accounting** | `FB50` document, `FBL3N` balances, `OB52` periods, `FC10` balance sheet and P&L, `FAGLGVTR` year-end closing |
| **Payments** | `F-28` and `F-53` incoming and outgoing, `FBL5N` and `FBL1N` open items, `F150` dunning run, `FF_5` bank statement |
| **Tax and handover** | `ZDATEV` DATEV, `ZGOBD` auditor export, `FOTV` advance VAT return |
| **Administration** | `BP` business partners, `SU01` users, `ZIMPORT` data import |

[All transactions with instructions](docs/en/TRANSACTIONS.md)

<details>
<summary><b>More screenshots</b></summary>

| | |
|---|---|
| ![Document flow of a billing document](docs/images/belegfluss.png) | ![Entering an incoming invoice](docs/images/eingangsrechnung.png) |
| Document flow of a billing document | Incoming invoice with tax and check total |
| ![Account balances](docs/images/kontensalden.png) | ![Grouping and filtering lists](docs/images/alv-grid.png) |
| Account balances with line items | Filter, group and export lists |

</details>

## Roadmap

Open items without a fixed date. What is already finished is listed in the [changelog](CHANGELOG.md) (German) and in the
[releases](https://github.com/Seven64/talvix/releases).

- **Signed Windows packages** with our own certificate
- **Really submitting the advance VAT return:** connect ERiC and check against the official schema
- **Review by a tax advisor**, plus a real import into DATEV
- **More tax cases:** cash-basis VAT, tax on down payments, § 13b (reverse charge)
- **Returns to suppliers** and foreign currency in the exports

Details: [open items for 0.5.0](docs/SESSION-ARCHIVE.md#offen) (German).

## Documentation

| For | Document |
|---|---|
| Getting started | [Quick start](docs/en/GUIDE.md) |
| Users | [User manual](docs/en/USER-MANUAL.md), [TALVIX on a smartphone](docs/en/SMARTPHONE.md), [all transactions](docs/en/TRANSACTIONS.md), [prices, returns and production](docs/en/LOGISTICS-ADVANCED.md), [data import](docs/en/IMPORT.md) |
| Accounting and tax | [Finance functions for Germany](docs/en/GERMAN-FINANCE.md), [procedural documentation template](docs/en/GOBD-PROCEDURES.md) |
| Administration | [Installation manual](docs/en/INSTALLATION.md), [operation and troubleshooting](docs/en/RUNBOOK.md), [backup](docs/en/BACKUP.md) |
| Integration | [WebSocket and REST protocol](docs/en/PROTOCOL.md), [connectors and webhooks](docs/en/CONNECTOR_API.md), [connect a POS system](docs/en/POS.md) |
| Development | [Package signing](docs/en/CODE-SIGNING.md) |

If the English and German versions differ, the German one applies.

## Help and security

Bugs and requests: [open an issue](https://github.com/Seven64/talvix/issues/new/choose), in English or German. Please do not report
vulnerabilities publicly; follow [SECURITY.md](.github/SECURITY.md) instead.

## Code signing policy

**Status: no certificate is set up, the Windows packages are not signed.** The process for it is prepared.
Once packages are signed, the following applies:

| Role | Who |
|---|---|
| Committers and reviewers | [Seven64](https://github.com/Seven64) |
| Approvers | [Seven64](https://github.com/Seven64) |

**Privacy:** TALVIX does not transfer data to other systems unless a person installing or operating it initiates this. The app
talks to the configured server; the server talks to external systems only if, for example, webhooks, connectors or a logon
via OIDC or LDAP are set up there.

Each [release](https://github.com/Seven64/talvix/releases) states whether its packages are signed. Process and verification:
[CODE-SIGNING.md](docs/en/CODE-SIGNING.md).

## License

- **Private self-hosting, learning, homelab:** free of charge, no request needed.
- **Companies and other organizations:** on [request](docs/en/LICENSING.md#requesting-a-license) against payment, also for tests.

The [LICENSE](LICENSE) applies. [LICENSING.md](docs/en/LICENSING.md) has examples; third-party components are listed in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

SAP is a trademark of SAP SE. TALVIX is an independent project with no connection to SAP.
