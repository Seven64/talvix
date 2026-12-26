# Installation manual

[Deutsch](../INSTALLATION.md) · **English**

**As of:** 2026-12-26, version 0.7.0. For administrators, no prior knowledge of Docker or PostgreSQL required.
Operation and troubleshooting: [RUNBOOK.md](RUNBOOK.md) · [Known limits](#known-limits)

TALVIX consists of two parts:

- **Server** with a PostgreSQL database. It is installed once, [with Docker](#option-a-server-with-docker) or
  [without Docker](#option-b-server-without-docker).
- **Interface**: either the **desktop app** for Windows, installed on every workstation, or the
  [browser](#open-in-the-browser) without installation.

> Try it on a test computer before productive use. Which options have not been tried yet is listed under
> [Known limits](#known-limits).

> **License:** Private self-hosting is free of charge. Companies and other organizations use TALVIX on request against payment, also
> for tests: [LICENSING.md](LICENSING.md).

The scripts print their messages in German.

## Requirements

| For | Needed |
|---|---|
| Option A | Docker with Compose V2. Windows and macOS: [Docker Desktop](https://docs.docker.com/desktop/). Linux: [Docker Engine](https://docs.docker.com/engine/install/) with the Compose plugin and `curl` or `wget` |
| Option B | [Go](https://go.dev/dl/) 1.26 or later, PostgreSQL 15 or later (the Docker installation uses version 16) |
| Desktop app | 64-bit Windows |
| All | project folder on the server, internet access while building, about 20 GB of disk space for option A (recommendation) |

Free ports on the server:

| Port | Used for | How to change |
|---|---|---|
| 8080 | TALVIX server | switch `-Port` / `--port`; address: [Access on your own network](#access-on-your-own-network) |
| 5432 | PostgreSQL (Docker only) | `TALVIX_DB_PORT` in `server/.env` |
| 6379 | Redis (Docker only) | `TALVIX_REDIS_PORT` in `server/.env` |
| 80, 443 | HTTPS, only with `-Domain` / `--domain` | cannot be changed |

Run all commands below in the project folder. On Windows, open PowerShell and start the scripts like this
if Windows otherwise refuses to run them:

```powershell
powershell -ExecutionPolicy Bypass -File server\scripts\docker-install.ps1
```

## Option A: server with Docker

1. Start Docker. `docker info` must answer without an error. Linux: if it reports `permission denied`, run
   `sudo usermod -aG docker $USER` once, log out completely and log in again.
2. Check only, without changing anything:

   ```powershell
   server\scripts\docker-install.ps1 -Check          # Windows
   ```
   ```sh
   bash server/scripts/docker-install.sh --check     # Linux/macOS
   ```

3. Install: run the same command without `-Check` / `--check`. The first run takes several minutes.

The script creates `server/.env` with random passwords, builds and starts the containers, waits for the server
and creates the client and first user. At the end it shows address, client and user. It does not show the password:
that is in `server/.env`, see [First logon](#first-logon).

The script can safely be repeated. Existing passwords and data are kept.

| Windows | Linux/macOS | Effect |
|---|---|---|
| `-Port 9090` | `--port 9090` | different port; remembered in `server/.env` |
| `-Domain erp.firma.de` | `--domain erp.firma.de` | HTTPS, see [TLS and domain](#tls-and-domain), also [with an IP address](#https-without-a-domain-directly-by-ip); remembered |
| `-Lan` | `--lan` | open port 8080 on your own network, **unencrypted**; same as `--bind 0.0.0.0`, see [Access on your own network](#access-on-your-own-network) |
| `-Bind 192.168.1.50` | `--bind 192.168.1.50` | IPv4 address on which port 8080 listens (default `127.0.0.1`, this computer only); remembered as `TALVIX_BIND` |
| `-Check` | `--check` | check only |
| `-NoStart` | `--no-start` | check and create `server/.env`, do not start |
| `-TimeoutSec 300` | `--timeout 300` | time to wait for the server in seconds (default 180) |

**Important:** `server/.env` and the database belong together. If the file is lost, a newly generated database password
does not match the existing database. Therefore [back up the file separately](#back-up-serverenv) and never share it.

Always run your own Compose commands with the configuration, for example
`docker compose -f server/docker-compose.yml logs -f server`.

Settings in `server/.env` only take effect if `docker-compose.yml` passes them to the server. This applies, for
example, to `TALVIX_SESSION_TTL`, `TALVIX_PASSWORD_MIN_LENGTH`, `TALVIX_FAMILIAR_CODES` and `TALVIX_UI_SCRIPTING`, but not to OIDC,
LDAP, `TALVIX_IMPORT_DIR`, `TALVIX_CONN_*`, `TALVIX_ELSTER_*`, `TALVIX_ERIC_*` and `TALVIX_GDPDU_DTD`. After a change, run the installation script again.

### Access on your own network

By default the server can only be reached on the computer it runs on (`127.0.0.1`). In the example its network address is
`192.168.1.50`.

| Option | Who has access | Browser | Desktop app | Encrypted |
|---|---|---|---|---|
| Default | this computer only | yes | yes, on this computer | not needed |
| `--lan` / `-Lan` | everyone on the network who can reach port 8080 | `http://192.168.1.50:8080` | **no** | **no** |
| [SSH tunnel](#ssh-tunnel) | anyone with an SSH account on the server | `http://localhost:8080` | yes | yes, by SSH |
| [HTTPS by IP](#https-without-a-domain-directly-by-ip) | everyone on the network who can reach port 443 | `https://192.168.1.50` | yes | yes, root certificate on each workstation |
| [HTTPS with a domain](#tls-and-domain) | everyone who can reach the name, including from the internet | `https://erp.firma.de` | yes | yes |

For trying it out on a home network, `--lan` is enough; for individual people with the app, the SSH tunnel; for everything else, HTTPS.

**Opening access with `--lan`** (option A only):

1. Run on the server:

   ```powershell
   server\scripts\docker-install.ps1 -Lan          # Windows
   ```
   ```sh
   bash server/scripts/docker-install.sh --lan     # Linux/macOS
   ```

2. On the server, check what port 8080 listens on (Linux). `0.0.0.0:8080` means reachable on the network, `127.0.0.1:8080` local only:

   ```sh
   ss -ltn | grep ':8080'
   hostname -I
   ```

   The second command lists the addresses of the server. Your own network address is usually the first; `172.…` often belongs to Docker.
3. On another computer, open `http://192.168.1.50:8080/readyz` in the browser. `{"status":"ready"}` must appear.
4. Open `http://192.168.1.50:8080` and log on.

Back to “this computer only”: run the same script with `--bind 127.0.0.1` or `-Bind 127.0.0.1`.

> **Security with `--lan`:** passwords and all data cross the network in plain text.
>
> - Use it only on a network whose participants you trust, never on a guest Wi-Fi.
> - Do not set up port forwarding to 8080 in the router. Do not use `--lan` on a server with a public IP.
> - The `ufw` firewall does not stop access: Docker opens its ports past it. With `--bind` and a single address,
>   the server listens only on that network.

- The script remembers the address; the switch is not needed for an update.
- PostgreSQL and Redis always remain reachable locally only.
- With a non-local address, the script generates `TALVIX_METRICS_TOKEN`, because otherwise everyone on the network could read `/metrics`.
- With `--bind 192.168.1.50` the server answers **only** there, so on the server itself no longer under `localhost`.

### SSH tunnel

Encrypted and without changing the server, also for the desktop app. You need SSH access to the server. On the workstation:

```sh
ssh -N -L 8080:127.0.0.1:8080 user@192.168.1.50
```

After you log in, the command shows nothing and must stay open. While it runs, TALVIX is available on the workstation at
`http://localhost:8080`, in the app and in the browser. `Ctrl+C` ends the tunnel.

If port 8080 is in use on the workstation, take a different one on the left and then enter `http://localhost:18080`:

```sh
ssh -N -L 18080:127.0.0.1:8080 user@192.168.1.50
```

The right-hand part is the server's view: with `--port 9090` enter `127.0.0.1:9090` there, with `--bind 192.168.1.50` enter
`192.168.1.50:8080`.

### Allow UI scripting

By default, users cannot record and play back entries. `TALVIX_UI_SCRIPTING=true` in `server/.env` allows it for
all clients of the server; restart the server afterwards. Each user must also switch the function on in their options.
A script has the same permissions as the user; user maintenance is excluded. The start and end of every run
are in the audit log (`script_start`, `script_end`) with name, number of steps and result. Leave the switch off if nobody
needs the function.

### Set up ELSTER and the auditor export

Both are optional. Without setup, `FOTV` only checks the structure and sends nothing, and the auditor export lacks the DTD.

| Variable | Purpose |
|---|---|
| `TALVIX_ELSTER_PROVIDER` | `mock` (default, sends nothing) or `eric` |
| `TALVIX_ERIC_BRIDGE`, `TALVIX_ERIC_HOME` | your own helper program and the ERiC folder |
| `TALVIX_ELSTER_CERT`, `TALVIX_ELSTER_PIN` | certificate and PIN; apply to **all** clients of the server |
| `TALVIX_ELSTER_HERSTELLER_ID` | manufacturer ID, five digits |
| `TALVIX_ELSTER_TEST` | only the value `false` submits for real |
| `TALVIX_GDPDU_DTD` | path to `gdpdu-01-09-2004.dtd`, at most 1 MB |

With Docker, `docker-compose.yml` does **not** pass these variables to the server, and the image contains neither ERiC nor a
helper program. If you need them, use option B or extend the Compose file, volumes and image yourself. TALVIX does not ship ERiC, and the
connection has never run with the real ERiC: [GERMAN-FINANCE.md](GERMAN-FINANCE.md#eric).

## Option B: server without Docker

1. Install PostgreSQL version 15 or later. As administrator (`psql -U postgres`), create the role and database; choose the password yourself
   and use only letters and digits:

   ```sql
   CREATE ROLE talvix LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD 'YOUR_OWN_PASSWORD';
   CREATE DATABASE talvix OWNER talvix;
   ```

   The role must not be a superuser, otherwise the separation of clients has no effect.

2. Create the file `server/.env` with these lines:

   ```ini
   TALVIX_DB_DSN=postgres://talvix:YOUR_OWN_PASSWORD@127.0.0.1:5432/talvix?sslmode=disable
   TALVIX_REQUIRE_RLS=true
   ```

3. Check and install:

   ```powershell
   server\scripts\install.ps1 -NoDocker -Check             # Windows
   server\scripts\install.ps1 -NoDocker
   ```
   ```sh
   bash server/scripts/install.sh --no-docker --check      # Linux/macOS
   bash server/scripts/install.sh --no-docker
   ```

The script adds the missing values to `server/.env`, builds the server, creates tables and the first user, and
starts the server in the background. `-Port` and `-NoStart` also apply here; `--no-docker` must be the first switch.

- The server does **not** start by itself after a reboot. The Windows service supplied probably does not
  work ([RUNBOOK, section 7](RUNBOOK.md#7-windows-service)). Use option A for permanent operation.
- The server listens on all network addresses, unencrypted. Local only: `TALVIX_HTTP_ADDR=127.0.0.1:8080` in `server/.env`.
  `TALVIX_BIND` applies only with Docker.
- If Docker is also installed on the computer, `backup`, `restore` and `update` always choose the Docker path.

## Install the desktop app

### Build the setup file

The setup file is built on a Windows computer with Node.js and pnpm:

```powershell
pnpm install --frozen-lockfile
pnpm --filter talvix-client dist
```

Output in `client\dist\electron`: `TALVIX-Setup-<version>.exe` (for individual workstations) and
`TALVIX-<version>.msi` (for software distribution, installs for all users and needs administrator rights).

### Install

1. Double-click `TALVIX-Setup-<version>.exe`.
2. As long as no signature is set up, the packages are unsigned; the release text says which applies. If Windows shows “Windows protected
   your PC” (SmartScreen), first compare the checksum with `SHA256SUMS` from the
   [release](https://github.com/Seven64/talvix/releases): `Get-FileHash TALVIX-Setup-<version>.exe`. Only if it
   matches, click “More info” and “Run anyway”. More: [CODE-SIGNING.md](CODE-SIGNING.md#verify).
3. Choose whether to install the app for yourself only or for all users. For all users, Windows requires
   administrator rights.
4. Confirm or change the target folder, then install.

“TALVIX ERP” then appears on the desktop and in the Start menu. If a TALVIX app from the same folder is already running,
setup closes it after asking. Save open entries first.

### Silent installation

```powershell
Start-Process .\TALVIX-Setup-0.7.0.exe -Wait -ArgumentList '/S /currentuser /D=D:\Apps\TALVIX ERP'
```

- `/S` installs without a window; an app running in the target folder is closed without asking.
- `/currentuser` installs for yourself, `/allusers` for all users (run as administrator).
- `/D=` sets the target folder: last switch, without quotation marks. Give a separate, empty folder that
  the user may write to, because uninstalling deletes the whole folder. Without `/D=` the default folder applies.
- MSI: `msiexec /i TALVIX-0.7.0.msi /qn` as administrator.

The silent installation of the EXE for the current user and that of the MSI are tested automatically. The EXE with `/allusers` has not
been tried.

## Open in the browser

With Docker, the server also delivers the interface: open its address in the browser, for example
`http://localhost:8080` or, with [HTTPS](#tls-and-domain), `https://erp.firma.de`. The system is already entered there.
With [HTTPS by IP](#https-without-a-domain-directly-by-ip) the workstation must first trust the root certificate. From other
computers it only works after access has been opened: [Access on your own network](#access-on-your-own-network).

Without Docker (option B), build the interface once (needs Node.js and pnpm), enter the full path
of the folder `client/dist/web` as `TALVIX_WEB_DIR` in `server/.env` and restart the server:

```sh
pnpm install --frozen-lockfile
pnpm --filter talvix-client build:web
```

## Set up the connection

1. Start the app and open “Connections” in the logon window.
2. Enter name, server URL and default client, then “Add system”.

   | Server | Server URL in the app |
   |---|---|
   | on the same computer | `http://localhost:8080` |
   | on the network, through an [SSH tunnel](#ssh-tunnel) | `http://localhost:8080` (or the local port chosen) |
   | on the network, with [HTTPS](#tls-and-domain) | `https://erp.firma.de` or `https://192.168.1.50`, without `:8080` |
   | on the network, `http://192.168.1.50:8080` | **does not work**, browser only |

3. “Ping” checks whether the server answers. “Log On” selects the system.

**Remote servers need HTTPS or a tunnel.** The app allows unencrypted `http` only to `localhost` and
`127.0.0.1`. `--lan` does not change that.

For many workstations: create the list once, save it with “Export JSON” and load it on the others with “Import …”.
The list does not contain passwords.

## TLS and domain

Docker only (option A). Requirements: the name, for example `erp.firma.de`, points to the server in DNS, and
ports 80 and 443 can be reached from the internet.

```powershell
server\scripts\docker-install.ps1 -Domain erp.firma.de
```
```sh
bash server/scripts/docker-install.sh --domain erp.firma.de
```

This additionally starts the Caddy proxy, which obtains and renews the certificate itself. The script also generates
`TALVIX_METRICS_TOKEN`, because `/metrics` would otherwise be publicly readable, and sets `TALVIX_TRUSTED_PROXIES`.

- Check: `https://erp.firma.de/readyz` shows `{"status":"ready"}`.
- If no certificate arrives: `docker compose -f server/docker-compose.yml --profile tls logs proxy`.
- Port 8080 remains reachable only on the server itself. If `--lan` was used before, close it again with `--bind 127.0.0.1`.
- Without a domain on your own network: [HTTPS directly by IP](#https-without-a-domain-directly-by-ip).
- Purely internal names without public DNS do not get a certificate this way. Then use the IP, or put your own proxy with your own
  certificate in front of `http://127.0.0.1:8080`; the same applies to option B. It must also forward WebSocket (`/ws`).

### Camera for the barcode scanner

Browsers only release the camera over HTTPS, or if the address is `localhost`. With `--lan` (the address starts with `http://`) it stays
off; a photo of the code, a hand-held scanner and typing still work. For the camera, set up HTTPS with
[your own domain](#tls-and-domain) or [by IP](#https-without-a-domain-directly-by-ip).

With HTTPS by IP, every smartphone has to trust the server once. Open `http://<server address>` on the phone, for example
`http://192.168.1.50`: the page provides the certificate, shows the steps for the device it recognizes and opens TALVIX as soon as everything is right.

- **iPhone, iPad:** open it in Safari. After downloading, install it under “Settings → General → VPN & Device Management”, then switch it on
  under “General → About → Certificate Trust Settings”.
- **Android:** search the settings for “CA certificate” and install the file there. The path differs by manufacturer.

The device then trusts everything this server issues: only set it up on devices of your own company, and
[compare the fingerprint](#https-without-a-domain-directly-by-ip) first.
Your own proxy must not switch the camera off with a `Permissions-Policy: camera=()` header.

### HTTPS without a domain, directly by IP

For an internal network without its own domain, option A only. Caddy then issues the certificate itself, and every
workstation has to trust it once. In the example the server has the address `192.168.1.50`. It must be
static, because the certificate is only valid for this address.

1. Install on the server, or repeat the installation:

   ```powershell
   server\scripts\docker-install.ps1 -Domain 192.168.1.50      # Windows
   ```
   ```sh
   bash server/scripts/docker-install.sh --domain 192.168.1.50 # Linux/macOS
   ```

2. On the workstation, open `http://192.168.1.50` and download the certificate `talvix-root.crt`. The page is not encrypted, so compare the
   fingerprint it shows once with the one on the server (which additionally contains colons):

   ```sh
   docker compose -f server/docker-compose.yml --profile tls cp proxy:/data/caddy/pki/authorities/local/root.crt talvix-root.crt
   openssl x509 -in talvix-root.crt -noout -fingerprint -sha256
   ```

   On a Windows server, use `certutil -dump talvix-root.crt` instead of `openssl` and look for the line with the SHA-256 certificate hash.

3. On Windows, register it from the folder of the file and confirm the prompt with “Yes”. For Mac, iPhone, iPad and Android, the page itself
   shows the steps.

   ```powershell
   certutil -user -addstore Root talvix-root.crt
   ```

4. Check on the workstation. `{"status":"ready"}` must appear without a certificate error:

   ```powershell
   curl.exe --ssl-no-revoke https://192.168.1.50/readyz
   ```

5. Close the app completely, restart it and enter `https://192.168.1.50` as server URL, without `:8080`.

- The workstation then trusts all certificates issued by this server. Register it only for your own servers.
- The page is at `/zertifikat/` and only provides the certificate, never the private key. It does not appear with your own domain.
- Port 80 must be reachable from the workstation.
- `uninstall-docker` with `-DeleteData` / `--delete-data` also deletes the certificate authority. After a
  reinstallation, repeat steps 2 to 4.
- `--lan` (`TALVIX_BIND=0.0.0.0`) is not a substitute for HTTPS: it opens port 8080 unencrypted, and only for the browser. The
  app still refuses `http` to remote servers.

## First logon

1. Choose the system in the app or open the server in the browser. The client is `DEMO` and the user `admin`, unless `server/.env`
   says otherwise.
2. The password is on the **server** in `server/.env`, entry `TALVIX_BOOTSTRAP_PASSWORD`. Display it there in the project folder and
   copy the part after the `=`:

   ```sh
   grep '^TALVIX_BOOTSTRAP_PASSWORD=' server/.env               # Linux/macOS
   ```
   ```powershell
   Select-String '^TALVIX_BOOTSTRAP_PASSWORD=' server\.env      # Windows
   ```

3. Change the password after the first logon.

The entry only applies when the user is created. Changing it later does not change the password.

### Change the password

1. Log on as `admin` and choose “System → Change password”. All other sessions of the user end.
2. Recommended: create a personal administrator with the role `FULL_ACCESS` in `SU01` and work with that.

Another administrator can reset a forgotten password in `SU01`.

After that, the value in `server/.env` no longer applies, not even after running the installation again. Details on `SU01`: [transactions/users.md](transactions/users.md).

## Update

First the server, then the workstations.

### Server

Short version for Linux with Docker if the project folder was created with `git clone`. Run in the project folder:

```sh
bash server/scripts/backup.sh
git pull --ff-only
bash server/scripts/docker-install.sh
```

The script remembers port, address and domain in `server/.env`; the switches are not needed for an update. Check: the server
address shows the logon page in the browser, and `/readyz` reports `{"status":"ready"}`.

In detail:

1. Create a backup (next section).
2. Replace the files in the project folder with the new version. Keep `server/.env`.
3. Option A: run the installation script again. It rebuilds, restarts and adapts the database. Then check the
   [permissions](#permissions-after-the-update).
4. Option B: stop the `talvix-server` process, then run `server\scripts\install.ps1 -NoDocker` or
   `bash server/scripts/install.sh --no-docker` again. Same effect as option A.

### From 0.6.0 to 0.7.0

Migrations 00020 and 00021 run by themselves on the first start. After that, the only way back is the backup from before the update. For each client:

1. [Add permissions](#permissions-after-the-update).
2. If you connect a POS system: “Add standard accounts” in `FB50`, then [POS.md](POS.md#set-up).

With HTTPS by IP there is now a [setup page](#https-without-a-domain-directly-by-ip) for new devices; devices already set up stay as they are.

### From 0.5.0 to 0.6.0

Only the interface changes: no migration, no new permissions, and desktop app 0.5.0 keeps working. Option A rebuilds the web interface.
For option B with `TALVIX_WEB_DIR`, [rebuild the interface](#open-in-the-browser).

### From 0.4.1 to 0.5.0

Migrations 00012 to 00019 run by themselves on the first start. After that, the only way back is the backup from before the update:
[RUNBOOK, section 5](RUNBOOK.md#5-rollback). PostgreSQL 15 or later is required; the Docker installation meets this. Then for each client:

1. [Add permissions](#permissions-after-the-update).
2. In `FB50` choose “Add standard accounts” if the button appears. In that case accounts 1320 (production) and 3090
   (opening stock) are missing.
3. Maintain the company profile in `OBY6`, and address and tax details of the partners in `BP`. Otherwise they are missing on invoices.
4. For DATEV: check `FTXP`; in `ZDATEV` maintain the settings and account assignment and assign personal accounts. Existing partners do not have one yet.
5. Bring the desktop app to 0.5.0. Older versions do not know the file fields.

### Permissions after the update

The installation script calls `bootstrap`, `update.*` does not. `bootstrap` only affects the client in `TALVIX_BOOTSTRAP_TENANT`
(default `DEMO`): it gives the role `FULL_ACCESS` all permissions and creates missing template roles, in 0.5.0 `PRODUCTION`. **It never
changes existing roles**, including those supplied. Do this by hand under “Administration → Roles”:

- **In the bootstrap client:** give the existing template roles the new transactions.
- **In every other client:** the same, and also give your own administrator role the new transactions and, if needed, create the role
  `PRODUCTION`.

| Role | New in 0.5.0 |
|---|---|
| `PURCHASING` | `ME11`, `ME13` |
| `SALES` | `VK11`, `VK13` |
| `WAREHOUSE` | `ZRET` |
| `ACCOUNTING_LEAD` | `OBY6`, `FTXP`, `ZDATEV`, `ZGOBD`, `FOTV`, `ZIMPORT` |
| `DISPLAY` | `ME13`, `VK13`, `CS03`, `CO03` |
| `PRODUCTION` (new role) | `CS01`, `CS02`, `CS03`, `CO01`, `CO02`, `CO03`, `CO11N`, `MM03`, `MMBE`, `MB51` |

New in 0.7.0:

| Role | New |
|---|---|
| `WAREHOUSE` | `ZSCAN`, `ZLABEL` |
| `WAREHOUSE_LEAD` (new role) | everything in `WAREHOUSE`, plus `MB1C` and `MB1A` |
| `PURCHASING` | `ZLABEL` |
| `ACCOUNTING`, `ACCOUNTING_LEAD` | `ZKASSE` |

Anyone who is to create products while scanning also needs `MM01`. For POS sales, account 1030 is missing in existing clients: use “Add standard
accounts” in `FB50`.

For each code: choose the role, object type `transaction`, the code as object name, activity `execute`, “Grant”. Then assign the role in `SU01`.

### Desktop app

Install the new setup file over the old one; connections and settings are kept. There are no automatic updates.
Save open entries first: `/S` closes a running app without asking. In PowerShell, with the version
from the [latest release](https://github.com/Seven64/talvix/releases/latest):

```powershell
$v = '0.7.0'
$setup = "$env:TEMP\TALVIX-Setup-$v.exe"
Invoke-WebRequest "https://github.com/Seven64/talvix/releases/download/v$v/TALVIX-Setup-$v.exe" -OutFile $setup -UseBasicParsing
Start-Process $setup -Wait -ArgumentList '/S /currentuser'
```

If the app was installed for all users or in a folder of its own, use the same switches as for the
[first installation](#silent-installation). The browser needs no update; it loads the interface from the server.

Changes per version: [CHANGELOG.md](../../CHANGELOG.md) (German). Notes on older versions and the way back: [RUNBOOK, sections 4 and 5](RUNBOOK.md#4-deployment).

## Backup and restore

| | Windows | Linux/macOS |
|---|---|---|
| Backup | `server\scripts\backup.ps1` | `bash server/scripts/backup.sh` |
| Restore | `server\scripts\restore.ps1 server\backups\talvix-….dump` | `bash server/scripts/restore.sh server/backups/talvix-….dump` |

- For regular backups there is the server command `backup`, which works without `pg_dump`, can be verified and cleans up old
  files: [BACKUP.md](BACKUP.md). The formats `.dump` and `.tvxbak` are not interchangeable.
- The backup is stored in `server/backups/`. It is unencrypted and contains password hashes, so keep it protected, ideally on another
  computer. `server/.env` is not included: [back it up separately](#back-up-serverenv).
- With Docker, the containers must be running.
- Option B: additionally set `TALVIX_DB_ADMIN_DSN` in `server/.env` with a role that may read all clients, for
  example `postgres`.
- A restore overwrites the database after asking. With Docker the script stops and starts the server
  itself; with option B, stop it yourself first. If the restore fails, the database stays unchanged.
- A backup of an **older** version cannot be restored over a database that has already been updated, only into an empty one:
  [RUNBOOK, section 5](RUNBOOK.md#5-rollback).
- Afterwards, sessions and API keys that were ended or revoked after the backup are valid again: revoke them once more.

### Back up server/.env

The file contains all secrets of the server in plain text. Back it up after the installation and after every change to it, on Linux
in the project folder:

```sh
install -m 600 server/.env "$HOME/talvix-env-$(date +%Y%m%d).backup"
```

`-m 600` means: only your own user may read the copy. Then fetch it from your own computer and store it encrypted, for example in
a password manager. Adjust the file name:

```sh
scp user@192.168.1.50:talvix-env-20261225.backup .
```

On Windows, copy the file to a folder that only you may read.

- Do not keep it next to the database backup, do not send it by e-mail or chat, never commit it to Git.
- `POSTGRES_PASSWORD` belongs to the existing database: it keeps the password it was created with. If the file is missing,
  the server can no longer reach the data.
- `TALVIX_MFA_SECRET` protects two-factor logons in progress. A new value only aborts logons that are under way.
- Restore: `install -m 600 "$HOME/talvix-env-20261225.backup" server/.env`, then run the installation script.

## Uninstall

**Server (Docker):**

| Windows | Linux/macOS | Effect |
|---|---|---|
| `server\scripts\uninstall-docker.ps1` | `bash server/scripts/uninstall-docker.sh` | removes containers and server image, **data is kept** |
| `… -DeleteData` | `… --delete-data` | additionally deletes the database and certificates **permanently**, after you enter the volume name |

`server/.env` is kept in both cases.

**Server (without Docker):** stop the `talvix-server` process, then as PostgreSQL administrator run `DROP DATABASE talvix;` and
`DROP ROLE talvix;` (deletes all data).

**Desktop app:** Windows Settings, “Apps”, “TALVIX ERP”, “Uninstall”. Silent:
`& "<target folder>\Uninstall TALVIX ERP.exe" /S /currentuser`. The connection list and saved passwords remain in
`%APPDATA%\talvix-client`. Delete this folder yourself if needed.

## Troubleshooting

| Message or symptom | What to do |
|---|---|
| Docker service does not answer | start Docker Desktop; Linux: `sudo systemctl start docker` |
| `permission denied` with `docker` on Linux | add the user to the `docker` group (`sudo usermod -aG docker $USER`), log out completely and log in again |
| `No space left on device` | [Disk full](#disk-full) |
| Reachable on the server but not from other computers | The server listens only on `127.0.0.1`. Check with `ss -ltn` and choose an option: [Access on your own network](#access-on-your-own-network). If it already says `0.0.0.0:8080`, check the server address and any firewall in between; for a VM, also that of the virtualization |
| `ssh`: `bind … Address already in use` or `cannot listen to port: 8080` | Port 8080 is in use on the workstation: [use another local port](#ssh-tunnel) |
| `ssh`: `channel … open failed: connect failed: Connection refused` | The tunnel is up, but nothing answers there on the server. Check `curl http://127.0.0.1:8080/readyz` on the server and match port and address in the command |
| `git pull`: `Your local changes … would be overwritten by merge` | [Update blocked by your own changes](#update-blocked-by-your-own-changes) |
| Docker runs in Windows container mode | right-click the Docker icon, “Switch to Linux containers” |
| Port … is in use (“ist belegt”) | follow the suggestion in the message. To find the cause on Windows: `Get-NetTCPConnection -LocalPort 8080 -State Listen` |
| Volume already contains a database, `POSTGRES_PASSWORD` is missing | enter the previous password in `server/.env` |
| Role talvix is a superuser | old database: [RUNBOOK, section 3](RUNBOOK.md#3-database-role) |
| Server not ready after … s | read the server messages shown, then [RUNBOOK, section 2](RUNBOOK.md#2-error-patterns) |
| App reports “Server unreachable”, but `http://<server>:8080/readyz` answers | The app allows `http` only to its own computer. Set up HTTPS: [with a domain](#tls-and-domain) or [by IP](#https-without-a-domain-directly-by-ip) |
| App reports “Server unreachable” despite `https` | Run `curl.exe --ssl-no-revoke https://<server>/readyz` on the workstation. For `SEC_E_UNTRUSTED_ROOT` [register the root certificate](#https-without-a-domain-directly-by-ip), otherwise check the firewall for port 443 |
| “invalid credentials” right after the installation | Check that the selected system really points to the new server and that the password comes from its `server/.env`, copied without spaces. If the database already existed, the old password applies: the entry only takes effect [when the user is first created](#first-logon) |
| Logon reports `RATE_LIMITED` | wait one minute; behind a proxy check `TALVIX_TRUSTED_PROXIES` |
| White window in the app | [RUNBOOK, section 6](RUNBOOK.md#6-desktop-app) |

### Disk full

1. Find out where space is short:

   ```sh
   df -h /
   docker system df
   ```

2. If Docker uses a lot under “Build Cache”, `docker builder prune` deletes only this cache; the next build takes longer.
   Do **not** use `docker system prune --volumes`: the command can delete databases.
3. If the disk of a VM is too small, enlarge it. In Proxmox on the Proxmox host, with the number of the VM (`scsi0` is the name
   of the disk under “Hardware”):

   ```sh
   qm resize <VMID> scsi0 +20G
   ```

4. Restart the VM and check `df -h /` again. Cloud images usually enlarge the partition themselves.
5. If `/` is still as small as before, enlarge it by hand. Check the device with `lsblk` first; the example applies to
   Ubuntu cloud images with ext4:

   ```sh
   sudo growpart /dev/sda 1
   sudo resize2fs /dev/sda1
   ```

The disk cannot be shrunk this way. Create a [backup](#backup-and-restore) first.

### Update blocked by your own changes

`git pull` aborts if a file was changed by hand, for example `docker-compose.yml` to open the server on the network.
There is now `--lan` for that.

1. See what was changed and note your own values:

   ```sh
   git status --short
   git diff
   ```

2. Reset the file to the version supplied. Your own change is then gone:

   ```sh
   git checkout -- server/docker-compose.yml
   ```

3. Update and set the access with the switch:

   ```sh
   git pull --ff-only
   bash server/scripts/docker-install.sh --lan
   ```

`server/.env` is not affected; Git does not manage this file.

## Known limits

| Area | Status |
|---|---|
| Docker on Linux | installation, logon, repetition and uninstallation run automatically with real Docker on every change |
| Docker on Windows | PowerShell scripts checked only with simulated Docker |
| Network access with `--lan` / `--bind` | new in 0.4.0; an automatic test on Linux exists, access from a second computer has not been tried by hand yet |
| SSH tunnel | not tried with app and server |
| Enlarging a VM disk | not tried, names of disk and partition may differ |
| HTTPS with Caddy | redirect, start page in the browser, logon and WebSocket checked automatically with an internal certificate; a public certificate (Let's Encrypt) has not been |
| HTTPS by IP | installation on Ubuntu 24.04 and fetching `/readyz` by IP checked by hand; logon and postings with the app by IP on a local network checked by hand |
| Kubernetes (Helm) | installation, upgrade and logon with two instances checked automatically in a test cluster; ingress and load scaling have not been |
| Windows service | probably does not start, see [RUNBOOK, section 7](RUNBOOK.md#7-windows-service) |
| Setup EXE | silent installation, start and uninstallation checked automatically, not the path through the windows |
| MSI (installed for all users) | silent installation, start and uninstallation checked automatically; the EXE with `/allusers` has not been |
| Signature | prepared but without a certificate: packages are unsigned, SmartScreen warns. The process has not run against the real service |
| Automatic updates | not available |
| ELSTER through ERiC | checked only with a substitute program, never with the real ERiC |
| Desktop app for macOS and Linux | not offered |

Limits in operation, especially for permissions, logon and multiple instances: [RUNBOOK, section 9](RUNBOOK.md#9-known-limits).
