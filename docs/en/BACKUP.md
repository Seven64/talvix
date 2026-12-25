# Backup and restore

[Deutsch](../BACKUP.md) · **English**

For administrators. The server backs up, verifies and restores the database itself, without `pg_dump`. This also works in the
Docker image, which contains no other tools.

| Command | Purpose |
|---|---|
| `backup [--dir FOLDER] [--keep NUMBER]` | backs up all clients to `FOLDER/talvix-<UTC time>.tvxbak` (default `backups`) |
| `backup-verify FILE` | checks a file completely, without a database |
| `restore FILE` | restores into an **empty** database |

Exit code 0 means success, otherwise 1 with a message in the log.

**Not in the backup:** `server/.env` with the secrets, the roles and passwords of PostgreSQL, TLS certificates and the folder
`TALVIX_IMPORT_DIR`. [Back up `server/.env` separately](INSTALLATION.md#back-up-serverenv).

## Which method for what

| | Server commands (`.tvxbak`) | Scripts `backup.*`, `restore.*` (`.dump`) |
|---|---|---|
| Needs | only the server | `pg_dump` and `pg_restore` (with Docker, in the `postgres` container) |
| Checksums, files and audit chains verified | yes, when backing up and restoring | no |
| Target when restoring | only an empty database | **overwrites** the existing one |
| Delete old backups | `--keep` | no |
| Intended for | regular backup, moving, Kubernetes | backup before an update (`update.*` calls it), quick way back |

The formats are not interchangeable. Both contain the same data.

## Roles

The backup reads all clients and therefore needs a role in `TALVIX_DB_ADMIN_DSN` that may bypass row-level security. With
any other role it aborts instead of writing an empty file. In Docker this is `postgres` automatically. Otherwise a role
that may only read is enough:

```sql
CREATE ROLE talvix_backup LOGIN NOSUPERUSER BYPASSRLS PASSWORD '…';
GRANT pg_read_all_data TO talvix_backup;
```

The restore, conversely, uses the normal server role from `TALVIX_DB_DSN` (without SUPERUSER and BYPASSRLS). It must own the empty
database. It creates all tables itself, and the server then works without further rights. Grant your own additional rights (`GRANT` for
reporting) again afterwards.

## Docker

```bash
docker compose --env-file server/.env -f server/docker-compose.yml run --rm backup
```

The backup is stored in the volume `talvix_backups`; the last 14 are kept (`TALVIX_BACKUP_KEEP`). Running operation is not
disturbed. The image must be up to date first, which it is after every installation and every update.

**A volume on the same disk is not yet a backup.** Either enter a folder on another device in `server/.env`.
On Linux it must belong to the UID of the container:

```bash
sudo install -d -m 700 -o 65532 -g 65532 /mnt/nas/talvix
# server/.env
TALVIX_BACKUP_TARGET=/mnt/nas/talvix
```

Or copy the files out of the volume:

```bash
docker run --rm -v talvix_backups:/from:ro -v "$PWD:/to" postgres:16-alpine sh -c 'cp /from/*.tvxbak /to/'
```

`uninstall-docker --delete-data` can also delete the volume `talvix_backups`; copy the files out first.

### Restore

The old database is renamed and kept as a way back. In the commands, `dc` stands for
`docker compose --env-file server/.env -f server/docker-compose.yml`.

```bash
dc run --rm backup backup-verify /backups/talvix-20260115T021500Z.tvxbak
dc stop server
dc exec postgres psql -U postgres -c 'ALTER DATABASE talvix RENAME TO talvix_old' -c 'CREATE DATABASE talvix OWNER talvix'
dc run --rm backup restore /backups/talvix-20260115T021500Z.tvxbak
dc start server
```

Check: log on, then `dc exec server /app/server audit-verify`. Only then delete the old database:
`dc exec postgres psql -U postgres -c 'DROP DATABASE talvix_old'`.

## Without Docker

Windows, in PowerShell in the `server` folder:

```powershell
$env:TALVIX_DB_ADMIN_DSN = 'postgres://talvix_backup:…@127.0.0.1:5432/talvix?sslmode=disable'
.\talvix-server.exe backup --dir D:\Backups\talvix --keep 14
```

Linux: `TALVIX_DB_ADMIN_DSN=… ./talvix-server backup --dir /srv/backups/talvix --keep 14`

To restore, stop the server, rename and recreate the database as above, then call `talvix-server restore FILE` with `TALVIX_DB_DSN` and
`TALVIX_MIGRATIONS_DIR` (default `db/migrations`).

On Linux only the owner may read the file (`0600`). On Windows the rights of the target folder apply: restrict it to administrators and
the account running the backup.

## Schedule

TALVIX has no scheduler of its own; the computer starts the backup.

**Linux with Docker**, `crontab -e`. Every run produces output; the exit code is what counts for the alarm:

```cron
15 2 * * * cd /opt/talvix && docker compose --env-file server/.env -f server/docker-compose.yml run --rm -T backup >> /var/log/talvix-backup.log 2>&1 || logger -p user.err "TALVIX backup failed"
```

**Windows**, set up once as administrator. With Docker Desktop the account must be logged in, because Docker does not run otherwise:

```powershell
$arguments = 'compose --env-file server\.env -f server\docker-compose.yml run --rm -T backup'
$action = New-ScheduledTaskAction -Execute 'docker.exe' -Argument $arguments -WorkingDirectory 'C:\talvix'
$time = New-ScheduledTaskTrigger -Daily -At 02:15
$rules = New-ScheduledTaskSettingsSet -StartWhenAvailable
Register-ScheduledTask -TaskName 'TALVIX Backup' -Action $action -Trigger $time -Settings $rules
```

Without Docker, `-Execute` is the path to `talvix-server.exe` and `-Argument` is `'backup --dir D:\Backups\talvix --keep 14'`. Create the
variable `TALVIX_DB_ADMIN_DSN` for this as an environment variable of the account running it; do not write it into the call. In the
Task Scheduler, “Last Run Result” shows the exit code.

**Kubernetes:** the Helm chart contains a CronJob, off by default.

```bash
kubectl create secret generic talvix-backup --from-literal=TALVIX_DB_ADMIN_DSN='postgres://talvix_backup:…@postgres:5432/talvix'
helm upgrade erp server/infra/helm/talvix --reuse-values --set backup.enabled=true
```

Schedule, retention and storage are under `backup` in `values.yaml`. If the storage class only binds volumes on first
use, call `helm` without `--wait`. The PVC is kept after `helm uninstall`. To restore, start a pod with the same
image, the PVC, `TALVIX_DB_DSN` and `args: ["restore", "/backups/…"]` while the deployment is scaled to 0.

**Trying it out is part of it:** restore a file into a test database at least once a quarter.

## What is checked

- **Backup:** all tables come from a single snapshot. New tables are included automatically. The command then reads
  the whole file back, and only then does it get its name. Until then it is called `….part`. Existing files are never overwritten.
- **Retention:** `--keep` deletes only files that come from this command by name and content, and only after a
  successful backup. Several installations need separate folders, otherwise their files are counted together.
- **Verifying a file:** overall checksum, row count and SHA-256 per table, every stored document file against its own hash.
- **Restore:** first the whole file, then the schema at the version backed up, then the data in one transaction.
  Rows, checksums, foreign keys, number ranges and audit chains must match, otherwise nothing is taken over. Finally,
  the migrations run up to the current version. After an error, delete and recreate the database.
- **Audit chain already broken before:** the backup warns and records it; the restore takes it over unchanged.

## Limits

- The checksums detect transfer errors and files that were truncated or changed by accident. Anyone who deliberately forges a file can
  recalculate them. Only a storage location where files can no longer be changed protects against that. Keeping the checksum from the log
  separately helps as evidence.
- **The file is not encrypted.** It contains password hashes, TOTP secrets and all business data. Take it off-site only on
  an encrypted medium or, for example, with [age](https://age-encryption.org): `age -r age1… -o x.tvxbak.age x.tvxbak`. Keep the
  key separately. There is deliberately no built-in encryption.
- Sessions and API keys are included. Anything logged off or revoked after the backup is valid again after the restore. After
  a security incident, end all sessions and reissue keys afterwards.
- Tables outside the `public` schema, materialized views and large objects are not included. The log reports tables and views
  as a warning, large objects not at all. TALVIX uses none of these.
- A backup can only be restored with the same or a newer version of TALVIX. First update databases older than migration 5
  with `migrate`.
- During the backup, a migration that changes tables has to wait. Therefore do not schedule updates in that window.
- A run that was aborted hard (power failure) can leave a `….part` file. It is unusable and may be deleted.
- If there is a failure between two backups, the new documents are lost. If you cannot accept that, additionally set up
  WAL archiving in PostgreSQL.
