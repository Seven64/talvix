# Connectoren

**Stand:** 2026-12-23. Code: `server/internal/connector/`, REST: `server/internal/api/connectors.go`.
`GET /api/v1/admin/connectors/catalog` liefert die gültige Liste samt Beispielkonfiguration.

## Ablauf

Verwaltung legt eine Instanz an (`connector_id`, `config`, `mapping`, `schedule_interval_minutes`) → Test →
Lauf (manuell mit `dry_run` oder per Zeitplan) → Zeilen in der Staging-Tabelle
(`GET …/connectors/runs/{runId}/rows`). Läufe enden spätestens nach 120 s. Der Zeitplan wird alle 30 s geprüft;
bei mehreren Instanzen übernimmt genau eine den Lauf.

## Secrets

Konfigurationen enthalten nie Secrets, sondern Namen von Umgebungsvariablen (`token_env`, `dsn_env`, …).
Zulässig sind nur Namen mit dem Präfix `TALVIX_CONN_` (ADR-0010). Dasselbe gilt für `secret_env` von Webhooks;
fehlt die Variable, wird der Webhook nicht gesendet.

## Dateien und Netz

- Datei-Connectoren arbeiten nur unter `TALVIX_IMPORT_DIR`.
- Ausgehende HTTP-Aufrufe zu Link-Local-, Multicast- und unspezifizierten Adressen sind gesperrt.

## Nicht enthalten

Oracle, ODBC, SFTP, SMB, IMAP, MQTT und SQLite stehen im Katalog, melden aber „nicht unterstützt“: Ihre
Treiber sind nicht Teil des Builds. Einen neuen Connector fügt man hinzu, indem man das Interface `Connector`
implementiert (Grundgerüst: `Base`) und ihn in der Registry anmeldet.

## SSO

Aktiv sind OIDC (`TALVIX_OIDC_*`) und LDAP (`TALVIX_LDAP_*`, `POST /api/v1/auth/ldap`). Andere Anbieter unter
`/api/v1/auth/sso/{provider}` antworten mit 501.
