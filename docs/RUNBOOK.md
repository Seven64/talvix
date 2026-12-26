# Runbook

**Stand:** 2026-12-26, Version 0.7.0. Betrieb, Diagnose, Deployment und Rollback des Servers und der Desktop-App.
Installation: [INSTALLATION.md](INSTALLATION.md) · Vor dem Produktivbetrieb lesen: [Bekannte Grenzen](#9-bekannte-grenzen)

## 1. Erste Diagnose

| Frage | Prüfung |
|---|---|
| Läuft der Prozess? | `GET /healthz` → 200 (prüft nur den Prozess) |
| Ist die Datenbank erreichbar? | `GET /readyz` → 200, sonst 503 innerhalb von 2 s |
| Metriken | `GET /metrics`; mit `TALVIX_METRICS_TOKEN` nur per `Authorization: Bearer …` |
| Logs (Docker) | `docker compose -f server/docker-compose.yml logs -f server` |
| Logs (Installationsskripte) | `server/server-dev.log`, `server/server-dev.err.log` |
| Audit-Kette und Belegablage unversehrt? | `server audit-verify` → Exit 0. Bei einem Bruch der Kette oder einer Datei, die nicht zu ihrem protokollierten SHA-256 passt, Exit 1 mit Meldung im Log |
| Backup lesbar? | `server backup-verify DATEI` → Exit 0 |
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
| `AUTHZ_DENIED` für einen Menüeintrag, zum Beispiel nach einem Update | Der Rolle fehlt `transaction/<Code> execute` | [Rechte nach dem Update](INSTALLATION.md#rechte-nach-dem-update) ergänzen |
| „… wird gerade von einem anderen Benutzer bearbeitet“ | Objektsperre auf Material, Beleg oder Benutzer | Warten, bis die andere Person den Beleg verlässt; verwaiste Sperren laufen nach 3 Minuten ab |
| Offene Transaktion ist nach einem Verbindungsabbruch weg | Der Server hält sie 2 Minuten vor; ein Neustart des Servers beendet sie sofort | „Mit Eingaben neu öffnen“ wählen und prüfen, ob der letzte Schritt gebucht wurde |
| MFA-Codes scheitern nach Neustart oder mit mehreren Instanzen | `TALVIX_MFA_SECRET` fehlt, jeder Prozess würfelt ein eigenes | Festen Wert setzen, auf allen Instanzen gleich |
| Connector/Webhook meldet `VALIDATION_SECRET_ENV` oder fehlendes Secret | Nur Variablen mit Präfix `TALVIX_CONN_` sind erlaubt | Variable umbenennen, Connector-Konfiguration anpassen, Server neu starten |
| Datei-Connector scheitert ohne `TALVIX_IMPORT_DIR` | Verzeichnis ist Pflicht | Variable setzen; Dateien müssen darin liegen |
| Client erreicht ein entferntes System nicht | Die CSP der Desktop-App erlaubt entfernte Systeme nur über `https`/`wss` | TLS vorschalten, auch [ohne Domain](INSTALLATION.md#https-ohne-domain-direkt-per-ip), oder einen [SSH-Tunnel](INSTALLATION.md#ssh-tunnel) nehmen. `--lan` (`TALVIX_BIND=0.0.0.0`) hilft nur dem Browser, nicht der App |
| Server antwortet auf dem eigenen Rechner, aber nicht im Netz | Port 8080 lauscht nur auf `127.0.0.1` | [INSTALLATION, Zugriff im eigenen Netz](INSTALLATION.md#zugriff-im-eigenen-netz) |
| Browser: CORS- oder WebSocket-Fehler | Oberfläche kommt von einer anderen Adresse als der Server, oder ein eigener Proxy ändert den Header `Host` | `TALVIX_ALLOWED_ORIGINS` ergänzen |
| Browser zeigt „404 page not found“ auf `/` | Server älter als die Weboberfläche oder `TALVIX_WEB_DIR` nicht gesetzt (ohne Docker) | [Update](INSTALLATION.md#update) bzw. [INSTALLATION, Im Browser öffnen](INSTALLATION.md#im-browser-öffnen) |

| `CO11N` oder `ZIMPORT` meldet „Konto … fehlt“ | Der Mandant stammt aus der Zeit vor 0.5.0 | in `FB50` „Standardkonten ergänzen“ |
| Setzen von `TALVIX_ELSTER_*` oder `TALVIX_GDPDU_DTD` in `server/.env` wirkt nicht | Compose reicht die Variablen nicht weiter | [INSTALLATION](INSTALLATION.md#elster-und-prüferexport-einrichten) |
| `restore.sh`: „cannot drop constraint … because other objects depend on it“ | Backup einer älteren Version über einer schon aktualisierten Datenbank; geändert wurde nichts | [Abschnitt 5](#5-rollback), in eine leere Datenbank einspielen |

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
   Kommen neue Transaktionen dazu, stattdessen das [Installationsskript](INSTALLATION.md#update) ausführen: Es ergänzt `FULL_ACCESS`
   und fehlende Vorlagenrollen. Vorhandene Rollen von Hand: [Rechte nach dem Update](INSTALLATION.md#rechte-nach-dem-update).
3. Migrationen laufen beim Start. Mehrere Instanzen dürfen gleichzeitig starten, ein Advisory Lock
   reiht sie auf.
4. Kontrolle: `/readyz`, Log auf `WARNUNG`, `server audit-verify`.
5. Schritte je Version: [Von 0.6.0 auf 0.7.0](INSTALLATION.md#von-060-auf-070), [Von 0.5.0 auf 0.6.0](INSTALLATION.md#von-050-auf-060), [Von 0.4.1 auf 0.5.0](INSTALLATION.md#von-041-auf-050).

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

**Von 0.7.0 auf 0.6.0** führt nur das Backup von vor dem Update zurück, denn 0.7.0 bringt die Migrationen 00020 und 00021 mit. Der Weg ist
derselbe wie unten von 0.5.0 auf 0.4.1.

**Von 0.6.0 auf 0.5.0** genügt der alte Programmstand, die Datenbank ist dieselbe.

**Von 0.5.0 auf 0.4.1** führt nur das Backup von vor dem Update zurück, denn 0.5.0 bringt die Migrationen 00012 bis 00019 mit. Alles, was
danach gebucht wurde, geht verloren. Das alte Backup lässt sich **nicht** über die aktualisierte Datenbank einspielen: `restore.*` bricht mit
„cannot drop constraint“ ab, weil neue Tabellen auf die alten verweisen. Es braucht eine leere Datenbank. Mit Docker, `dc` steht für
`docker compose --env-file server/.env -f server/docker-compose.yml`:

```sh
dc stop server
dc exec postgres psql -U postgres -c 'ALTER DATABASE talvix RENAME TO talvix_050' -c 'CREATE DATABASE talvix OWNER talvix'
git checkout v0.4.1
dc up -d postgres
dc up --no-start --build server              # alter Server, noch nicht starten: Er würde sonst Tabellen anlegen
bash server/scripts/restore.sh server/backups/talvix-….dump
```

Das Skript startet den Server am Ende. `talvix_050` erst löschen, wenn alles geprüft ist. Ohne Docker: Server stoppen, Datenbank genauso
umbenennen und neu anlegen, altes Binary bereitstellen, `restore`, Server starten. Erprobt ist das Einspielen in eine leere Datenbank mit
`pg_restore` 17 und leerem Bestand, nicht der ganze Ablauf mit Docker.

Von 0.4.1 oder 0.4.0 auf 0.3.0 genügt der alte Stand des Servers, denn beide bringen keine neue Migration mit. Ältere Stände:

1. Server stoppen.
2. Altes Binary oder Image starten. Migration 00005 fügt nur eine Spalte mit Default und einen Index
   hinzu. Ein alter Server schreibt Audit-Einträge aber als Version 1; stehen sie hinter neuen
   Einträgen, meldet `audit-verify` das als Bruch.
3. Sauberer ist deshalb der Restore des Backups von vor dem Update: `server/scripts/restore.sh <datei>.dump`, wie oben in eine
   leere Datenbank.

**Nach jedem Restore:** Sitzungen und API-Schlüssel haben wieder den Stand des Backups. Was danach beendet oder widerrufen wurde, gilt
wieder: in der Verwaltung unter „Sitzungen“ und „API-Keys“ erneut widerrufen, gesperrte Benutzer prüfen. Dann `server audit-verify`.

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

| Befehl | Zweck |
|---|---|
| `serve` (Vorgabe), `migrate`, `healthcheck` | Server starten, nur Migrationen, Zustand prüfen |
| `bootstrap` | Mandant, ersten Verwalter, `FULL_ACCESS` und fehlende Vorlagenrollen anlegen |
| `audit-verify` | Audit-Ketten nachrechnen und jede Datei der Belegablage mit ihrem protokollierten Hash vergleichen; Exit 1 bei Abweichung |
| `backup [--dir ORDNER] [--keep ANZAHL]` | alle Mandanten sichern, Vorgabe `backups`, ohne `--keep` wird nichts gelöscht |
| `backup-verify DATEI` | Backup ohne Datenbank prüfen |
| `restore DATEI` | in eine **leere** Datenbank wiederherstellen |

Mit Docker sichert `docker compose --env-file server/.env -f server/docker-compose.yml run --rm backup`. **Backups sind unverschlüsselt** und
enthalten Passwort-Hashes und TOTP-Geheimnisse. Zeitplan, Rollen, Wiederherstellung und Grenzen: [BACKUP.md](BACKUP.md).

`bootstrap` wirkt nur im Mandanten aus `TALVIX_BOOTSTRAP_TENANT` und lässt ein vorhandenes Passwort und vorhandene Vorlagenrollen
unverändert. Fehlt der Benutzer aus `TALVIX_BOOTSTRAP_USERNAME` dort, legt es ihn mit allen Rechten an.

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
| `TALVIX_ELSTER_PROVIDER` | `mock` | `eric` übermittelt über ERiC; `mock` sendet nichts |
| `TALVIX_ERIC_BRIDGE`, `TALVIX_ERIC_HOME` | — | Hilfsprogramm und Ordner von ERiC |
| `TALVIX_ELSTER_CERT`, `TALVIX_ELSTER_PIN`, `TALVIX_ELSTER_HERSTELLER_ID` | — | Zertifikat, PIN, Hersteller-ID; gelten für alle Mandanten |
| `TALVIX_ELSTER_TEST` | Test | nur `false` gibt echt ab |
| `TALVIX_GDPDU_DTD` | — | DTD für den Prüferexport `ZGOBD` |
| `TALVIX_LOG_LEVEL` | `info` | Log-Level |

`TALVIX_DB_ADMIN_DSN` nutzen nur der Befehl `backup` (ohne sie `TALVIX_DB_DSN`) und die Skripte für Backup, Restore und Demo-Daten ohne Docker.
Die Rolle muss Row-Level Security umgehen dürfen, siehe [BACKUP.md](BACKUP.md#rollen). Vorlage: [server/.env.example](../server/.env.example).

Nur für Compose:

| Variable | Default | Bedeutung |
|---|---|---|
| `TALVIX_BIND` | `127.0.0.1` | IPv4-Adresse, auf der Port 8080 lauscht; `0.0.0.0` = alle Netze, unverschlüsselt. Schalter `--bind`, `--lan` |
| `TALVIX_PORT` | `8080` | Port des Servers auf dem Rechner. Schalter `--port` |
| `TALVIX_DB_PORT`, `TALVIX_REDIS_PORT` | `5432`, `6379` | Ports von PostgreSQL und Redis, immer nur auf `127.0.0.1` |
| `TALVIX_DOMAIN` | `localhost` | Name oder IP für HTTPS über Caddy. Schalter `--domain` |
| `TALVIX_BACKUP_TARGET` | Volume `backups` | Ordner für `run --rm backup` |
| `TALVIX_BACKUP_KEEP` | `14` | so viele Backups bleiben erhalten |
| `POSTGRES_PASSWORD` | `talvix`, das Skript erzeugt einen Zufallswert | Datenbankpasswort; gehört zum vorhandenen Volume |

## 9. Bekannte Grenzen

Vor dem Produktivbetrieb prüfen. Fachliche Grenzen stehen im [Benutzerhandbuch](BENUTZERHANDBUCH.md#10-grenzen).

**Rechte und Geheimnisse**

| Grenze | Was zu tun ist |
|---|---|
| Das Recht `role/* change` erlaubt faktisch volle Administration. `tenant/*` und globale Systemmeldungen wirken über den eigenen Mandanten hinaus | nur an Betreiber vergeben |
| TOTP-Geheimnisse liegen unverschlüsselt in der Datenbank, Backups sind unverschlüsselt | Datenbank und Backups wie Zugangsdaten schützen |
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
