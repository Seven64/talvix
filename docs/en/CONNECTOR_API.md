# Connectors

[Deutsch](../CONNECTOR_API.md) · **English**

**As of:** 2026-12-24. For everyone connecting external data. Logon and error format: [PROTOCOL.md](PROTOCOL.md).
`GET /api/v1/admin/connectors/catalog` returns the valid list including example configuration.

## Procedure

The administration creates an instance (`connector_id`, `config`, `mapping`, `schedule_interval_minutes`) → test →
run (manually with `dry_run` or by schedule) → rows in the staging table
(`GET …/connectors/runs/{runId}/rows`). Runs end after 120 s at the latest. The schedule is checked every 30 s;
with several instances, exactly one takes the run.

## Secrets

Configurations never contain secrets, only names of environment variables (`token_env`, `dsn_env`, …).
Only names with the prefix `TALVIX_CONN_` are allowed. The same applies to `secret_env` of webhooks;
if the variable is missing, the webhook is not sent.

## Files and network

- File connectors work only below `TALVIX_IMPORT_DIR`.
- Outgoing HTTP calls to link-local, multicast and unspecified addresses are blocked. Private networks can be reached.
- PostgreSQL sources are queried read-only.

## Not included

Oracle, ODBC, SFTP, SMB, IMAP, MQTT and SQLite are in the catalog but report “not supported”: their
drivers are not part of the program.

## Limits

- A run ends after 10000 rows without pointing this out.
- Webhooks are sent once, without retries.
- XLSX, LDIF and CSV are read only in simple form. Check with `dry_run` and your own files before use.
- Operation and security: [RUNBOOK, section 9](RUNBOOK.md#9-known-limits).

## SSO

OIDC (`TALVIX_OIDC_*`) and LDAP (`TALVIX_LDAP_*`, `POST /api/v1/auth/ldap`) are active. Other providers under
`/api/v1/auth/sso/{provider}` answer with 501.
