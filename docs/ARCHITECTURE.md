# Architektur

**Dokumentversion:** 0.2 · 2026-12-23 · Phase 1/2
**Geltungsbereich:** Server (Go), Client (Electron + React + TypeScript), Datenhaltung (PostgreSQL, Redis), Infrastruktur (Docker, Helm)
**Beleg:** `docs/PRODUCT.md` §5, `docs/DECISIONS.md` (ADR-0001/0002/0003/0004), `docs/GAPS.md`

> Detailwände: Protokoll → `docs/PROTOCOL.md`, Datenmodell → `docs/DATA_DICTIONARY.md`,
> ADR-Register → `docs/DECISIONS.md`. Diese Dokumentation beschreibt die Kopplung und
> die Grenzen der Detaildokumente.

---

## 0. Ist-Stand (2026-12-23)

Die Abschnitte 1 bis 11 beschreiben das **Zielbild**. Gebaut ist davon ein einzelner Go-Prozess ohne
Worker-Pools. Nicht vorhanden sind Skript-Interpreter, Verbuchung, Batch, Spool, OData, SAML und OpenTelemetry;
die Maskenlaufzeit und die Fachtransaktionen beschreibt `TRANSACTIONS.md`, offene Teile GAPS G-10. Redis wird konfiguriert, aber nicht benutzt.

| Modul | Aufgabe |
|---|---|
| `server/cmd/server` | Start, Migrationen (goose, Advisory Lock), Bootstrap, geordneter Stopp, `audit-verify` |
| `internal/config` | Umgebungsvariablen lesen und prüfen |
| `internal/db` | Pool, `WithTenant` (setzt `app.tenant_id` je Transaktion), Timeouts, RLS-Prüfung der Rolle |
| `internal/authn` | Passwörter (bcrypt), Sessions, API-Keys |
| `internal/authz` | Prüfung Objekt/Name/Aktivität gegen Rollen |
| `internal/audit` | Hash-Kette je Mandant, Nachrechnen |
| `internal/lock` | Sperrobjekte in PostgreSQL |
| `internal/txn` | Maskenlaufzeit: Aktionscodes, Dialogschritte, Eingabeprüfung, Sperren, Wertehilfen |
| `internal/modules` | Fachtransaktionen: Material, Bestellung, Kundenauftrag, Buchhaltung, Benutzer |
| `internal/connector` | Quellen und Ziele, Secret- und Netzregeln (ADR-0010) |
| `internal/api` | REST, WebSocket, MFA, OIDC, LDAP, SCIM, Webhooks, Zeitplan |
| `client/src/main` | Electron-Hauptprozess, Preload, Passwortspeicher (DPAPI) |
| `client/src/renderer` | React-Oberfläche; `services/websocket.ts` (Verbindung), `stores/` (Zustand) |

**Anmeldung:** `POST /auth/login` → Mandant per Name (Groß-/Kleinschreibung egal) → bcrypt außerhalb der
DB-Transaktion → bei MFA Challenge statt Token → Session; gespeichert wird nur der Token-Hash.

**Jede Anfrage:** Token-Hash in `session` (ohne RLS, G-09) → Mandant bekannt → Status von Person und Mandant
unter RLS → Berechtigung → Fachzugriff in derselben Mandantenbindung. Im WebSocket gilt das für jede Operation,
eine Sperrung wirkt also sofort.

**Transaktion:** `txn.start` prüft die Berechtigung und setzt eine Sperre je Aktionscode. Sie gehört zur Person,
nicht zum Tab, wird jede Minute erneuert und verfällt nach 3 Minuten. `txn.end`, Rücknavigation, Trennung und
Server-Stopp geben sie frei.

**Hintergrund:** Der Zeitplan startet fällige Connector-Läufe, schließt verwaiste Läufe ab und löscht abgelaufene
Sessions. Webhooks gehen einmalig ohne Wiederholung hinaus.

---

## 1. Zweck

Eine ERP-Plattform mit vertragten Transaktionscode-, Befehlsfeld- und Maskenbedienung.
Die Architektur muss folgende Eigenschaften liefern (Abnahmekriterien aus `docs/PRODUCT.md` §7.3):

| Kriterium | Umsetzung |
|---|---|
| Mandantentrennung | Gemeinsames Schema + Row-Level Security auf DB-Ebene (ADR-0003) |
| Transaktionssicherheit | LUW-Transaktionsgrenzen, Rollback, Nummernkreise |
| Vertraute Bedienlogik | Screen-Engine, Table Controls, Selektionsbilder, Aktionscode-Befehlsfeld |
| Horizontale Skalierung | Dispatcher + unabhängige Worker-Pools, statische Binaries |
| Compliance | Audit-Log mit Vor-/Nach-Wert (Hash-Kette), GoBD-tauglich |
| Offene Technologie | JSON-Protokoll zuerst, gemeinsame Source of Truth, generierte Typen beider Seiten |

---

## 2. Systemkontext

```
┌──────────────────────────────────────────────────────────────────┐
│ CLIENT (Electron + React + TypeScript)                         │
│   Masken-Renderer · Grid (ALV-ähnlich) · Befehlsfeld ·          │
│   Entwicklungswerkzeuge (Editor, Object Navigator)            │
└───────┬──────────────────────────────┬────────────────────────┘
        │ WebSocket (JSON)            │ REST/OData (Token-Auth)
        ▼                             ▼
┌──────────────────────────────────────────────────────────────────┐
│ SERVER (Go, statisches Binary)                                  │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌──────────┐ │
│  │ Dispatcher│ │ Dialog   │ │ Update V1│ │ Batch    │ │ Spool   │ │
│  │ Gateway   │ │ Worker   │ │ Worker   │ │ Worker   │ │ Worker  │ │
│  └────┬─────┘ └────┬─────┘ └────┬─────┘ └────┬─────┘ └────┬─────┘ │
│       └────────────┴────────┴───────────┴────────────┴──────────┘ │
│              ▼                                           ▼      │
│     Plattform-Kern: Session · Mandant · AuthN/AuthZ ·           │
│     Dictionary · Screen-Engine · Transaktionsruntime ·        │
│     Skript-Interpreter (ANTLR-Go-Target, Sandbox) ·           │
│     Verbuchung (LUW) · Audit-Log · Enqueue/Dequeue            │
└──────┬─────────────────────────────────────┬───────────────────┘
       │ SQL (PostgreSQL)                  │ Redis (Cache, Locking)
       ▼                                   ▼
┌──────────────────────────────────────────────────────────────────┐
│ PostgreSQL (Daten, Sperren, Mandantentrennung via RLS)         │
│ Redis (Cache, Locking)                                          │
│ Object Store (Spool-/Dokumente)                               │
│ Log/Metric (OTel)                                              │
└──────────────────────────────────────────────────────────────────┘
```

Extern: IdP (OIDC/SAML/MFA), Lizenzserver, externe Systeme (REST-schnittstellen).

---

## 3. Monorepo-Layout

`server/` (Go), `client/` (pnpm), `server/proto/` (Protokoll-Quelldateien),
`server/infra/` (Dockerfiles, Compose, Helm), `tools/` (CI, SBOM, SAST), `docs/`.

Details und Begründung: ADR-0002 (`docs/DECISIONS.md`). Die Protokoll-Quelldateien
liegen in `server/proto/`; Server und Client generieren ihre Typschemata aus **einer**
Quelle (JSON zuerst, Protobuf später). Einheitliche Codebasen über `server/proto/`.

---

## 4. Architekturentscheidungen (Kurz)

| Nr | Entscheidung | Datei |
|---|---|---|
| ADR-0001 | Server in **Go** (statt Kotlin/Spring Boot); statisches Binary, ein Toolchain-Artefakt | `docs/adr/0001-server-runtime-language.md` |
| ADR-0002 | Monorepo-Layout wie in §3 | `docs/DECISIONS.md` |
| ADR-0003 | Mandantenmodell: **shared schema + PostgreSQL Row-Level Security** | `docs/DECISIONS.md` |
| ADR-0004 | Protokoll: **WebSocket, zuerst JSON**, später Protobuf; gemeinsame Source of Truth | `docs/DECISIONS.md` |
| ADR-0005 | Schema-Migrationen per `goose` (`0000n_name.sql`, Gaps G-04) | `docs/DECISIONS.md` |
| ADR-0009 | RLS per FORCE, Session-Lookup ohne Mandant | `docs/adr/0009-rls-force-session-lookup.md` |
| ADR-0010 | Connector-Secrets mit Präfix, ausgehende Verbindungen gefiltert | `docs/adr/0010-connector-secrets-and-egress.md` |

Abweichungen und offene Punkte: `docs/GAPS.md`.

---

## 5. Mandantenmodell (ADR-0003)

- **Gemeinsames Schema** (`public.`), Mandant als Pflichtspalte in jeder
  Anwendungs- und Systemtabelle: `tenant_id uuid` (UUID pro Mandant,
  vergeben bei Mandantenprovisionierung).
- **Row-Level Security** in PostgreSQL: Policy `tenant_id = current_setting('app.tenant_id')::uuid`
  für alle Anwendungs-Tabellen. RLS ist **nicht** konfigurierbar — eine Mandantentrennung
  ohne DB-Regel ist ein Verstoß. Seit Migration 00003 per **FORCE ROW LEVEL SECURITY**
  auch für den Tabellen-Eigentümer erzwungen und fail-closed formuliert
  (ADR-0009, GAPS G-09). Einzige Ausnahme: Die `session`-Tabelle (Lookup per
  Token-Hash vor Mandanten-Kontext, Capability-Prinzip); alle weiteren Zugriffe
  laufen mandantengebunden per `WithTenant`.
- **Connection-Ressource:** Pro Mandant wird eine Connection geholt/schlossen
  (`SET LOCAL app.tenant_id = :tenant`); keine globalen Sessions über Mandanten.
- **Mandantenkopie** (A1.12) wird als Datensnapshot eines Mandanten inkl.
  Konfiguration erstellt (Import-Assistent, Phase 9).
- **Multi-System (DEV/QAS/PRD):** gleiche Datenstrukturen, andere Mandanten- und
  Systemidentitäten; Rollout über Container-Images mit Versionen.

## 6. Komponenten im Detail

### 6.1 Dispatcher / Gateway

- **Ingress:** WebSocket (JSON-Protokoll, `docs/PROTOCOL.md`) und REST/OData
  (Token-Auth, oapi-codegen/ogen-generierte Server-Handler).
- **Lastverteilung:** Verteilte Dispatcher (Worker-Pools) — Einzelauslastung pro
  Task; Queue für asynchrone Aufträge.
- **Auth-Gate:** Alle Verbindungen/Requests müssen authentifiziert sein
  (JWT/OIDC, Session-Cookie). Unauthentifizierte Verbindungen werden geschlossen.

### 6.2 Worker-Pools

| Pool | Aufgabe | Typ | Anmerkung |
|---|---|---|---|
| Dialog | Transaktion- und Masken-Abläufe (PBO/PAI, Tabelle-Controls) | synchrone/goroutine-basierte Worker | p95 < 300 ms bei 500 gleichzeitigen Benutzern |
| Update V1 | klassische, synchronisierte Verbuchungen | synchrone Worker | V1 = synchron, V2 = asynchron (A1.4) |
| Update V2 | asynchrone, parallelisierbare Updates | Worker + Channel/Batch | V1/V2 über dieselbe Verbuchungslogik |
| Batch | wiederkehrende administrative Jobs | gepoolte Worker, Scheduler | Restartsidempotenz |
| Spool | asynchrone Spool-PDF-Outputs | Worker + Queue | Dead-Letter auf Endlosschleife |
| Enqueue | Transaktions-Events (Enqueue/Dequeue) | Worker-Pool + Channel | Wiederholung über Idempotenz-Keys |
| Message | externe Nachrichten (RFC-ähnliche Aufrufe) | Worker-Pool | Siehe `docs/PROTOCOL.md` |

- **Roll-in/Roll-out:** Worker-Pools können gestartet/gestoppt werden; laufende
  Transaktionen werden abgeschlossen; kein Ausfall für bestehende Sitzungen.
- **Transaktionsgrenzen:** Pro Transaktion definierbare Zeit- und Speicherlimiten
  (Skript-Sandbox, siehe A4/Gaps).

### 6.3 Plattform-Kern

- **Session:** serverseitige Sessions (OIDC/SAML-SSO, MFA), Session-Timeout,
  Reconnect-/Resume-Semantik für WebSocket.
- **AuthN/AuthZ:** Rollen + Berechtigungsobjekte mit Aktivitäten (A2);
  Authority-Check ist serverseitig verpflichtend (jede Aktionsprüfung, auch bei
  manipuliertem Client). SoD, Notfallbenutzer (Break-Glass) nach Bedarf.
- **Data Dictionary:** Domänen, Datenelemente, Tabellen, Views (A3).
- **Screen-Engine (A5):** Screens, Subscreens, Tabstrips, Table Controls,
  PBO/PAI, OK-Codes, GUI-Status, Meldungstypen, Delta-Updates.
- **Transaktionsruntime (A6):** Transaktions-Registry, Selektionsbilder,
  Varianten, Listen.
- **Skript-Interpreter (A4):** ANTLR-Go-Target, Bewusstes Subset (Gaps G-05),
  Sandbox (CPU-/Mem-/Zeitlimit, keine FS-/Netzwerkzugriff ohne Freigabe).
- **Verbuchung (A7):** LUW, Transaktionsgrenzen, Nummernkreise (lückenlos nach
  GoBD-Regeln), Dead-Letter bei Enqueue.
- **Audit-Log (A2):** unveränderlich, jede Änderung mit Vor-/Nach-Wert,
  Benutzer, Zeitstempel, Hash-Kette (GoBD-tauglich).
- **Open-SQL-Äquivalent (A4):** vorbereitete SQL-Bindings mit
  Berechtigungsprüfung; keine String-interpolierte SQL.

## 7. Datenflüsse

### 7.1 Dialog (MVP-Kern)

Anmeldung (OIDC/MFA) → Transaktion starten (Aktionscode `DOMÄNE.OBJEKT.NR`) →
Screen laden (PBO) → Feldänderung (PAI) → Eingabeprüfung → Update/Verbuchung
(Ablauf synchron in Update-V1-Worker) → Rücknavigation (Historie).

### 7.2 REST/OData

Client → REST (Token-Auth) → Handler (oapi-codegen) → DB-Layer mit
Mandanten-RLS + Berechtigungsprüfung. Idempotenz-Keys für wiederholbare
Operationen.

### 7.3 Batch

Scheduler → Pool → Job (Batch-Worker) → DB, Redis, Spool.

### 7.4 Transport

RFC-ähnliche Aufrufe (sync/async/transaktional/gequeued) und Message-Pool
→ Enqueue/Dequeue mit Dead-Letter.

Protokolldetails, Envelope, Fehler- und Idempotenzmodell: `docs/PROTOCOL.md`.

## 8. Sicherheitsschichten

1. **Transport:** TLS für alle Schnittstellen; WebSocket-Ping/Pong,
   Keep-Alive, Timeout.
2. **Authentifizierung:** OIDC (JWT), SAML (Redirect-POST), MFA optional.
3. **Autorisierung:** serverseitiger Authority-Check auf jedem Befehl/Aktivität
   (Berechtigungsobjekte mit Aktivitäten); keine Client-seitige Prüfung als
   einzige Hürde.
4. **Daten:** Mandanten-RLS auf DB-Ebene; Secrets nur via Env/CI-Secrets
   (kein Hardcode); Lizenz- und Lizenzprüfung vor jeder neuen Abhängigkeit.
5. **Skript-Runtime:** Sandbox mit Limits, kein FS-/Netzwerkzugriff ohne
   Freigabe (Gaps G-05).
6. **Audit:** Audit-Log unveränderlich, Teil der Compliance.

## 9. Observability

- **OpenTelemetry:** Traces/Metrics/Spans für Dispatcher, Worker-Pools,
  DB-Layer, Interpreter.
- **Prometheus + Grafana:** Metriken (QPS, Latenz p95/p99, Fehlerrate,
  Lock-Wait, Queue-Längen).
- **Healthchecks:** `/actuator/health`-äquivalent (Go: eigenes HTTP-Handler):
  DB, Redis, Cache-Lock, Lizenzserver (wenn vorhanden).
- **Application Log:** strukturierter Log mit Korrelations-ID (Request-ID,
  Session-ID, Tenant-ID).

## 10. Deployment

- **Docker:** Multi-Stage-Images, non-root User, Healthcheck; Dev-Compose-Stack
  (Server, PostgreSQL, Redis) für lokale Entwicklung.
- **Helm/Kubernetes:** Ingress, Secrets (Secrets-Manager), HPA, PDB,
  Mandanten-Klon-Sandbox (Cluster-Isolation).
- **Mehrere Systeme (DEV/QAS/PRD):** gleiche Images, unterschiedliche
  Konfiguration (Mandanten, System).
- **CI:** GitHub Actions — Build, Test, SAST (Semgrep/CodeQL),
  Dependency-Scan (Trivy/OSV), Container-Scan, SBOM (Syft, CycloneDX).

Lokale Ausführung ohne Docker war in der Phase-0-Umgebung nicht möglich
(Gaps G-02); CI ist die primäre Verifikationsebene bis Dev-Umgebung
provisioniert ist.

## 11. Qualitätsziele (Referenz: `docs/PRODUCT.md` §7.3, `docs/PERFORMANCE.md`)

| Ziel | Messmethode | Schwellenwert |
|---|---|---|
| p95 Dialogschritt | Lasttest k6, 500 gleichzeitige Benutzer | < 300 ms |
| Server-Kern-Testabdeckung | Go-`go test -cover` | ≥ 80 % |
| Mandantentrennung | Negativ- und Positivtests (DB-seitig erzwungen) | grün |
| Verbuchung | Fehlerfall-Tests: vollständiger Rollback | grün |
| Sicherheits-Scan | SAST/Dependency-/Container-Scan | keine kritischen/hohen Schwachstellen |
| Web-Client | WCAG 2.1 AA | geprüft |

## 12. Offene Architekturfragen

- ADR-0003 (Mandantenmodell) wird nach den ersten RLS-Integrationstests
  (Phase 2.8) bestätigt oder eskaliert (siehe `docs/DECISIONS.md`).
- Protobuf-Übergang (ADR-0004): erst nach Performance-Messung.
- Event-Bus für Enqueue/Message: in-Process (Channels) vorerst (ADR-0005-Register);
  externe Auslagerung (Phase 7).
- Lizenzserver-Modell (Editionen) und Mandanten-SaaS-Betrieb: Phase 10.
