# Data Dictionary — Kern-Metadatenmodell

**Dokumentversion:** 0.1 · 2026-12-15 · Phase 1
**Bezug:** `docs/ARCHITECTURE.md` §6.3, MASTERPLAN Aufgabe 1.3 / A3, ADR-0001 (Go, DDL-Generierung selbst), Gaps G-04 (Migrationen via goose im Flyway-Format)
**Geltung:** Metadatenmodell des Plattform-Kerns (Mandant, Benutzer, Rechte, Audit, Dictionary selbst, Nummernkreise, Änderungsbelege). Fachmodule (A11) hängen sich als eigene Tabellen an.

---

## 1. Ziele

1. Zentrale, versionierte Definition aller Tabellen/Views/Felder (eigene Spec, Clean-Room).
2. **Aktivierung generiert DDL** (CREATE TABLE/INDEX, RLS-Policies) — kein Hand-SQL.
3. Jede Tabelle trägt `tenant_id` (Mandantentrennung via RLS, ADR-0003).
4. Änderungsprotokoll für Dictionary-Objekte (wer, wann, was).
5. Mehrsprachigkeit für Texte (DE/EN Kern, erweiterbar).

## 2. Dictionary-Objekttypen

| Objekttyp | Zweck | Beispiel |
|---|---|---|
| **Domäne** | wiederverwendbarer Wertebereich + Format | `DOM_BUTXT` (Buchungskreis-Text), `DOM_UUID`, `DOM_DEC13_2` |
| **Datenelement** | semantischer Feldtyp mit Domäne + Beschreibungstext | `DE_USERNAME`, `DE_AMOUNT` |
| **Struktur/Strukturtyp** | wiederverwendbare Feldgruppe | `STR_AUDIT` (created_at/by, changed_at/by) |
| **Tabelle** | persistente Entität (DDIC-Tabelle) | `TENANT`, `USER_ACCOUNT`, `ROLE`, `AUDIT_LOG` |
| **View** | logische Sicht auf Tabellen | `V_USER_ROLES` |
| **Suchhilfe** | Wertehilfe für Felder/Selektionsbilder | `SH_USERNAME` |
| **Sperrobjekt** | Enqueue/Dequeue-Objekt | `LOCK_OBJECT` |
| **Texttabelle** | mehrsprachige Texte zu Schlüsseln | `TXT_*` |
| **Nummernkreis-Objekt** | lückenlose Nummerierung (GoBD) | `NR_OBJECT` |

## 3. Kern-Tabellen (Phase 1/2, autoritativ für Migration `V1__init_schema.sql`)

Alle Tabellen: `tenant_id UUID NOT NULL` + `id UUID PRIMARY KEY` + zusätzlich
`STR_AUDIT`-Felder (`created_at timestamptz`, `created_by text`, `changed_at`, `changed_by`).

### 3.1 System/Mandant

| Tabelle | Inhalt |
|---|---|
| `TENANT` | Mandant (id, name, status aktiv/gesperrt, schema-version, erstellt) |
| `SYSTEM_PARAMETER` | Profilparameter (key, value, mandantenspezifisch ja/nein) |
| `LICENSE` | Lizenzinformationen (Edition, Ablauf, Features) |

### 3.2 Benutzer/Rechte (A2)

| Tabelle | Inhalt |
|---|---|
| `USER_ACCOUNT` | Benutzerstamm (username, hash, status, MFA-Secret-Ref, letzte Anmeldung) |
| `ROLE` | Rolle (name, beschreibung) |
| `ROLE_ASSIGNMENT` | Benutzer↔Rolle (mit Gültigkeit) |
| `PERM_OBJECT` | Berechtigungsobjekt (objekttyp, name) |
| `PERM_ACTIVITY` | Aktivität je Objekt (z. B. anzeigen/anlegen/ändern/löschen/sperren) |
| `ROLE_PERM` | Rolle↔Objekt↔Aktivität |
| `SOD_RULE` | Funktionstrennungs-Regel (SoD, Enterprise) |
| `SESSION` | serverseitige Sessions (token-hash, mandant, ablauf, letzte Aktivität) |
| `AUDIT_LOG` | unveränderliches Audit-Log: aktion, objekt, objekt-id, vor-wert, nach-wert, benutzer, mandant, zeitstempel, hash-kette (prev_hash) |

### 3.2a Fachtabellen (Migration `00006_business.sql`)

| Tabelle | Inhalt |
|---|---|
| `MATERIAL` | Materialstamm (Nummer, Bezeichnung, Art, Einheit, Preis, Sperrkennzeichen) |
| `PARTNER` | Lieferanten und Kunden (`role`) |
| `PURCHASE_ORDER`, `PURCHASE_ORDER_ITEM` | Bestellung mit Positionen |
| `SALES_ORDER`, `SALES_ORDER_ITEM` | Kundenauftrag mit Positionen |
| `GL_ACCOUNT` | Sachkonten |
| `GL_DOCUMENT`, `GL_ITEM` | Buchungsbelege, unveränderlich; Soll = Haben prüft die Datenbank beim Commit |

### 3.3 Dictionary selbst (selbstbeschreibend)

| Tabelle | Inhalt |
|---|---|
| `DD_DOMAIN` | Domänen |
| `DD_ELEMENT` | Datenelemente (Referenz auf Domäne, Texte) |
| `DD_TABLE` | Tabellen |
| `DD_FIELD` | Felder (Tabelle, Datenelement, Position, Schlüsselfeld, Pflicht) |
| `DD_VIEW`, `DD_VIEWFIELD` | Views |
| `DD_SEARCHAID` | Suchhilfen |
| `DD_LOCKOBJECT` | Sperrobjekte |
| `DD_NRANGE` | Nummernkreise |
| `DD_CHANGE` | Änderungsprotokoll der Dictionary-Objekte |
| `TXT_*` | mehrsprachige Texte (spraочия, key, text) |

### 3.4 Verbuchung/Nummernkreise/Änderungsbelege (A7)

| Tabelle | Inhalt |
|---|---|
| `NUMBER_RANGE` | Nummernkreis (objekt, mandant, nr, stand) — lückenlos, GoBD |
| `CHANGE_DOCUMENT` | Änderungsbeleg (objekt, id, aktion, vor/nach, benutzer, zeit) |
| `LONGTEXT` | Langtexte |
| `ARCHIVE_INDEX` | Archivierungsindex + Löschkonzept (DSGVO) |

## 4. Aktivierung & DDL-Generierung

- Dictionary-Objekte werden in `DD_*` gepflegt; **Aktivierung** generiert DDL:
  `CREATE TABLE`, PK/FK-Constraints, Indexe, **RLS-Policy pro Mandant** (`ENABLE ROW LEVEL SECURITY` + Policy auf `tenant_id`).
- Migrationen laufen über `goose` im Flyway-Format (`server/db/migrations/V<n>__<name>.sql`),
  ausgeführt beim Server-Start (oder CLI `migrate up`), Version in `goose_db_version`.
- Pufferung (Buffering): Dictionary-Cache im Redis pro Server; invalidiert bei Änderung.

## 5. Berechtigungsmodell im Dictionary

- Jeder Zugriff auf Dictionary-/Fach-Tabellen läuft über serverseitigen Authority-Check
  (Objekt + Aktivität, `PERM_OBJECT`/`PERM_ACTIVITY`). RLS wirkt zusätzlich auf DB-Ebene.
- Negativtests je Aktivität sind Release-Gate (MASTERPLAN Phase 2 Abnahme).

## 6. Mehrsprachigkeit

- Texte in `TXT_*` (Sprachschlüssel `DE`/`EN` als Kern); Feldbeschriftungen der
  Screen-Engine referenzieren Texte (nicht hartkodiert).

## 7. Offene Punkte

- Texttabellen-Generierung je Sprache in Phase 2.
- Archivierungs-Löschkonzept (DSGVO) in Phase 5/8.
