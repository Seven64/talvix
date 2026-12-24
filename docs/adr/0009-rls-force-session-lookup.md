# ADR-0009 — RLS per FORCE erzwingen; Session-Lookup mandantenlos per Token-Hash

**Status:** angenommen · **Datum:** 2026-12-18 · **Bezug:** ADR-0003, GAPS G-09, Migration `00003_rls_hardening.sql`

## Kontext

Die Mandantentrennung (ADR-0003) beruhte auf `ENABLE ROW LEVEL SECURITY` mit
Policy `tenant_id = current_setting('app.tenant_id')::uuid`. Zwei Probleme:

1. Der Tabellen-Eigentümer (der App-DB-User) umgeht RLS, solange kein
   `FORCE ROW LEVEL SECURITY` gesetzt ist — die Trennung war also faktisch
   nicht erzwungen, nur Konvention im Code.
2. Ohne gesetzten Mandanten-Kontext wirft der Cast `''::uuid` einen Fehler.
   Codepfade, die den Mandanten erst aus einem Token ermitteln
   (`ValidateSession`), konnten die `session`-Tabelle daher gar nicht lesen.

## Entscheidung

1. **FORCE ROW LEVEL SECURITY** auf allen Mandantentabellen; Policies sind
   fail-closed formuliert:
   `tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid`
   (kein gesetzter Mandant ⇒ keine Zeilen, kein Fehler).
2. Die **`session`-Tabelle ist von RLS ausgenommen** (Capability-Lookup per
   SHA-256-Hash eines 256-Bit-Zufallstokens). Alle Folgenden Zugriffe laufen
   mit dem so ermittelten Mandanten per `WithTenant`.
3. Serverseitig ist `WithTenant` Pflicht für Anwendungsdaten und lehnt eine
   fehlende Mandanten-ID (`uuid.Nil`) ab, statt still ohne RLS weiterzulaufen.

## Folgen

- Jeder DB-Zugriff ohne Mandanten-Kontext schlägt jetzt sichtbar fehl
  (fail-closed) statt still falsche Ergebnisse zu liefern.
- Vor OIDC-Einführung (Phase 2.4) ist zu prüfen, ob der mandantenlose
  Session-Lookup durch einen IdP-Lookup ersetzt wird (GAPS G-09).
