# Runbook

[Deutsch](../RUNBOOK.md) · **English**

**As of:** 2026-12-26, version 0.7.0. Operation, diagnosis, deployment and rollback of the server and the desktop app.
Installation: [INSTALLATION.md](INSTALLATION.md) · Read before productive use: [Known limits](#9-known-limits)

Server logs and script messages are in German; they are quoted here in the original where you need to recognize them.

## 1. First diagnosis

| Question | Check |
|---|---|
| Is the process running? | `GET /healthz` → 200 (checks only the process) |
| Can the database be reached? | `GET /readyz` → 200, otherwise 503 within 2 s |
| Metrics | `GET /metrics`; with `TALVIX_METRICS_TOKEN` only with `Authorization: Bearer …` |
| Logs (Docker) | `docker compose -f server/docker-compose.yml logs -f server` |
| Logs (installation scripts) | `server/server-dev.log`, `server/server-dev.err.log` |
| Audit chain and document archive intact? | `server audit-verify` → exit 0. If the chain is broken or a file does not match its logged SHA-256, exit 1 with a message in the log |
| Backup readable? | `server backup-verify FILE` → exit 0 |
| Open locks | `SELECT * FROM lock_object;` (as an administrative role, RLS hides them otherwise) |
| Hanging connector runs | `GET /api/v1/admin/connectors/{id}/runs` |

## 2. Error patterns

| Symptom | Cause | What to do |
|---|---|---|
| Start aborts: “DB-Rolle umgeht Row-Level Security” | `TALVIX_REQUIRE_RLS=true` and the role is SUPERUSER/BYPASSRLS | section [Database role](#3-database-role) |
| The same message as `WARNUNG`, server runs | as above, check not enforced: client separation in the database has no effect | change the role, then `TALVIX_REQUIRE_RLS=true` |
| Start ends after about 5 s with a connection error | database does not answer | check DSN, network and `pg_isready` |
| Logon reports 429 `RATE_LIMITED` although hardly anyone is working | behind a proxy, all clients count as its address | set `TALVIX_TRUSTED_PROXIES` to the network of the proxy |
| `LOCK_CONFLICT` when starting a transaction | another person has the transaction open, or a process has crashed | orphaned locks expire after 3 minutes; an orderly stop releases them immediately |
| `AUTHZ_DENIED` for a menu entry, for example after an update | the role lacks `transaction/<code> execute` | add [permissions after the update](INSTALLATION.md#permissions-after-the-update) |
| “… is currently being edited by another user” | object lock on material, document or user | wait until the other person leaves the document; orphaned locks expire after 3 minutes |
| Open transaction is gone after a lost connection | the server keeps it for 2 minutes; a server restart ends it immediately | choose “Reopen with entries” and check whether the last step was posted |
| MFA codes fail after a restart or with several instances | `TALVIX_MFA_SECRET` is missing, each process generates its own | set a fixed value, the same on all instances |
| Connector/webhook reports `VALIDATION_SECRET_ENV` or a missing secret | only variables with the prefix `TALVIX_CONN_` are allowed | rename the variable, adapt the connector configuration, restart the server |
| File connector fails without `TALVIX_IMPORT_DIR` | the directory is mandatory | set the variable; files must be inside it |
| Client cannot reach a remote system | the CSP of the desktop app allows remote systems only through `https`/`wss` | put TLS in front, also [without a domain](INSTALLATION.md#https-without-a-domain-directly-by-ip), or use an [SSH tunnel](INSTALLATION.md#ssh-tunnel). `--lan` (`TALVIX_BIND=0.0.0.0`) only helps the browser, not the app |
| Server answers on its own computer but not on the network | port 8080 listens only on `127.0.0.1` | [INSTALLATION, Access on your own network](INSTALLATION.md#access-on-your-own-network) |
| Browser: CORS or WebSocket error | the interface comes from a different address than the server, or your own proxy changes the `Host` header | extend `TALVIX_ALLOWED_ORIGINS` |
| Browser shows “404 page not found” on `/` | server older than the web interface, or `TALVIX_WEB_DIR` not set (without Docker) | [Update](INSTALLATION.md#update) or [INSTALLATION, Open in the browser](INSTALLATION.md#open-in-the-browser) |
| `CO11N` or `ZIMPORT` reports “Account … is missing” | the client dates from before 0.5.0 | “Add standard accounts” in `FB50` |
| Setting `TALVIX_ELSTER_*` or `TALVIX_GDPDU_DTD` in `server/.env` has no effect | Compose does not pass these variables on | [INSTALLATION](INSTALLATION.md#set-up-elster-and-the-auditor-export) |
| `restore.sh`: “cannot drop constraint … because other objects depend on it” | backup of an older version over a database that has already been updated; nothing was changed | [section 5](#5-rollback), restore into an empty database |

## 3. Database role

Client separation is enforced in PostgreSQL (FORCE row-level security). SUPERUSER and
BYPASSRLS always bypass it. The server therefore needs its own role that owns the database:

```sql
CREATE ROLE talvix LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD '…';
CREATE DATABASE talvix OWNER talvix;
```

Backup, restore and demo seed work across clients and, conversely, need a role
that may bypass RLS. In Docker this is `postgres`, otherwise `TALVIX_DB_ADMIN_DSN`.

**Converting an existing Compose volume.** `talvix` used to be the superuser of the container. That
role cannot be downgraded, so the server does not start with the new Compose file. The way forward
(not tried with Docker; keep a copy of the dump first):

1. Still on the old version (Compose file in the main directory): `docker compose exec -T postgres pg_dump -U talvix -Fc -f /tmp/alt.dump talvix`
   and `docker compose cp postgres:/tmp/alt.dump alt.dump`
2. `docker compose down` (without `-v`, the old volume is kept as a way back)
3. Get the new version, then `docker compose -f server/docker-compose.yml up -d postgres`; the init script creates the role
4. `server/scripts/restore.sh alt.dump`, then `docker compose -f server/docker-compose.yml up -d`

**Project name.** The Compose file is now in `server/` and has the fixed name `talvix`. The volume is therefore `talvix_pgdata`.
An earlier volume (`<folder name>_pgdata`) is no longer used, but not deleted either. After the update
an empty database therefore starts until the backup has been restored as above.

**Existing installation without Docker:** create a new role, transfer ownership of the database, schema and all
tables, change the DSN and start with `TALVIX_REQUIRE_RLS=true`.

## 4. Deployment

1. Backup: `server/scripts/backup.sh` or `server\scripts\backup.ps1`; [back up `server/.env` separately](INSTALLATION.md#back-up-serverenv).
2. Update: `server/scripts/update.sh` or `server\scripts\update.ps1`. The build happens before the stop.
   If new transactions are added, run the [installation script](INSTALLATION.md#update) instead: it extends `FULL_ACCESS`
   and adds missing template roles. Existing roles by hand: [Permissions after the update](INSTALLATION.md#permissions-after-the-update).
3. Migrations run at start. Several instances may start at the same time; an advisory lock
   queues them.
4. Check: `/readyz`, log for `WARNUNG`, `server audit-verify`.
5. Steps per version: [From 0.6.0 to 0.7.0](INSTALLATION.md#from-060-to-070), [From 0.5.0 to 0.6.0](INSTALLATION.md#from-050-to-060), [From 0.4.1 to 0.5.0](INSTALLATION.md#from-041-to-050).

Always call Docker Compose with `--env-file server/.env`, otherwise the default password and a
random MFA secret apply. By default, ports 8080, 5432 and 6379 listen only on `127.0.0.1`. `TALVIX_BIND` changes this for
port 8080 only; it is set with `--bind` or `--lan` ([INSTALLATION](INSTALLATION.md#access-on-your-own-network)). PostgreSQL and Redis
always stay local.

**Stop:** SIGTERM or Ctrl+C. The server closes WebSockets, releases locks and ends running
connector runs. After a hard abort, sessions stay valid and locks expire.

**Changeover to the version of 2026-12-23 (not backward compatible):**

- Rename secrets for connectors and webhooks to `TALVIX_CONN_*`.
- Set `TALVIX_IMPORT_DIR` if file connectors are used.
- `TALVIX_OIDC_REDIRECT_URI` is mandatory with OIDC.
- External WebSocket clients must use the `txn_id` from `txn.start` (or omit it).
- `admin.lock_user` without `lock` locks; unlocking needs `"lock": false`.

## 5. Rollback

**From 0.7.0 to 0.6.0** the only way back is the backup from before the update, because 0.7.0 brings migrations 00020 and 00021. The procedure
is the same as below from 0.5.0 to 0.4.1.

**From 0.6.0 to 0.5.0** the old program version is enough, the database is the same.

**From 0.5.0 to 0.4.1** the only way back is the backup from before the update, because 0.5.0 brings migrations 00012 to 00019. Everything
posted after that is lost. The old backup can **not** be restored over the updated database: `restore.*` aborts with
“cannot drop constraint” because new tables refer to the old ones. An empty database is needed. With Docker, `dc` stands for
`docker compose --env-file server/.env -f server/docker-compose.yml`:

```sh
dc stop server
dc exec postgres psql -U postgres -c 'ALTER DATABASE talvix RENAME TO talvix_050' -c 'CREATE DATABASE talvix OWNER talvix'
git checkout v0.4.1
dc up -d postgres
dc up --no-start --build server              # old server, do not start yet: it would otherwise create tables
bash server/scripts/restore.sh server/backups/talvix-….dump
```

The script starts the server at the end. Delete `talvix_050` only once everything has been checked. Without Docker: stop the server, rename
and recreate the database in the same way, provide the old binary, `restore`, start the server. What has been tried is restoring into an empty
database with `pg_restore` 17 and no business data, not the whole procedure with Docker.

From 0.4.1 or 0.4.0 to 0.3.0, the old version of the server is enough, because neither brings a new migration. Older versions:

1. Stop the server.
2. Start the old binary or image. Migration 00005 only adds a column with a default and an index.
   However, an old server writes audit entries as version 1; if they follow newer
   entries, `audit-verify` reports this as a break.
3. It is therefore cleaner to restore the backup from before the update: `server/scripts/restore.sh <file>.dump`, as above into an
   empty database.

**After every restore:** sessions and API keys are back to the state of the backup. Anything ended or revoked after it is valid
again: revoke it once more in the administration under “Sessions” and “API keys”, and check locked users. Then `server audit-verify`.

The restore runs in one transaction: if it fails, the database stays unchanged. Old
plain-text backups (`.sql`) can only be restored into an empty database. `.sql` files created earlier on
Windows were written as ASCII and have lost umlauts.

## 6. Desktop app

- Build the package: `pnpm --filter talvix-client dist`. The package must contain `dist/renderer/index.html` and
  `dist/main/preload.js`.
- White window: one of the two parts is missing, or the app is loading the dev server.
- Saved passwords are stored encrypted with Windows DPAPI in `credentials.json` in the
  user data folder of the app.

## 7. Windows service

`server/scripts/install-service.ps1` registers the console program directly. The server contains no
connection to the service manager, so Windows will probably abort the start with error 1053
(not tried). For permanent operation use Docker or a service wrapper.

## 8. Commands and environment variables

| Command | Purpose |
|---|---|
| `serve` (default), `migrate`, `healthcheck` | start the server, migrations only, check status |
| `bootstrap` | create the client, first administrator, `FULL_ACCESS` and missing template roles |
| `audit-verify` | recalculate audit chains and compare every file in the document archive with its logged hash; exit 1 on a difference |
| `backup [--dir FOLDER] [--keep NUMBER]` | back up all clients, default `backups`; without `--keep` nothing is deleted |
| `backup-verify FILE` | check a backup without a database |
| `restore FILE` | restore into an **empty** database |

With Docker, `docker compose --env-file server/.env -f server/docker-compose.yml run --rm backup` creates a backup. **Backups are not encrypted** and
contain password hashes and TOTP secrets. Schedule, roles, restore and limits: [BACKUP.md](BACKUP.md).

`bootstrap` only affects the client in `TALVIX_BOOTSTRAP_TENANT` and leaves an existing password and existing template roles
unchanged. If the user in `TALVIX_BOOTSTRAP_USERNAME` is missing there, it creates it with all permissions.

| Variable | Default | Meaning |
|---|---|---|
| `TALVIX_DB_DSN` | — (mandatory) | PostgreSQL DSN; role without SUPERUSER/BYPASSRLS |
| `TALVIX_REQUIRE_RLS` | `false` (Compose/Helm: `true`) | refuse to start if the role bypasses client separation |
| `TALVIX_HTTP_ADDR` | `:8080` | HTTP address |
| `TALVIX_MIGRATIONS_DIR` | `db/migrations` | folder of the database migrations |
| `TALVIX_SESSION_TTL` | `8h` | session lifetime (Go duration) |
| `TALVIX_BCRYPT_COST` | `12` (10–14) | bcrypt cost of new passwords |
| `TALVIX_PASSWORD_MIN_LENGTH` | `8` (4–64) | minimum length of new passwords (at most 72 bytes) |
| `TALVIX_MFA_SECRET` | random per process | signs MFA challenges; mandatory with several instances |
| `TALVIX_RATE_LIMIT_PER_MINUTE` | `120` | requests per client address and minute |
| `TALVIX_TRUSTED_PROXIES` | — | CIDR list; `X-Forwarded-For` is only honored from there |
| `TALVIX_METRICS_TOKEN` | — | bearer token for `/metrics`; empty = open |
| `TALVIX_WEB_DIR` | — (Docker: `/app/web`) | folder of the built web interface; empty = do not serve |
| `TALVIX_ALLOWED_ORIGINS` | dev defaults | comma-separated additional browser origins for REST and `/ws`; the server's own address is always allowed |
| `TALVIX_BOOTSTRAP_TENANT`, `_USERNAME`, `_PASSWORD` | — | first administrator for `bootstrap` |
| `TALVIX_IMPORT_DIR` | — | mandatory for file connectors |
| `TALVIX_CONN_*` | — | secrets for connectors and webhooks ([CONNECTOR_API.md](CONNECTOR_API.md)) |
| `TALVIX_OIDC_ISSUER`, `_CLIENT_ID`, `_CLIENT_SECRET_ENV`, `_REDIRECT_URI`, `_CLIENT_ORIGIN`, `_JIT_PROVISIONING` | — | SSO by OIDC; `_REDIRECT_URI` is then mandatory |
| `TALVIX_LDAP_URL`, `_BASE_DN`, `_BIND_DN`, `_BIND_PASSWORD_ENV`, `_JIT_PROVISIONING` | — | LDAP logon |
| `TALVIX_REDIS_ADDR` | — | Redis address (currently configuration only) |
| `TALVIX_FAMILIAR_CODES` | `true` | `false`: only TALVIX's own action codes, without short codes such as `ME21N` |
| `TALVIX_UI_SCRIPTING` | `false` | `true`: users may record and play back entries if they also switch it on in the client |
| `TALVIX_ELSTER_PROVIDER` | `mock` | `eric` submits through ERiC; `mock` sends nothing |
| `TALVIX_ERIC_BRIDGE`, `TALVIX_ERIC_HOME` | — | helper program and ERiC folder |
| `TALVIX_ELSTER_CERT`, `TALVIX_ELSTER_PIN`, `TALVIX_ELSTER_HERSTELLER_ID` | — | certificate, PIN, manufacturer ID; apply to all clients |
| `TALVIX_ELSTER_TEST` | test | only `false` submits for real |
| `TALVIX_GDPDU_DTD` | — | DTD for the auditor export `ZGOBD` |
| `TALVIX_LOG_LEVEL` | `info` | log level |

`TALVIX_DB_ADMIN_DSN` is used only by the `backup` command (without it, `TALVIX_DB_DSN`) and by the scripts for backup, restore and demo data without Docker.
The role must be allowed to bypass row-level security, see [BACKUP.md](BACKUP.md#roles). Template: [server/.env.example](../../server/.env.example).

For Compose only:

| Variable | Default | Meaning |
|---|---|---|
| `TALVIX_BIND` | `127.0.0.1` | IPv4 address on which port 8080 listens; `0.0.0.0` = all networks, unencrypted. Switches `--bind`, `--lan` |
| `TALVIX_PORT` | `8080` | port of the server on the computer. Switch `--port` |
| `TALVIX_DB_PORT`, `TALVIX_REDIS_PORT` | `5432`, `6379` | ports of PostgreSQL and Redis, always only on `127.0.0.1` |
| `TALVIX_DOMAIN` | `localhost` | name or IP for HTTPS through Caddy. Switch `--domain` |
| `TALVIX_BACKUP_TARGET` | volume `backups` | folder for `run --rm backup` |
| `TALVIX_BACKUP_KEEP` | `14` | number of backups kept |
| `POSTGRES_PASSWORD` | `talvix`, the script generates a random value | database password; belongs to the existing volume |

## 9. Known limits

Check before productive use. Functional limits are in the [user manual](USER-MANUAL.md#10-limits).

**Permissions and secrets**

| Limit | What to do |
|---|---|
| The permission `role/* change` effectively allows full administration. `tenant/*` and global system messages reach beyond your own client | grant only to operators |
| TOTP secrets are stored unencrypted in the database, backups are unencrypted | protect the database and backups like credentials |
| The client keeps the session token in the local storage of the app or browser | lock workstations, keep `TALVIX_SESSION_TTL` short |
| With `--lan`, passwords and session tokens cross the network unencrypted | trusted network only, otherwise [HTTPS](INSTALLATION.md#tls-and-domain) |
| The audit log contains no password logons, failed attempts or transaction starts. Entries from before migration 00005 can only be checked for chaining, not for content | log logons at the proxy if needed |

**Logon through external systems**

- OIDC and LDAP match people only by user name; the client comes from the request. TALVIX's own two-factor prompt
  is skipped. Both are off by default and have not been tested against real counterparts: try them yourself before switching them on.

**Connectors and webhooks**

- Anyone who may create them can address services on the internal network and on the server itself. Only link-local (including
  cloud metadata), multicast and unspecified addresses are blocked. `TALVIX_CONN_*` applies to all clients together. If clients belong to
  third parties, do not grant this permission, or limit outgoing traffic with a firewall.
- Webhooks are sent once, without retries. Connector runs end after 10000 rows without notice.

**Several instances and restarts**

- Counters for requests and failed attempts are in memory: each instance counts for itself, and a restart resets them. Redis can be
  configured but is not used.
- Open transactions are in the memory of one instance. Several instances therefore need a fixed assignment of clients
  (sticky sessions), and a restart ends open entries. After a lost connection, a document stays locked for up to 2 minutes.

**UI scripting**

- Off by default. Scripts run with the permissions of the person logged on. The server cannot distinguish a modified client that does not
  report its run from manual entries.

Installation options that have not been tried: [INSTALLATION.md](INSTALLATION.md#known-limits).
