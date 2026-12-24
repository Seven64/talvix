# ADR-0010 — Connector-Secrets nur mit Präfix, ausgehende Verbindungen gefiltert

**Status:** vorgeschlagen (umgesetzt, Bestätigung durch Auftraggeber offen) · **Datum:** 2026-12-23 · **Bezug:** GAPS G-13

## Kontext

Connectoren und Webhooks nennen Umgebungsvariablen, aus denen der Server Secrets liest. Der Name war frei
wählbar. Mit `dsn_env: TALVIX_DB_DSN` konnte ein Mandanten-Admin deshalb die Datenbank des Servers als Quelle
nutzen und fremde Mandanten lesen; andere Variablen ließen sich an beliebige URLs senden.

## Entscheidung

1. Referenzierbar sind nur Variablen mit dem Präfix `TALVIX_CONN_`.
2. PostgreSQL-Quellen laufen in einer Nur-Lese-Transaktion.
3. Datei-Connectoren brauchen `TALVIX_IMPORT_DIR` und können es auch über Symlinks nicht verlassen.
4. HTTP-Ziele werden beim Verbindungsaufbau geprüft: Link-Local (Cloud-Metadaten), Multicast und
   unspezifizierte Adressen sind gesperrt. Private Netze bleiben erlaubt, weil interne Systeme übliche Ziele sind.

## Folgen

- Bestehende Konfigurationen mit anderen Variablennamen müssen umbenannt werden.
- `TALVIX_CONN_*` gilt für alle Mandanten gemeinsam; eine Trennung je Mandant fehlt.
