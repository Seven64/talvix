# Protokoll

**Dokumentversion:** 0.2 · 2026-12-23 · Phase 1/2
**Bezug:** ADR-0004 (JSON zuerst, später Protobuf), `docs/ARCHITECTURE.md` §7, `docs/GAPS.md` G-06
**Geltung:** Client↔Server-Kommunikation (WebSocket) und externe REST/OData-Schnittstelle

---

## 0. Implementierter Stand (maßgeblich für Clients)

Die Abschnitte 1 bis 8 enthalten auch Geplantes. Nicht umgesetzt sind Codegenerierung, `idempotency_key`, OData,
RFC 7807 und der Versions-Handshake.

```json
{ "op": "txn.start", "req_id": "1", "channel": "dialog", "payload": { "action_code": "MM.PUR.001" } }
{ "op": "response", "req_id": "1", "payload": { "txn_id": "…", "screen": { } } }
{ "op": "error", "req_id": "1", "error": { "code": "LOCK_CONFLICT", "message": "…" } }
```

- Anmeldung innerhalb von 5 s: `auth.login` mit `{ "token": "…", "language": "de" }`, Antwort `auth.ok` mit
  `{ "scripting": false }` (Schalter `TALVIX_UI_SCRIPTING`).
- Sprache: `de` (Vorgabe) oder `en`, je Verbindung. `session.language` mit `{ "language": "en" }` schaltet um; danach
  liefert `screen.render` mit `txn_id` jede offene Maske in der neuen Sprache. Übersetzt werden alle festen Texte, nie
  Eingaben und Stammdaten. HTTP-Antworten folgen `Accept-Language`.
- Zahlen: Felder und Spalten vom Typ `DEC` nehmen nur nicht negative Zahlen an (`1234,5`, `1234.5`, `1.234,50`, höchstens
  `decimals` Nachkommastellen), `NUMC` nur Ziffern. Der Server prüft das unabhängig vom Client.
- Der Server pingt alle 30 s und trennt nach 60 s ohne Lebenszeichen. Eine Operation darf 30 s dauern.
- Token und Kontostatus werden bei jeder Operation geprüft.
- `txn.start` liefert die `txn_id`. `screen.input` nutzt sie; ohne Angabe gilt die zuletzt gestartete.
  Unbekannte IDs ergeben `TXN_NOT_ACTIVE`, höchstens 50 Transaktionen je Verbindung sind offen (`TXN_LIMIT`).
- `txn.catalog` (ohne Payload) liefert `{ "items": [{ "code", "alias", "title", "group" }], "familiar": true }`, nur
  Transaktionen mit Recht `transaction/<Code>/execute`. `code` wird angezeigt, `alias` ist der andere startbare Code.
- `txn.start` nimmt vertraute Kürzel und eigene Codes an. Mit `TALVIX_FAMILIAR_CODES=false` ist `alias` leer, Kürzel
  ergeben `TXN_UNKNOWN_CODE` und Masken-IDs tragen den eigenen Code. Rechte hängen immer am registrierten Kürzel.
- Unbekannte Codes ergeben `TXN_UNKNOWN_CODE`, bekannte ohne Recht `AUTHZ_DENIED`. Bekannt ist ein Code mit Programm
  oder mit einem im Mandanten angelegten Berechtigungsobjekt `transaction/<Code>`.
- `txn.end` mit `{ "txn_id": "…" }` beendet und entsperrt, auch mehrfach ohne Fehler und auch für wartende Transaktionen
  derselben Session.
- Die OK-Codes `CANCEL`, `F12`, `EXIT`, `/N`, `/NEX` beenden ebenfalls; die Antwort enthält
  `"navigate": { "action": "back" }`. `BACK` und `F3` gehen eine Maske zurück und beenden erst auf der ersten.
- `screen.input` trägt `field_values`, bei editierbaren Tabellen `table_control_data: { "name": [["Zelle", …], …] }`
  (alle Zeilen, Spaltenreihenfolge) und bei `PICK` `pick: { "table": "…", "row": 0 }` (Index laut Server).
- Bedienfehler sind keine Protokollfehler: Die Antwort ist dieselbe Maske mit den Eingaben und einer Meldung vom Typ `E`.
- `valuehelp.query` mit `{ "txn_id", "name", "query" }` liefert `{ "values": [{ "value", "text" }] }`, höchstens 100.
  Erlaubt sind nur Hilfen der aktuellen Maske, sonst `TXN_REJECTED`.
- `step` zählt die ausgeführten Dialogschritte. `txn.start` liefert 0, jede Antwort auf `screen.input` den neuen Stand.
  Schickt der Client `step` in `screen.input` mit und weicht er ab, führt der Server nichts aus: `TXN_OUT_OF_SYNC`.
- Verbindungsabbruch: Offene Transaktionen samt Sperren warten 2 Minuten auf ihre Session, höchstens 50 je Benutzer
  (die älteste weicht) und 2000 je Server. `txn.resume` mit `{ "txn_ids": ["…"] }` liefert
  `{ "txns": [{ "txn_id", "screen", "step" }], "missing": ["…"] }`. Mandant, Benutzer und Session müssen übereinstimmen,
  sonst steht die ID in `missing`. Hält noch eine unbemerkt abgebrochene Verbindung die Transaktion, wird sie getrennt.
- Der Client wiederholt nie selbst. Gleicher `step`: Die letzte Aktion kam nicht an. Höherer `step`: Sie wurde
  ausgeführt, es gilt die gelieferte Maske. In `missing`: Das Ergebnis ist unbekannt und vom Benutzer zu prüfen.
- Sofort enden Transaktionen, wenn der Client mit Code 1000 oder 1001 schließt, bei `auth.logout`, bei ungültiger
  Session und beim Herunterfahren des Servers. Die Session selbst bleibt beim Trennen gültig.
- UI-Scripting spielt Eingaben über `txn.start` und `screen.input` ab, mit den Rechten, Sperren und Prüfungen des Benutzers.
  `script.start` mit `{ "name", "steps" }` (Name bis 80 druckbare Zeichen, 1 bis 200 Schritte) liefert `{ "run_id" }`,
  `script.end` nimmt `{ "run_id", "result", "steps_done" }` mit `done`, `stopped` oder `failed`. Beide schreiben ins Audit-Log
  (`script_start`, `script_end`), nie Feldwerte; endet die Verbindung im Lauf, trägt der Server `disconnected` ein.
  Ohne Schalter: `SCRIPT_DISABLED`. Je Verbindung ein Lauf (`SCRIPT_RUNNING`). Im Lauf ergeben `SU01` und `admin.*`
  `SCRIPT_FORBIDDEN`. Eingaben eines Skripts, das keinen Lauf meldet, kann der Server nicht von Handeingaben unterscheiden.
- `admin.lock_user` sperrt, `"lock": false` entsperrt. Gelöschte Benutzer ergeben in beiden Fällen
  `CONFLICT_USER_DELETED`, über REST (`/admin/users/{id}/lock` und `/unlock`) mit Status 409.

REST liegt unter `/api/v1` (dazu `/scim/v2/Users`). Fehler: `{ "code", "message", "type" }`. Neu sind
`CONFLICT_DUPLICATE` (409), `MFA_ALREADY_ENABLED` (409), `VALIDATION_INVALID_VALUE` und `VALIDATION_SECRET_ENV` (400)
sowie `AUTHZ_SESSION_REQUIRED` (MFA-Verwaltung und Passwortwechsel nicht per API-Key).

- `POST /auth/password` mit `{ "current_password", "new_password" }` ändert das eigene Passwort und beendet alle anderen
  Sessions des Benutzers; Antwort `{ "status": "password_changed" }`. Fehler: `VALIDATION_REQUIRED` und
  `VALIDATION_PASSWORD_POLICY` (400), `AUTHN_INVALID_CREDENTIALS` (401), `AUTHZ_EXTERNAL_USER` (403, Konto aus OIDC, LDAP
  oder SCIM ohne lokales Passwort), `RATE_LIMITED` (429, nach 5 Versuchen in 15 Minuten je Benutzer).
- `GET /admin/audit` und `/admin/audit/export` liefern zu `actor` den Benutzernamen in `actor_name` (CSV: letzte Spalte).
  Der Filter `actor` nimmt Benutzername oder Kennung. Der Export hat keine Obergrenze; scheitert er unterwegs, bricht der
  Server die Verbindung ab, statt eine verkürzte Datei zu liefern.

 `server/proto/openapi.yaml` beschreibt nur einen
Teil der Routen (GAPS G-18).

## 1. Grundprinzipien

1. **Eine Nachrichtenquelle.** Alle Nachrichten-Typen werden in einer zentralen
   Spezifikation (`server/proto/messages.json` → später `server/proto/messages.proto`) definiert;
   Server (Go) und Client (TypeScript) generieren daraus ihre Typdefinitionen
   (`ogen`/`oapi-codegen` bzw. `openapi-typescript`). Kein Drift zwischen den Seiten.
2. **JSON zuerst.** Phase 1–3 nutzen lesbare JSON-Frames auf dem WebSocket (Debugging,
   Vertrags-Tests). Protobuf erst nach Performance-Messung (Phase 4/5, G-06).
3. **Jede Antwort trägt eine Korrelations-ID.** Requests sind idempotent, wo fachlich
   sinnvoll (Idempotenz-Key, §5).
4. **Server ist autoritativ.** Der Client zeigt nur an; Berechtigungs- und
   Eingabeprüfungen erfolgen serverseitig (M1, `docs/PRODUCT.md` §7.1).

## 2. Transport

| Schnittstelle | Transport | Nutzung |
|---|---|---|
| Primär | WebSocket Secure (wss://) | Dialog-Schritte, Screen-Updates, Events |
| Sekundär | HTTPS REST/OData | externe Systeme, API-Clients (Token-Auth) |

- Ping/Pong alle 30 s; Inaktivität > 120 s → Verbindung wird serverseitig geschlossen,
  Session bleibt erhalten (Resume, §6).
- Max. Frame-Größe: 4 MiB (JSON), konfigurierbar.

## 3. Nachrichten-Envelope (JSON)

Jeder WebSocket-Frame ist ein JSON-Objekt:

```json
{
  "id": "a1b2c3d4",            // Client-seitige Korrelations-ID (UUID, Pflicht bei request)
  "type": "request|response|event|error",
  "channel": "dialog|batch|spool|message|admin",
  "op": "screen.render",        // Operation (bei request)
  "payload": { ... },           // typisiert je op
  "tenant": "mandant-001",      // bei request: serverseitig gesetzt/validiert
  "ts": "2026-12-15T08:00:00Z"  // Server-Zeitstempel
}
```

- `request` → immer genau eine `response` (mit gleicher `id`) oder `error`.
- `event` → serverseitig initiiert (z. B. `lock.changed`, `job.finished`), keine Antwort erwartet.
- `error` → strukturierter Fehler (§5).

## 4. Operationen (Kern, Phase 1–3)

| `op` | Richtung | Zweck |
|---|---|---|
| `auth.login` | req→resp | Anmeldung (OIDC-Token oder Credentials+MFA) |
| `auth.logout` | req→resp | Sitzung beenden |
| `session.resume` | req→resp | WebSocket-Reconnect mit Session-Resume |
| `txn.start` | req→resp | Transaktion per Aktionscode starten (`DOMÄNE.OBJEKT.NR`) |
| `txn.end` | req→resp | Transaktion beenden, Sperre freigeben |
| `txn.resume` | req→resp | Offene Transaktionen nach einem Verbindungsabbruch fortsetzen |
| `script.start`, `script.end` | req→resp | Beginn und Ende eines Skriptlaufs freigeben und protokollieren |
| `screen.render` | resp/event | Screen-Modell inkl. Felder, Table Controls, GUI-Status senden |
| `screen.input` | req→resp | PAI: Feldwerte/OK-Code senden; serverseitige Prüfung |
| `screen.delta` | event | Delta-Update einzelner Felder (nicht ganzer Screen) |
| `valuehelp.query` | req→resp | Werte zu einem Feld der aktuellen Maske (F4) |
| `list.render` | req→resp/event | ALV-ähnliche Liste: Spalten, Zeilen, Layout |
| `list.action` | req→resp | Sortieren/Filtern/Summe/Export anstoßen |
| `msg.show` | event | Meldung (Typ E/W/I/S/A/X) an Client |
| `admin.*` | req→resp | Admin-Operationen (Sperrliste, Benutzer) — eigene Berechtigungsobjekte |

Vollständige Message-Katalog: `server/proto/messages.json` (generierte Quelle).

## 5. Fehler- und Idempotenzmodell

Fehler-Antwort:

```json
{ "id": "...", "type": "error", "code": "AUTHZ_DENIED", "message": "...",
  "severity": "error", "details": { "object": "...", "activity": "..." } }
```

Fehlercodes (Klassen):

| Präfix | Bedeutung |
|---|---|
| `AUTHN_*` | nicht authentifiziert / Token abgelaufen |
| `AUTHZ_*` | keine Berechtigung (serverseitig erzwungen) |
| `VALIDATION_*` | Eingabeprüfung serverseitig abgelehnt |
| `LOCK_*` | Sperrkonflikt (Enqueue/Dequeue) |
| `TENANT_*` | Mandantenfehler (z. B. RLS-Verstoß) |
| `TXN_*` | Transaktions-/Verbuchungsfehler (Rollback) |
| `BUSY` / `RATE_LIMITED` | temporär nicht verfügbar |
| `INTERNAL` | interner Fehler (mit Korrelations-ID ins Log) |

**Idempotenz:** Schreibende Requests können `idempotency_key` tragen. Der Server
speichert das Ergebnis des ersten Aufrufs (pro Mandant) und liefert bei Wiederholung
dasselbe Ergebnis zurück (entscheidend für Retry nach Netzwerkfehler, RFC-ähnliche
Aufrufe).

## 6. Sitzungs- und Reconnect-Semantik

- Nach `auth.login` erhält der Client ein Session-Token (HttpOnly-Cookie für Web,
  Secure-Storage für Desktop) + Session-ID (serverseitig, mit Mandant gebunden).
- WebSocket-Auth: Das Token wird **nicht** in der URL transportiert, sondern als
  erste Nachricht (`auth.login` mit `{token}`) direkt nach dem Upgrade gesendet;
  der Server antwortet mit `auth.ok`. Vorher sind keine Operationen möglich
  (Zeitfenster 5 s). Browser-Origin wird gegen `TALVIX_ALLOWED_ORIGINS` geprüft.
- WebSocket-Trennung: umgesetzt ist `txn.resume`, siehe Abschnitt 0.
- Server-Neustart (Roll-out): laufende Dialogschritte werden serverseitig
  abgeschlossen oder mit `TXN_ROLLED_BACK` beendet.

## 7. REST/OData (externe Schnittstelle)

- Basis: `/odata/v1/...`, serverseitig generiert aus derselben OpenAPI-Quelle
  (`server/proto/openapi.yaml` → `ogen` für Go-Handler, `openapi-typescript` für Client).
- Auth: Bearer-Token (OIDC) oder API-Key (Service-Account); Mandant im Token/Key.
- Idempotenz-Keys auch hier (Header `Idempotency-Key`).
- Fehlerformat: RFC 7807 (Problem Details) mit `code` wie in §5.

## 8. Versionierung

- Protokoll-Version im Handshake (`hello`/`hello-ack` mit `proto_version`).
- Rückwärtskompatible Änderungen: nur additive Felder/Operationen.
- Breaking Changes nur mit Major-Version und Migrationsleitfaden (Phase 6+).
