# Entscheidungsregister (DECISIONS)

**Stand:** 2026-12-23 · Phase 1/2
**Regel:** Technische und architektonische Entscheidungen werden als nummerierte ADR in
`docs/adr/` geführt und hier registriert. Statuswerte: `vorgeschlagen` → `angenommen` /
`abgelehnt`; `angenommen` kann durch ein späteres ADR auf `superseded by ADR-XXXX` gesetzt
werden. Entscheidungen, die **nur der Auftraggeber** treffen kann, stehen in
`docs/MASTERPLAN.md` §16 (E1–E5) und sind hier nicht gelistet.

Jede `angenommen`-Entscheidung ist reversibel, solange kein Kundenkontakt und kein Release
erfolgt ist (siehe MASTERPLAN §16). Abweichungen von der Produktvorgabe werden zusätzlich
in `docs/GAPS.md` dokumentiert.

---

## Register

| ADR | Titel | Status | Datum | Datei |
|---|---|---|---|---|
| ADR-0001 | Serversprache und Laufzeit: **Go** (Abweichung von „Kotlin/Spring Boot zuerst") | angenommen | 2026-12-14 | `adr/0001-server-runtime-language.md` |
| ADR-0002 | Monorepo-Layout: `server/` (Go), `client/` (Electron+React+TS, pnpm), `server/proto/` (gemeinsame Protokoll-Artefakte), `server/infra/` (Docker, Helm, Compose), `tools/` (CI, SBOM), `docs/` | vorgeschlagen | — | `adr/0002-monorepo-layout.md` (Phase 1) |
| ADR-0003 | Mandantenmodell: **shared schema + PostgreSQL Row-Level Security**, Mandant als Pflicht-Spalte in jeder Tabelle, DB-seitig erzwungen | vorgeschlagen | — | `adr/0003-tenant-model.md` (Phase 1/2) |
| ADR-0004 | Protokoll: WebSocket, zuerst **JSON**, später Protobuf; eine gemeinsame OpenAPI/Proto-Quelle, Code-Generierung auf beiden Seiten (kein Drift) | vorgeschlagen | — | `adr/0004-protocol.md` (Phase 1) |
| ADR-0005 | Schema-Migrationen: Go-Tool `goose` mit eigenem Dateiformat (`0000n_name.sql`, Abschnitte `+goose Up/Down`); das Flyway-Format wurde aufgegeben | angenommen (mit ADR-0001) | 2026-12-14 | `adr/0001-server-runtime-language.md` §Vermerk; GAPS G-04 |
| ADR-0006 | Aktionscode-Systematik: eigenes Namespace-Schema `DOMÄNE.OBJEKT.NR` (z. B. `MM.MAT.001`), Kollisionsprüfung gegen interne Sperrliste, keine fremden Codes | vorgeschlagen | — | `adr/0006-action-codes.md` (Phase 1); RISKS R-02 |
| ADR-0007 | Event-Bus intern: In-Process (Channels) zuerst, externe Auslagerung (NATS/Redis Streams) nur bei Bedarf in Phase 7+ | vorgeschlagen | — | Phase 1 |
| ADR-0008 | Skriptsprache: bewusst reduziertes Subset (siehe `docs/PRODUCT.md` §6), ANTLR-Go-Target, Sandbox-Limits | vorgeschlagen | — | Phase 4 |
| ADR-0009 | RLS per **FORCE** erzwingen (fail-closed), Session-Lookup mandantenlos per Token-Hash | angenommen | 2026-12-18 | `adr/0009-rls-force-session-lookup.md`; GAPS G-09 |
| ADR-0010 | Connector-Secrets nur mit Präfix `TALVIX_CONN_`, ausgehende Verbindungen gefiltert | vorgeschlagen (umgesetzt) | 2026-12-23 | `adr/0010-connector-secrets-and-egress.md`; GAPS G-13 |

## Festlegungen ohne eigenes ADR (Phase 0, geringes Gewicht)

| # | Festlegung | Begründung |
|---|---|---|
| D-01 | Arbeitsname **TALVIX** nur intern; keine externe Verwendung vor Markenfreigabe | Markenprüfung steht aus |
| D-02 | Keine geschützten Marken, Produktnamen, Logos, Screenshots, Icons anywhere im Repo (Code, Doku, Marketing) | Rechtsrahmen §2 |
| D-03 | Conventional Commits, kleine Schritte; Branch `master` (lokales Solo-Repo, kein Remote) | MASTERPLAN §0 |
| D-04 | Sprache der Doku: Deutsch; Code, Kommentare, Commit-Messages: Englisch | Konsistenz; Zielgruppe Doku DACH |
| D-05 | Alle Zahlen zu Wettbewerbern/Markt in `docs/GTM/MARKET_ANALYSIS.md` tragen Verifikationsmarker; unbelegte Aussagen werden gestrichen, nie erfunden | MASTERPLAN Phase-0-Abnahme |

## Review-Triggers

- ADR-0001 wird spätestens vor Phase 6 (SDK/Plugin-Framework) wiederevaluiert (siehe ADR-0001 §Wiederevaluierung).
- ADR-0003 (Mandantenmodell) wird nach den ersten RLS-Integrationstests (Phase 2.8) bestätigt oder auf Schema-per-Mandant eskaliert.
- Jede Änderung an MVP-Scope (PRODUCT.md §7) erfordert einen Eintrag hier.
