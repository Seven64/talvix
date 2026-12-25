# Runbook

**Stand:** 2026-12-25, Version 0.4.1. Betrieb, Diagnose, Deployment und Rollback des Servers und der Desktop-App.
Installation: [INSTALLATION.md](INSTALLATION.md) · Vor dem Produktivbetrieb lesen: [Bekannte Grenzen](#9-bekannte-grenzen)

## 1. Erste Diagnose

| Frage | Prüfung |
|---|---|
| Läuft der Prozess? | `GET /healthz` → 200 (prüft nur den Prozess) |
| Ist die Datenbank erreichbar? | `GET /readyz` → 200, sonst 503 innerhalb von 2 s |
| Metriken | `GET /metrics`; mit `TALVIX_METRICS_TOKEN` nur per `Authorization: Bearer …` |
| Logs (Docker) | `docker compose -f server/docker-compose.yml logs -f server` |
| Logs (Installationsskripte) | `server/server-dev.log`, `server/server-dev.err.log` |
| Audit-Kette unversehrt? | `server audit-verify` → Exit 0; bei Bruch Exit 1 mit Mandant und Eintrags-ID |
| Offene Sperren | `SELECT * FROM lock_object;` (als Verwaltungsrolle, RLS verbirgt sie sonst) |
| Hängende Connector-Läufe | `GET /api/v1/admin/connectors/{id}/runs` |

## 2. Fehlerbilder

| Symptom | Ursache | Vorgehen |
|---|---|---|
| Start bricht ab: „DB-Rolle umgeht Row-Level Security“ | `TALVIX_REQUIRE_RLS=true` und Rolle ist SUPERUSER/BYPASSRLS | Abschnitt [Datenbankrolle](#3-datenbankrolle) |
| Dieselbe Meldung als `WARNUNG`, Server läuft | wie oben, Prüfung nicht erzwungen: Mandantentrennung in der DB ist wirkungslos | Rolle umstellen, danach `TALVIX_REQUIRE_RLS=true` |
| Start endet nach rund 5 s mit Verbindungsfehler | Datenbank antwortet nicht | DSN, Netz und `pg_isready` prüfen |
| Anmeldung meldet 429 `RATE_LIMITED`, obwohl kaum jemand arbeitet | Hinter einem Proxy zählen alle Clients als dessen Adresse | `TALVIX_TRUSTED_PROXIES` auf das Netz des Proxys setzen |
| `LOCK_CONFLICT` beim Transaktionsstart | Andere Person hat die Transaktion offen, oder ein Prozess ist abgestürzt | Verwaiste Sperren laufen nach 3 Minuten ab; ein geordneter Stopp gibt sie sofort frei |
| `AUTHZ_DENIED` für einen Menüeintrag, zum Beispiel nach einem Update | Der Rolle fehlt `transaction/<Code> execute` | `server bootstrap` erneut ausführen (ergänzt `FULL_ACCESS`) oder das Recht der eigenen Rolle geben |
| „… wird gerade von einem anderen Benutzer bearbeitet“ | Objektsperre auf Material, Beleg oder Benutzer | Warten, bis die andere Person den Beleg verlässt; verwaiste Sperren laufen nach 3 Minuten ab |
| Offene Transaktion ist nach einem Verbindungsabbruch weg | Der Server hält sie 2 Minuten vor; ein Neustart des Servers beendet sie sofort | „Mit Eingaben neu öffnen“ wählen und prüfen, ob der letzte Schritt gebucht wurde |
| MFA-Codes scheitern nach Neustart oder mit mehreren Instanzen | `TALVIX_MFA_SECRET` fehlt, jeder Prozess würfelt ein eigenes | Festen Wert setzen, auf allen Instanzen gleich |
| Connector/Webhook meldet `VALIDATION_SECRET_ENV` oder fehlendes Secret | Nur Variablen mit Präfix `TALVIX_CONN_` sind erlaubt | Variable umbenennen, Connector-Konfiguration anpassen, Server neu starten |
| Datei-Connector scheitert ohne `TALVIX_IMPORT_DIR` | Verzeichnis ist Pflicht | Variable setzen; Dateien müssen darin liegen |
| Client erreicht ein entferntes System nicht | Die CSP der Desktop-App erlaubt entfernte Systeme nur über `https`/`wss` | TLS vorschalten, auch [ohne Domain](INSTALLATION.md#https-ohne-domain-direkt-per-ip), oder einen [SSH-Tunnel](INSTALLATION.md#ssh-tunnel) nehmen. `--lan` (`TALVIX_BIND=0.0.0.0`) hilft nur dem Browser, nicht der App |
| Server antwortet auf dem eigenen Rechner, aber nicht im Netz | Port 8080 lauscht nur auf `127.0.0.1` | [INSTALLATION, Zugriff im eigenen Netz](INSTALLATION.md#zugriff-im-eigenen-netz) |
| Browser: CORS- oder WebSocket-Fehler | Oberfläche kommt von einer anderen Adresse als der Server, oder ein eigener Proxy ändert den Header `Host` | `TALVIX_ALLOWED_ORIGINS` ergänzen |
| Browser zeigt „404 page not found“ auf `/` | Server älter als die Weboberfläche oder `TALVIX_WEB_DIR` nicht gesetzt (ohne Docker) | [Update](INSTALLATION.md#update) bzw. [INSTALLATION, Im Browser öffnen](INSTALLATION.md#im-browser-öffnen) |

## 3. Datenbankrolle

Die Mandantentrennung liegt in PostgreSQL (FORCE Row-Level Security). SUPERUSER und
BYPASSRLS umgehen sie immer. Der Server braucht deshalb eine eigene Rolle, der die Datenbank gehört:

```sql
CREATE ROLE talvix LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD '…';
CREATE DATABASE talvix OWNER talvix;
```

Backup, Restore und Demo-Seed arbeiten mandantenübergreifend und brauchen umgekehrt eine Rolle,
die RLS umgehen darf. In Docker ist das `postgres`, sonst `TALVIX_DB_ADMIN_DSN`.

**Bestehendes Compose-Volume umstellen.** Früher war `talvix` der Superuser des Containers. Diese
Rolle lässt sich nicht herabstufen, der Server startet mit dem neuen Compose-File daher nicht. Weg
(nicht mit Docker erprobt, vorher eine Kopie des Dumps wegsichern):

1. Noch mit dem alten Stand (Compose-Datei im Hauptverzeichnis): `docker compose exec -T postgres pg_dump -U talvix -Fc -f /tmp/alt.dump talvix`
   und `docker compose cp postgres:/tmp/alt.dump alt.dump`
2. `docker compose down` (ohne `-v`, das alte Volume bleibt als Rückweg erhalten)
3. Neuen Stand holen, dann `docker compose -f server/docker-compose.yml up -d postgres`; das Init-Skript legt die Rolle an
4. `server/scripts/restore.sh alt.dump`, dann `docker compose -f server/docker-compose.yml up -d`

**Projektname.** Die Compose-Datei liegt jetzt in `server/` und heißt fest `talvix`. Das Volume ist damit `talvix_pgdata`.
Ein früheres Volume (`<Ordnername>_pgdata`) wird nicht mehr verwendet, aber auch nicht gelöscht. Nach dem Update
startet deshalb eine leere Datenbank, bis das Backup wie oben eingespielt ist.

**Bestehende Installation ohne Docker:** neue Rolle anlegen, Eigentum an Datenbank, Schema und allen
Tabellen übertragen, DSN umstellen und mit `TALVIX_REQUIRE_RLS=true` starten.

## 4. Deployment

1. Backup: `server/scripts/backup.sh` bzw. `server\scripts\backup.ps1`; [`server/.env` getrennt sichern](INSTALLATION.md#serverenv-sichern).
2. Update: `server/scripts/update.sh` bzw. `server\scripts\update.ps1`. Gebaut wird vor dem Stopp.
   Kommen neue Transaktionen dazu, stattdessen das [Installationsskript](INSTALLATION.md#update) ausführen: Es ergänzt auch die Rechte.
3. Migrationen laufen beim Start. Mehrere Instanzen dürfen gleichzeitig starten, ein Advisory Lock
   reiht sie auf.
4. Kontrolle: `/readyz`, Log auf `WARNUNG`, `server audit-verify`.

Docker Compose immer mit `--env-file server/.env` aufrufen, sonst gelten Standardpasswort und ein
zufälliges MFA-Secret. Standardmäßig lauschen die Ports 8080, 5432 und 6379 nur auf `127.0.0.1`. `TALVIX_BIND` ändert das allein für
Port 8080; gesetzt wird es mit `--bind` oder `--lan` ([INSTALLATION](INSTALLATION.md#zugriff-im-eigenen-netz)). PostgreSQL und Redis
bleiben immer lokal.

**Stopp:** SIGTERM oder Strg+C. Der Server schließt WebSockets, gibt Sperren frei und beendet laufende
Connector-Läufe. Nach einem harten Abbruch bleiben Sitzungen gültig, Sperren laufen ab.

**Umstellung auf den Stand 2026-12-23 (nicht abwärtskompatibel):**

- Secrets für Connectoren und Webhooks nach `TALVIX_CONN_*` umbenennen.
- `TALVIX_IMPORT_DIR` setzen, falls Datei-Connectoren genutzt werden.
- `TALVIX_OIDC_REDIRECT_URI` ist mit OIDC Pflicht.
- Externe WebSocket-Clients müssen die `txn_id` aus `txn.start` verwenden (oder weglassen).
- `admin.lock_user` ohne `lock` sperrt; Entsperren braucht `"lock": false`.

## 5. Rollback

Von 0.4.1 oder 0.4.0 auf 0.3.0 genügt der alte Stand des Servers, denn beide bringen keine neue Migration mit. Sonst:

1. Server stoppen.
2. Altes Binary oder Image starten. Migration 00005 fügt nur eine Spalte mit Default und einen Index
   hinzu. Ein alter Server schreibt Audit-Einträge aber als Version 1; stehen sie hinter neuen
   Einträgen, meldet `audit-verify` das als Bruch.
3. Sauberer ist deshalb der Restore des Backups von vor dem Update: `server/scripts/restore.sh <datei>.dump`.

Der Restore läuft in einer Transaktion: Schlägt er fehl, bleibt die Datenbank unverändert. Alte
Klartext-Backups (`.sql`) lassen sich nur in eine leere Datenbank einspielen. Unter Windows früher
erzeugte `.sql`-Dateien wurden als ASCII geschrieben und haben Umlaute verloren.

## 6. Desktop-App

- Paket bauen: `pnpm --filter talvix-client dist`. Das Paket muss `dist/renderer/index.html` und
  `dist/main/preload.js` enthalten.
- Weißes Fenster: Einer der beiden Teile fehlt, oder die App lädt den Dev-Server.
- Gespeicherte Passwörter liegen mit Windows DPAPI verschlüsselt in `credentials.json` im
  Benutzerdatenordner der App.

## 7. Windows-Dienst

`server/scripts/install-service.ps1` registriert das Konsolenprogramm direkt. Der Server enthält keine
Anbindung an den Dienst-Manager, Windows bricht den Start deshalb voraussichtlich mit Fehler 1053 ab
(nicht erprobt). Für Dauerbetrieb Docker oder einen Dienst-Wrapper verwenden.

## 8. Befehle und Umgebungsvariablen

Befehle: `serve` (Vorgabe) · `migrate` · `bootstrap` · `healthcheck` · `audit-verify` (rechnet die Audit-Ketten nach, Exit 1
bei Manipulation).

`bootstrap` gibt der Rolle `FULL_ACCESS` alle Rechte. Nach einem Update mit neuen Transaktionen erneut ausführen: Es ergänzt
fehlende Rechte und lässt ein vorhandenes Passwort unverändert.

| Variable | Default | Bedeutung |
|---|---|---|
| `TALVIX_DB_DSN` | — (Pflicht) | PostgreSQL-DSN; Rolle ohne SUPERUSER/BYPASSRLS |
| `TALVIX_REQUIRE_RLS` | `false` (Compose/Helm: `true`) | Start verweigern, wenn die Rolle die Mandantentrennung umgeht |
| `TALVIX_HTTP_ADDR` | `:8080` | HTTP-Adresse |
| `TALVIX_MIGRATIONS_DIR` | `db/migrations` | Ordner der Datenbankmigrationen |
| `TALVIX_SESSION_TTL` | `8h` | Session-Laufzeit (Go-Dauer) |
| `TALVIX_BCRYPT_COST` | `12` (10–14) | bcrypt-Kosten neuer Passwörter |
| `TALVIX_PASSWORD_MIN_LENGTH` | `8` (4–64) | Mindestlänge neuer Passwörter (höchstens 72 Byte) |
| `TALVIX_MFA_SECRET` | Zufall je Prozess | Signiert MFA-Challenges; bei mehreren Instanzen Pflicht |
| `TALVIX_RATE_LIMIT_PER_MINUTE` | `120` | Anfragen je Client-Adresse und Minute |
| `TALVIX_TRUSTED_PROXIES` | — | CIDR-Liste; nur von dort gilt `X-Forwarded-For` |
| `TALVIX_METRICS_TOKEN` | — | Bearer-Token für `/metrics`; leer = offen |
| `TALVIX_WEB_DIR` | — (Docker: `/app/web`) | Ordner der gebauten Weboberfläche; leer = nicht ausliefern |
| `TALVIX_ALLOWED_ORIGINS` | Dev-Defaults | Kommagetrennte weitere Browser-Origins für REST und `/ws`; die eigene Adresse des Servers ist immer erlaubt |
| `TALVIX_BOOTSTRAP_TENANT`, `_USERNAME`, `_PASSWORD` | — | Erster Admin für `bootstrap` |
| `TALVIX_IMPORT_DIR` | — | Pflicht für Datei-Connectoren |
| `TALVIX_CONN_*` | — | Secrets für Connectoren und Webhooks ([CONNECTOR_API.md](CONNECTOR_API.md)) |
| `TALVIX_OIDC_ISSUER`, `_CLIENT_ID`, `_CLIENT_SECRET_ENV`, `_REDIRECT_URI`, `_CLIENT_ORIGIN`, `_JIT_PROVISIONING` | — | SSO per OIDC; `_REDIRECT_URI` ist dann Pflicht |
| `TALVIX_LDAP_URL`, `_BASE_DN`, `_BIND_DN`, `_BIND_PASSWORD_ENV`, `_JIT_PROVISIONING` | — | LDAP-Anmeldung |
| `TALVIX_REDIS_ADDR` | — | Redis-Adresse (derzeit nur Konfiguration) |
| `TALVIX_FAMILIAR_CODES` | `true` | `false`: nur eigene Aktionscodes, ohne Kürzel wie `ME21N` |
| `TALVIX_UI_SCRIPTING` | `false` | `true`: Benutzer dürfen Eingaben aufzeichnen und abspielen, wenn sie es auch im Client einschalten |
| `TALVIX_LOG_LEVEL` | `info` | Log-Level |

Nur für Skripte: `TALVIX_DB_ADMIN_DSN` (Backup, Restore, Demo-Daten ohne Docker). Vorlage: [server/.env.example](../server/.env.example).

Nur für Compose:

| Variable | Default | Bedeutung |
|---|---|---|
| `TALVIX_BIND` | `127.0.0.1` | IPv4-Adresse, auf der Port 8080 lauscht; `0.0.0.0` = alle Netze, unverschlüsselt. Schalter `--bind`, `--lan` |
| `TALVIX_PORT` | `8080` | Port des Servers auf dem Rechner. Schalter `--port` |
| `TALVIX_DB_PORT`, `TALVIX_REDIS_PORT` | `5432`, `6379` | Ports von PostgreSQL und Redis, immer nur auf `127.0.0.1` |
| `TALVIX_DOMAIN` | `localhost` | Name oder IP für HTTPS über Caddy. Schalter `--domain` |
| `POSTGRES_PASSWORD` | `talvix`, das Skript erzeugt einen Zufallswert | Datenbankpasswort; gehört zum vorhandenen Volume |

## 9. Bekannte Grenzen

Vor dem Produktivbetrieb prüfen. Fachliche Grenzen stehen im [Benutzerhandbuch](BENUTZERHANDBUCH.md#10-grenzen).

**Rechte und Geheimnisse**

| Grenze | Was zu tun ist |
|---|---|
| Das Recht `role/* change` erlaubt faktisch volle Administration. `tenant/*` und globale Systemmeldungen wirken über den eigenen Mandanten hinaus | nur an Betreiber vergeben |
| TOTP-Geheimnisse liegen unverschlüsselt in der Datenbank | Datenbank und Backups wie Zugangsdaten schützen |
| Der Client hält das Sitzungstoken im lokalen Speicher der App oder des Browsers | Arbeitsplätze sperren, `TALVIX_SESSION_TTL` kurz halten |
| Mit `--lan` gehen Passwörter und Sitzungstoken unverschlüsselt durchs Netz | nur im vertrauenswürdigen Netz, sonst [HTTPS](INSTALLATION.md#tls-und-domain) |
| Das Audit-Log enthält keine Passwort-Anmeldungen, Fehlversuche und Transaktionsstarts. Einträge von vor Migration 00005 sind nur auf Verkettung prüfbar, nicht auf Inhalt | Anmeldungen bei Bedarf am Proxy protokollieren |

**Anmeldung über fremde Systeme**

- OIDC und LDAP ordnen Personen nur über den Benutzernamen zu, der Mandant kommt aus der Anfrage. Die eigene Zwei-Faktor-Abfrage
  entfällt dabei. Beides ist ab Werk aus und nicht gegen echte Gegenstellen getestet: vor dem Einschalten selbst erproben.

**Connectoren und Webhooks**

- Wer sie anlegen darf, kann Dienste im internen Netz und auf dem Server selbst ansprechen. Gesperrt sind nur Link-Local- (auch
  Cloud-Metadaten), Multicast- und unspezifizierte Adressen. `TALVIX_CONN_*` gilt für alle Mandanten gemeinsam. Bei fremden
  Mandanten dieses Recht nicht vergeben oder den ausgehenden Verkehr per Firewall begrenzen.
- Webhooks werden einmal gesendet, ohne Wiederholung. Connector-Läufe enden nach 10000 Zeilen ohne Hinweis.

**Mehrere Instanzen und Neustart**

- Zähler für Anfragen und Fehlversuche liegen im Speicher: Jede Instanz zählt für sich, ein Neustart setzt sie zurück. Redis ist
  konfigurierbar, wird aber nicht benutzt.
- Offene Transaktionen liegen im Speicher einer Instanz. Mehrere Instanzen brauchen deshalb eine feste Zuordnung der Clients
  (Sticky Sessions), und ein Neustart beendet offene Eingaben. Ein Beleg bleibt nach einem Verbindungsabbruch bis zu 2 Minuten gesperrt.

**UI-Scripting**

- Ab Werk aus. Skripte laufen mit den Rechten der angemeldeten Person. Einen veränderten Client, der seinen Lauf nicht meldet, kann
  der Server nicht von Handeingaben unterscheiden.

Nicht erprobte Installationswege: [INSTALLATION.md](INSTALLATION.md#bekannte-grenzen).
