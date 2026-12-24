# Masterplan

**Produkt:** siehe `docs/PRODUCT.md` (Arbeitsname, Markenprüfung ausstehend)
**Stand:** 2026-12-14 · Phase 0 abgeschlossen → Phase 1 begonnen
**Governance:** Dieses Dokument ist die führende Quelle für Phasen, Aufgaben und Definition of Done.
Jede Änderung an Umfang oder Reihenfolge wird hier mit Begründung eingetragen.

---

## 0. Arbeitsregeln

| Regel | Umsetzung |
|---|---|
| Keine Platzhalter im Produktivcode | Reviews prüfen auf `TODO`, `FIXME`, `NotImplementedError` |
| Keine Pseudocode / Stubs in Produktivcode | Unit-Tests müssen grün sein, bevor eine Aufgabe abgehakt wird |
| Small Steps, Conventional Commits | `feat(server): ...`, `docs(legal): ...`, `fix(client): ...` |
| Doku immer mitziehen | Codeänderung ohne Dokuänderung = nicht fertig |
| Abweichungen vom Vorbildverhalten | Jede Abweichung in `docs/GAPS.md` mit Begründung |
| Nicht Realisierbares | `docs/GAPS.md` + bestmögliche Näherung, nie stillschweigend weglassen |
| Clean-Room | Spec-Team und Implementierungsteam personell/organisatorisch getrennt |

### Definition of Done (DoD) — gilt für jede Phase

Eine Phase gilt als abgeschlossen, wenn **alle** Kriterien erfüllt sind:

1. Code vollständig implementiert (keine Stubs, keine Platzhalter)
2. Tests grün, Testabdeckung Server-Kern ≥ 80 %
3. Dokumentation aktuell (inkl. `docs/GAPS.md`, `docs/DECISIONS.md`)
4. Masterplan abgehakt (`[x]`)
5. Security-Scan grün (SAST, Dependency-Scan, Container-Scan)
6. SBOM erzeugt und im CI archiviert
7. Keine offenen kritischen/hohen Schwachstellen

---

## 1. Roadmap-Übersicht

| Phase | Thema | Ziel | Status |
|---|---|---|---|
| 0 | Strategie, Rechtsrahmen, Funktionskatalog | Belastbare Grundlage, MVP-Schnitt | `[x]` 2026-12-14 |
| 1 | Architektur, Protokoll, Datenmodell, Repo, CI/CD | Lauffähiges Grundgerüst | `[~]` |
| 2 | Server-Kern: Sessions, Login, Mandant, DB, Dictionary, Rechte, Sperren | Sicherer Fundament-Kern | `[ ]` |
| 3 | Dynpro-Engine, Transaktionsruntime, Client-Grundgerüst | **MVP / Demo-Meilenstein** | `[ ]` |
| 4 | Skript-Interpreter, Reports, Selektionsbilder, ALV | Programmierbarkeit | `[ ]` |
| 5 | Verbuchung, Batch, Spool, Nummernkreise, Belege | Belastbare Fachlogik | `[ ]` |
| 6 | Entwicklerwerkzeuge, Transportwesen, SDK/Plugin-Framework | Erweiterbarkeit | `[ ]` |
| 7 | Schnittstellen (RFC-ähnlich, OData, EDI), Administration/Monitoring | Integration & Betrieb | `[ ]` |
| 8 | Fachmodule, Branchen-Templates, Lokalisierung DE | Markttaugliche Fachlogik | `[ ]` |
| 9 | Migration & Onboarding, UX-Onboarding | Markteintritt | `[ ]` |
| 10 | SaaS-Betrieb, Lizenzserver, Update-Mechanismus | Betriebsreife | `[ ]` |
| 11 | Härtung: Security, Performance, Barrierefreiheit, Pentest-Vorbereitung | Release-Qualität | `[ ]` |
| 12 | GTM-Artefakte, Doku-Portal, Pilotprogramm, Release-Checkliste | Vermarktung | `[ ]` |
| 13 | Release 1.0, Support-Setup, Roadmap und Betrieb | GA | `[ ]` |

Status-Legende: `[ ]` offen · `[~]` in Arbeit · `[x]` abgeschlossen · `[!]` blockiert (Grund in `docs/GAPS.md`)

---

## 2. Phase 0 — Produktstrategie, Rechtsrahmen, Funktionskatalog

> Ziel: Produkt verstehen und absichern, bevor Code entsteht. Ergebnis ist die
> Grundlage für alle späteren Phasen.

### 2.1 Aufgaben

- [x] **0.1** Repo-Struktur anlegen (Monorepo, Server/Client/Tools/Docs/Infra)
- [x] **0.2** `docs/PRODUCT.md` — Zielbild, Nutzer, Wertversprechen, MVP-Schnitt
- [x] **0.3** Clean-Room-Prozess, Teamtrennung, Quellenverzeichnis
- [x] **0.4** Lizenzstrategie, SBOM-Prozess, Konfliktprüfung
- [x] **0.5** Juristisches Risikoregister mit Anwaltspflicht
- [x] **0.6** Funktionskatalog mit MoSCoW-Priorisierung → `docs/GTM/FEATURE_MATRIX.md`
- [x] **0.7** MVP-Definition (Scope In/Out, Abnahmekriterien) → `docs/PRODUCT.md` §MVP
- [x] **0.8** Wettbewerbs- und Positionierungsanalyse → `docs/GTM/MARKET_ANALYSIS.md`, `docs/GTM/POSITIONING.md`
- [x] **0.9** Sicherer Arbeitsname + Markenprüf-Auftrag (DPMA/EUIPO/TMview)
- [x] **0.10** `docs/DECISIONS.md` + erstes ADR (Sprachwahl, Namenskonventionen, Monorepo)

### 2.2 Abnahmekriterien Phase 0

- Funktionskatalog deckt A1–A12, B1–B6, C1–C8 vollständig ab (MoSCoW je Element)
- MVP ist auf ein Team und ein Quartal fokussiert, Abnahmekriterien messbar
- Rechtsdokumente existieren und benennen explizit die Prüfpflicht durch Fachanwalt
- Wettbewerbsmatrix enthält ausschließlich belegbare oder klar als unbelegt markierte Aussagen
- Keine geschützten Marken in Produktnamen, Transaktionscode-Listen oder Marketingtexten

---

## 3. Phase 1 — Architektur, Protokoll, Datenmodell, Repo, CI/CD, SBOM, Docker

- [x] **1.1** `docs/ARCHITECTURE.md` — Komponenten, Datenflüsse, Mandantentrennung, GRC
- [x] **1.2** `docs/PROTOCOL.md` — WebSocket/Protobuf-Protokoll, REST/OData, Fehler- und Idempotenzmodell
- [x] **1.3** `docs/DATA_DICTIONARY.md` — Kern-Metadatenmodell (Domänen/Datenelemente/Tabellen)
- [x] **1.4** `docs/DECISIONS.md` — ADR-Register (Sprache, Build, Mandantenmodell, Event-Bus)
- [x] **1.5** Monorepo-Setup: Gradle (Server), pnpm (Client), Go? — gemäß ADR
- [x] **1.6** Flyway-Migrationsbasis + Mandanten-Schema-Muster
- [x] **1.7** Docker-Grundgerüst: Multi-Stage-Images, non-root, Healthcheck, Compose-Stack
- [x] **1.8** Helm-Chart-Grundgerüst mit Ingress, Secrets, Autoscaling, PDB
- [x] **1.9** GitHub Actions: Build, Test, SAST (Semgrep/CodeQL), Dependency-Scan (Trivy/OSV), Container-Scan, SBOM (Syft), License-Scan
- [x] **1.10** OpenTelemetry + Prometheus/Grafana-Grundgerüst
- [x] **1.11** `docs/adr/` — nummerierte Architecture Decision Records

**Abnahmekriterien:** `docker compose -f server/docker-compose.yml up` startet einen gesunden Server; CI läuft auf Push
und erzeugt SBOM + Scan-Reports; Architektur- und Protokolldokument sind implementiert
(konsistent nachgeprüft).

---

## 4. Phase 2 — Server-Kern

- [x] **2.1** Mandantenmodell: shared schema + RLS (`app.tenant_id`), V1/V2-Migrationen (Mandantenkopie: Phase 9)
- [x] **2.2** Benutzer, Rollen, Berechtigungsobjekte mit Aktivitäten, serverseitiger Authority-Check (authz.Check)
- [x] **2.3** Audit-Log (Hash-Kette, unveränderlich), Session-Verwaltung (Token-Hash, TTL, Resume)
- [~] **2.4** Login: Passwort+Session implementiert; SSO (OIDC/SAML), MFA, SoD-Prüfung, Notfallbenutzer offen
- [x] **2.5** DB-Layer (pgx-Pool, WithTenant-TX, SET LOCAL), Sperrobjekt-Tabelle (lock_object); Enqueue/Dequeue-Logik Phase 5
- [~] **2.6** Dictionary-Grundgerüst: DD-Tabellen (V2), Aktivierung/DDL-Service folgt
- [ ] **2.7** Pufferung (Buffering), Mehrsprachigkeit, Änderungsprotokoll
- [ ] **2.8** Mandantentrennung Integrationstests + Lasttests (k6)

**Abnahmekriterien:** Berechtigungs-Umgehung technisch unmöglich (Negativtests je Aktivität),
Mandanten-Isolation per Test nachgewiesen, Audit-Log unveränderlich (Hash-Kette).

---

## 5. Phase 3 — Dynpro-Engine, Transaktionsruntime, Client-Grundgerüst

- [ ] **3.1** Screenmodell: Screens, Subscreens, Tabstrips, Table Controls
- [ ] **3.2** Prozesslogik: PBO/PAI, CHAIN, OK-Codes, GUI-Status, Meldungstypen, Delta-Updates
- [ ] **3.3** Command-Field- und Navigationskonzept (`/n /o /i /h /nex`), Historie, Favoriten
- [ ] **3.4** Generischer Masken-Renderer im Client (alle Feldtypen, Tastatur, F1–F12)
- [ ] **3.5** Client-Grundgerüst: Electron + React + TS, Web-Build, i18n (DE/EN), Themes
- [ ] **3.6** Transaktionsregistry, Selektionsbilder, Varianten, Listen

**Abnahmekriterien:** End-to-End-Demo — Anmeldung, Transaktion starten, Liste anzeigen,
Werte ändern, speichern. Latenz p95 < 300 ms lokal.

---

## 6. Phase 4 — Skript-Interpreter, Reports, Selektionsbilder, ALV

- [ ] **4.1** ANTLR-Grammatik für das Skript-Subset (Lexer/Parser/Visitor)
- [ ] **4.2** Laufzeit: Typen, interne Tabellen, Kontrollstrukturen, Funktionsbausteine, Ausnahmen
- [ ] **4.3** Open-SQL-Äquivalent mit Prepared Statements und Berechtigungsprüfung
- [ ] **4.4** Syntaxprüfung, Kurzdump, Debugger-Schnittstelle
- [ ] **4.5** Sandboxing: CPU-/Speicher-/Zeitlimits, kein FS-/Netzwerkzugriff ohne Freigabe
- [ ] **4.6** ALV-Grid im Client: Sortierung, Filter, Summen, Layouts, Zellbearbeitung, Export (XLSX/PDF/CSV)

---

## 7. Phase 5 — Verbuchung, Batch, Spool, Nummernkreise, Belege

- [ ] **5.1** LUW-Verbuchung, Enqueue/Dequeue, Verbucher-Worker, Dead-Letter
- [ ] **5.2** Batch-Jobs und -Ketten, Scheduler, Restart-Semantik
- [ ] **5.3** Spool & PDF-Output, Application Log
- [ ] **5.4** Nummernkreise (mandanten- und systemweit, lückenlos nach GoBD-Regeln)
- [ ] **5.5** Änderungsbelege (Belegprinzip), Langtexte, Archivierung mit Löschkonzept

---

## 8. Phase 6 — Entwicklerwerkzeuge, Transportwesen, SDK/Plugin-Framework

- [ ] **6.1** Objektbrowser, Transaktionspflege, Tabellenbrowser, Funktionsbaustein-Editor mit Highlighting/Completion
- [ ] **6.2** Screen-/Menü-Painter (grafisch), Debugger-UI
- [ ] **6.3** Transportaufträge: Erzeugung, Freigabe, Import, Objekt-/Systemsperren, Rollback
- [ ] **6.4** Customizing/Workbench-Trennung, Mehrsystem-Landschaft
- [ ] **6.5** Öffentliches SDK, Plugin-/Extension-Framework mit Signierung und Versionierung
- [ ] **6.6** Marktplatz-Spezifikation, Partner-Sandbox, Entwicklerportal, OpenAPI-Referenz

---

## 9. Phase 7 — Schnittstellen, Administration/Monitoring

- [ ] **7.1** RFC-ähnliche Aufrufe (sync/async/transaktional/gequeued) + IDoc-ähnliche Nachrichten
- [ ] **7.2** REST/OData, Webhooks, EDI-Basis (EDIFACT, XRechnung, ZUGFeRD)
- [ ] **7.3** Admin-Konsole: Prozessübersicht, Sperrliste, Verbucher, Dumps, Systemlog, Profilparameter
- [ ] **7.4** Healthchecks, Metriken, Alerting, Backup/Restore

---

## 10. Phase 8 — Fachmodule, Branchen-Templates, Lokalisierung DE

- [ ] **8.1** Stammdaten (Material, Debitor, Kreditor, Sachkonto, Kostenstelle)
- [ ] **8.2** Einkauf, Vertrieb, Lager
- [ ] **8.3** Finanzbuchhaltung mit Belegprinzip, Anlagenbuchhaltung (Basis), Controlling (Basis), Personal (Basis)
- [ ] **8.4** Branchen-Templates (Handel, Fertigung, Dienstleistung) inkl. SKR03/SKR04, Standardrollen
- [ ] **8.5** DE-Lokalisierung: Umsatzsteuer-Voranmeldung, E-Rechnung, DATEV-Export, GoBD-Archiv

---

## 11. Phase 9 — Migration & Onboarding, UX-Onboarding

- [ ] **9.1** Import-Assistent (CSV/XLSX/XML/IDoc-ähnlich)
- [ ] **9.2** Mapping-Designer mit Transformationsregeln, Validierungs-/Probelauf, Fehlerprotokoll
- [ ] **9.3** Migrationsleitfäden je Fachbereich, Datenqualitäts-Dashboard
- [ ] **9.4** Initial-Setup-Wizard (Firmenstruktur, Kontenplan, Nummernkreise)
- [ ] **9.5** Geführte Touren, kontextsensitive Hilfe, Demo-Daten-Generator

---

## 12. Phase 10 — SaaS-Betrieb, Lizenzserver, Update-Mechanismus

- [ ] **10.1** Multi-Tenant-Isolation (Härtetest), Provisionierung per API
- [ ] **10.2** Self-Service-Portal, Metering, Abrechnungsschnittstelle
- [ ] **10.3** Backup je Mandant, Datenexport/Exit-Strategie, EU-Datenresidenz
- [ ] **10.4** Lizenzserver (Editionen, Benutzerzahl, Zeiträume, Offline-Lizenzdatei)
- [ ] **10.5** Update-/Patch-Mechanismus mit Rollback

---

## 13. Phase 11 — Härtung

- [ ] **11.1** Threat Model (STRIDE), Pentest-Vorbereitung, Secrets-Management, Härtungsleitfaden
- [ ] **11.2** Schwachstellen-Disclosure-Prozess (Security Policy, Kontakt, Fristen)
- [ ] **11.3** Performance-Ziele & Messung → `docs/PERFORMANCE.md` (k6)
- [ ] **11.4** Barrierefreiheit WCAG 2.1 AA im Client, automatisierte Prüfungen
- [ ] **11.5** ISO 27001 / SOC 2 Kontrollmapping, AVV-Vorlage, TOMs

---

## 14. Phase 12 — GTM-Artefakte

- [ ] **12.1** `docs/GTM/MARKET_ANALYSIS.md` (Wettbewerbsmatrix)
- [ ] **12.2** `docs/GTM/POSITIONING.md` (Personas, Botschaften, USP)
- [ ] **12.3** `docs/GTM/LANDINGPAGE.md`, `PRODUCT_DESCRIPTION.md`, `FEATURE_MATRIX.md`, `FAQ.md`
- [ ] **12.4** `docs/GTM/DEMO.md` — Docker-Compose-Demo, Beispielunternehmen, 15-Min-Skript
- [ ] **12.5** `docs/GTM/PILOT_PROGRAM.md` — Kriterien, Vertragseckpunkte (Anwaltsprüfung), Feedback, Referenzfall
- [ ] **12.6** `docs/GTM/PARTNER_PROGRAM.md` — Stufen, Schulung, Zertifizierung
- [ ] **12.7** `docs/GTM/DOCS_PORTAL.md` — Benutzer-/Admin-/Entwicklerhandbuch, Migrationsleitfaden, Release Notes, Video-Skripte
- [ ] **12.8** `docs/GTM/ROADMAP.md` — öffentlich/intern, Versionierung, Support-Lebenszyklus
- [ ] **12.9** `docs/GTM/METRICS.md` — Aktivierungsrate, Time-to-first-Value, Churn, NPS
- [ ] **12.10** `docs/GTM/PRICING.md` — Editionen, Preisvarianten, Kostenstruktur, Break-even
- [ ] **12.11** `docs/GTM/RELEASE_CHECKLIST.md` — Marktfreigabe-Checkliste

---

## 15. Phase 13 — Release 1.0

- [ ] **13.1** Release-Signierung, reproduzierbare Builds, SBOM-Artefakt-Bündel
- [ ] **13.2** Support-Setup, SLAs, Runbooks, Eskalationswege
- [ ] **13.3** Roadmap & Betriebsmodell, Support-Lebenszyklus-Policy

---

## 16. Offene Entscheidungen (nur durch Auftraggeber)

| # | Frage | Status | Blockiert |
|---|---|---|---|
| E1 | Markenname endgültig vergeben (Arbeitsname läuft) | offen | Phase 12 (Marketing), Release |
| E2 | Edition Preise und Zielmarge | offen | Phase 12 |
| E3 | Ziel-Betriebsmodell der ersten Kunden: On-Premise, Managed oder beides | offen | Phase 1 Architekturentscheidung |
| E4 | Erster Pilotkunde und Branche für Branchen-Template-Priorisierung | offen | Phase 8 |
| E5 | Zertifizierungsziel: ISO 27001, SOC 2 oder beides (Reihenfolge) | offen | Phase 11 |

Alle übrigen Entscheidungen werden als ADR in `docs/DECISIONS.md` getroffen und sind
reversibel, solange kein Kundenkontakt oder Release erfolgt.
