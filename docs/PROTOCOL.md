# Protokoll

**Stand:** 2026-12-26, Version 0.7.0. Für Integratoren: So spricht ein eigener Client mit dem TALVIX-Server.

| Schnittstelle | Adresse | Zweck |
|---|---|---|
| WebSocket | `/ws` | Dialoge: Transaktionen starten, Masken ausfüllen, Belege buchen |
| REST | `/api/v1`, `/scim/v2/Users` | Anmeldung, Verwaltung, Audit-Log, Connectoren, Dateien, Kasse |

Der Server ist maßgeblich: Rechte, Sperren und Eingaben prüft er bei jeder Aktion selbst. Entfernt immer `wss` und `https`
verwenden ([TLS](INSTALLATION.md#tls-und-domain)).

## WebSocket

Jede Nachricht ist ein JSON-Objekt, höchstens 1 MiB groß. Der Client vergibt `req_id`, die Antwort trägt dieselbe.

```json
{ "op": "txn.start", "req_id": "1", "channel": "dialog", "payload": { "action_code": "MM01" } }
{ "op": "response", "req_id": "1", "payload": { "txn_id": "…", "screen": { } } }
{ "op": "error", "req_id": "1", "error": { "code": "LOCK_CONFLICT", "message": "…" } }
```

| `op` | Zweck |
|---|---|
| `auth.login`, `auth.logout` | Verbindung anmelden, Sitzung beenden |
| `session.language` | Sprache umschalten |
| `txn.catalog` | startbare Transaktionen auflisten |
| `txn.start`, `txn.end` | Transaktion starten, beenden und entsperren |
| `txn.resume` | offene Transaktionen nach einem Verbindungsabbruch fortsetzen |
| `screen.input`, `screen.render` | Eingaben senden, Maske neu abrufen |
| `valuehelp.query` | Werte zu einem Feld der Maske |
| `script.start`, `script.end` | Skriptlauf anmelden und abschließen |
| `admin.create_user`, `admin.lock_user` | Benutzer anlegen, sperren und entsperren |

`list.render` und `list.action` sind reserviert und liefern keine Daten.

### Regeln

- Das Token steht nie in der Adresse, sondern in der ersten Nachricht. Fremde Browser-Origins müssen in `TALVIX_ALLOWED_ORIGINS` stehen, die eigene Adresse des Servers ist immer erlaubt.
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
- Ein Maskenfeld mit `scan` bietet die Kamera an: `fill` füllt nur das Feld, `enter` sendet danach `ENTER`, `series` sendet nach
  jedem Code `ENTER` und liest weiter. Je Maske höchstens ein Feld mit `series`. Ein Hand-Scanner braucht das nicht, er tippt.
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

## REST

REST liegt unter `/api/v1` (dazu `/scim/v2/Users`). Fehler: `{ "code", "message", "type" }`. Beispiele:
`CONFLICT_DUPLICATE` (409), `MFA_ALREADY_ENABLED` (409), `VALIDATION_INVALID_VALUE` und `VALIDATION_SECRET_ENV` (400)
sowie `AUTHZ_SESSION_REQUIRED` (MFA-Verwaltung und Passwortwechsel nicht per API-Key).

- `POST /auth/password` mit `{ "current_password", "new_password" }` ändert das eigene Passwort und beendet alle anderen
  Sessions des Benutzers; Antwort `{ "status": "password_changed" }`. Fehler: `VALIDATION_REQUIRED` und
  `VALIDATION_PASSWORD_POLICY` (400), `AUTHN_INVALID_CREDENTIALS` (401), `AUTHZ_EXTERNAL_USER` (403, Konto aus OIDC, LDAP
  oder SCIM ohne lokales Passwort), `RATE_LIMITED` (429, nach 5 Versuchen in 15 Minuten je Benutzer).
- `GET /admin/audit` und `/admin/audit/export` liefern zu `actor` den Benutzernamen in `actor_name` (CSV: letzte Spalte).
  Der Filter `actor` nimmt Benutzername oder Kennung. Der Export hat keine Obergrenze; scheitert er unterwegs, bricht der
  Server die Verbindung ab, statt eine verkürzte Datei zu liefern.

`server/proto/openapi.yaml` beschreibt bisher nur Health, Anmeldung, Benutzeranlage, Dateien und Kasse. OData gibt es nicht.

### Dateien

Dateien laufen über REST, nicht über den WebSocket. Der Upload liefert eine `id`; sie ist der Wert des Dateifelds in `screen.input`.

| Aufruf | Zweck |
|---|---|
| `POST /files?code=ZIMPORT&name=kunden.csv` | Datei hochladen. Der Body ist der rohe Inhalt, kein Formular |
| `GET /files/{id}` | Datei herunterladen |

- **Hochladen:** `code` ist die Transaktion, für die die Datei bestimmt ist, als Kürzel oder eigener Code. Nötig ist `transaction/<Code>`
  `execute`. Höchstens 20 MiB. `name` wird bereinigt und gekürzt, Pfade fallen weg. Antwort 201:
  `{ "id", "name", "mime", "size", "sha256" }`; `mime` ist beim Upload immer `application/octet-stream`.
- **Herunterladen:** Antwort immer als Anhang (`Content-Disposition: attachment`) mit gesperrter `Content-Security-Policy`.
- Hochgeladene und von Transaktionen erzeugte Dateien verfallen nach 7 Tagen, Dateien der Belegablage nicht. Einen Upload sieht nur, wer ihn
  hochgeladen hat.

| Status | Code | Ursache |
|---|---|---|
| 400 | `VALIDATION_REQUIRED` | `code` fehlt oder ist unbekannt |
| 400 | `FILE_EMPTY`, `VALIDATION_INVALID_BODY` | leere Datei, Inhalt nicht lesbar |
| 401 | `AUTHN_*` | nicht angemeldet |
| 403 | `AUTHZ_DENIED` | Recht für die Transaktion fehlt (nur beim Upload) |
| 404 | `NOT_FOUND` | Datei fehlt, ist abgelaufen, gehört zu einem anderen Mandanten oder das Recht fehlt; der Download unterscheidet das nicht |
| 413 | `FILE_TOO_LARGE` | mehr als 20 MiB |

### Kasse

`POST /pos/sales`, `GET /pos/sales` und `GET /pos/products` binden ein Kassensystem an: [KASSE.md](KASSE.md#schnittstelle). Nötig ist
`transaction/ZKASSE` `execute`, bei API-Keys zusätzlich der Scope `pos`. Ein Key, der nur `pos` hat, erhält bei allen anderen Pfaden 403
`AUTHZ_API_KEY_SCOPE`. Eigene Fehler: `POS_RECEIPT_CONFLICT` (409) und `POS_INVALID_SALE` (422).

## Fehlercodes

| Präfix | Bedeutung |
|---|---|
| `AUTHN_*` | nicht angemeldet, Token ungültig oder abgelaufen, zweiter Faktor nötig |
| `AUTHZ_*` | keine Berechtigung |
| `VALIDATION_*` | Eingabe abgelehnt |
| `FILE_*` | Datei leer oder zu groß |
| `POS_*` | Kassenumsatz abgelehnt |
| `NOT_FOUND` | nicht vorhanden oder nicht sichtbar |
| `CONFLICT_*` | Datensatz ist vorhanden oder gelöscht |
| `LOCK_CONFLICT` | jemand anderes bearbeitet das Objekt |
| `TXN_*` | Transaktion unbekannt, nicht aktiv, abgelehnt oder nicht synchron |
| `SCRIPT_*` | Scripting ist aus, läuft bereits oder ist hier nicht erlaubt |
| `RATE_LIMITED` | zu viele Anfragen, später erneut versuchen |
| `INTERNAL` | interner Fehler; Einzelheiten stehen im Server-Log |

Neue Felder und Operationen können jederzeit hinzukommen. Unbekannte Felder ignorieren.
