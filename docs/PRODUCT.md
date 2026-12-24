# Produktspezifikation

**Arbeitsname:** TALVIX (Arbeitscodename — Markenfreigabe ausstehend)
**Dokumentversion:** 0.3 · 2026-12-14 · Phase 0
**Status:** Entwurf zur Abstimmung · Freigabe erforderlich (siehe `docs/DECISIONS.md`)

---

## 1. Problemstatement

Kleine und mittlere Unternehmen (50–2.000 Mitarbeitende) in der DACH-Region stehen
dilemmisch da:

- **Klassische Transaktions-ERP-Systeme** sind mächtig, aber die Einführung dauert
  Monate bis Jahre, die Lizenz- und Beratungskosten dominieren die TCO, und die
  Erweiterbarkeit hängt an einem proprietären Erweiterungsmodell.
- **Moderne Web-ERP-Produkte** sind schnell eingeführt, adressieren aber eine
  fachfremde Denkweise: Anwender mit langjähriger ERP-Erfahrung erwarten
  Transaktionscode, Selektionsbild, Varianten, Listen und eine Meldungslogik,
  die es dort nicht gibt.
- **Branchenlösungen** sind gut, aber teuer und eng.

Wer die ERP-Einführungsdauer auf Wochen statt Jahre verkürzen will, braucht eine
Plattform, die **vertraute Transaktionsbedienung** mit **moderner, offener Technik**
und **niedrigen Implementierungskosten** verbindet.

> **Produktsatz:** Eine transaktionsorientierte ERP-Plattform, die erfahrene
> ERP-Anwender ohne Neuorientierung produktiv arbeiten lässt — und die in Wochen
> statt Jahren eingeführt wird.

---

## 2. Zielbild (Value Proposition)

| Aspekt | Zielbild |
|---|---|
| **Einführungsdauer** | Erstes produktives Modul in ≤ 4 Wochen; vollständiger Regelbetrieb ≤ 12 Wochen |
| **Betriebskosten** | Ein Container-Stack, ein PostgreSQL-Cluster, ein Redis. Betrieb durch einen Systemadministrator statt eines spezialisierten ERP-Betriebsteams |
| **Bedienlogik** | Transaktionscode, Befehlsfeld, Maskenfluss, Listen/Grids, Varianten, Meldungsarten — vertraut für ERP-erfahrene Anwender |
| **Erweiterbarkeit** | Öffentliches SDK, signierte Plugins, versioniert, dokumentierte Marktplatz-Schnittstelle |
| **Migration** | Import-Assistent mit Mapping-Designer, Probelauf und Fehlerprotokoll als Kernfunktion, nicht als Zusatz |
| **Compliance** | Auftragsverarbeitung und Audit-Log als Sicherheitsfeatures des Hosts; deutsche Mandant-Isolation |
| **Technologie** | Container, REST/OData, horizontale Skalierung, Cloud oder On-Premise aus derselben Codebasis |

### 2.1 Nicht-Ziele (bewusste Abgrenzung)

- Kein vollständiger ERP-Funktionsumfang am Tag 1 — der MVP deckt **einen Fachbereich
  vollständig** ab (Stammdaten + Beleg + Liste), nicht alle Module halb.
- Kein Nachbau proprietärer Produkte. Funktionale Parität ist ein Ziel der
  *Bedienkonzepte*, nicht der Bildschirmdetails.
- Keine Bilanz-/Steuerberatung. Fachmodule liefern buchhalterische Grundfunktionen und
  Exportformate; die Prüfung liegt beim Steuerberater.

---

## 3. Zielgruppen und Personas

### 3.1 Primäre Persona: „Der Mittelstands-Anleiter"

- **Rolle:** Fachbereichsleiter/in Produktion, Einkauf, Vertrieb oder Buchhaltung
- **Profil:** 15–30 Jahre ERP-Erfahrung mit transaktionsorientierten Systemen; lernt neue
  Masken in Minuten; erwartet einen Transaktionscode, um eine Aufgabe zu starten
- **Schmerzpunkt:** „In neuen Systemen finde ich nichts, weil ich nicht weiß, wonach ich suchen soll."
- **Erfolgskriterium:** Findet die Stammdatenpflege in unter 2 Minuten selbstständig; versteht
  Fehlermeldungen ohne Schulung; kann eine Liste filtern und exportieren.

### 3.2 Sekundäre Persona: „Die Implementierungsberaterin"

- **Rolle:** Beraterin eines Systemintegrators oder Softwarehauses
- **Profil:** Kennt Fachprozesse, arbeitet in Skriptsprachen, konfiguriert statt programmiert
- **Schmerzpunkt:** „Jedes neue Kundenprojekt bedeutet ein neues Framework, neue Schulung, neues Testen."
- **Erfolgskriterium:** Liefert eine neue Branche in ≤ 3 Wochen aus einer Vorlage; nutzt das
  SDK statt einer Eigenentwicklung.

### 3.3 Tertiäre Persona: „Der IT-Leiter"

- **Rolle:** Verantwortet Stabilität, Datenschutz, Kosten
- **Schmerzpunkt:** „ERP-Sonderlösungen sind Blackboxen; ich kann sie nicht in ein SOC-2-Audit nehmen."
- **Erfolgskriterium:** Betrieb auf einer Standard-Plattform; Backup/Restore ohne Herstellerhilfe;
  vollständiges Audit-Log mit nachvollziehbaren Belegen.

### 3.4 Sekundärer Markt: Softwarehersteller / ISV

Entwickeln Branchenlösungen auf der Plattform, vertreiben unter eigener Marke (Partner-/OEM-Edition).

---

## 4. Produktumfang (Zusammenfassung)

Die vollständige Funktionsauflistung mit MoSCoW-Priorisierung steht in
`docs/GTM/FEATURE_MATRIX.md`. Hier die Struktur:

| Server | Client | Markt |
|---|---|---|
| A1 Architektur & Worker-Pools | B1 Navigation & Befehlsfeld | C1 Migration & Onboarding |
| A2 Benutzer, Rollen, Rechte | B2 Generischer Masken-Renderer | C2 Branchen-Templates |
| A3 Data Dictionary | B3 Standardfunktionen (F1/F4, Druck, Export) | C3 Lokalisierung & Compliance |
| A4 Skript-Laufzeit | B4 Grids / Listen | C4 Erweiterbarkeit & Ökosystem |
| A5 Screen-Engine | B5 Entwicklerwerkzeuge | C5 Mandanten-SaaS-Betrieb |
| A6 Transaktionen & Reports | B6 Technik & Plattform | C6 Betrieb & Support |
| A7 Datenhaltung & Verbuchung | | C7 Sicherheit & Zertifizierungsreife |
| A8 Hintergrund & Integration | | C8 UX & Onboarding |
| A9 Transport & Lifecycle | | |
| A10 Administration & Monitoring | | |
| A11 Fachmodule | | |
| A12 Entwicklerwerkzeuge als Transaktionen | | |

---

## 5. Architektur-Kurzfassung

```
┌─────────────────────────────────────────────────────────────────┐
│  CLIENT (Electron + React + TypeScript, Web + Desktop)          │
│  Masken-Renderer · Grid-Engine · Befehlsfeld · Entwicklerwerkzeuge│
└───────────────┬─────────────────────────────────────────────────┘
                │ WebSocket (JSON initially, Protobuf later) + REST/OData
┌───────────────▼─────────────────────────────────────────────────┐
│  SERVER                                                        │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌──────┐ │
│  │Dispatcher│ │ Dialog   │ │ Update   │ │ Batch    │ │Spool │ │
│  │ (Ingress)│ │ Worker   │ │Worker V1 │ │Worker    │ │Worker│ │
│  └────┬─────┘ └────┬─────┘ └────┬─────┘ └────┬─────┘ └──┬───┘ │
│       └────────────┴──────┬─────┴────────────┴──────────┘      │
│                            │                                    │
│  ┌─────────────────────────▼─────────────────────────────────┐  │
│  │ Platform-Kern: Session · Mandant · AuthZ · Dictionary     │  │
│  │ Screen-Engine · Transaktionsruntime · Skript-Interpreter  │  │
│  │ Verbuchung · Enqueue/Dequeue · Audit-Log                  │  │
│  └─────────────────────────┬─────────────────────────────────┘  │
│                            │                                    │
│  ┌────────────┐  ┌──────────┐  ┌────────────┐  ┌───────────┐  │
│  │PostgreSQL  │  │  Redis   │  │ Object Store│ │  Log/Metric│ │
│  │ (Daten,    │  │ (Cache,  │  │ (Dokumente, │ │ (OTel,     │  │
│  │  Sperren)  │  │  Locking)│  │  Spool-PDF) │ │ Prometheus)│  │
│  └────────────┘  └──────────┘  └────────────┘  └───────────┘  │
└─────────────────────────────────────────────────────────────────┘
```

Mandantentrennung wird auf Datenbankebene erzwungen (shared schema + row-level
security), nicht nur in der Anwendungslogik. Details: `docs/ARCHITECTURE.md`.

---

## 6. Skriptsprache: Umfang des Subset

Eine an klassische Transaktions-Skriptsprachen angelehnte, bewusst kleine Sprache.
Der Zuschnitt ist eine bewusste Abweichung vom Vorbildverhalten und in `docs/GAPS.md`
dokumentiert.

**Unterstützt:**
Typen (Zeichenketten, ganze Zahlen, Dezimalzahlen, Booleans, Zeitstempel, Tabellen),
interne Tabellen (Zeilenweise-, strukturierte-, sortierte Tabellen), Kontrollstrukturen
(`IF`/`ELSE`, `LOOP`, `WHILE`, `CASE`, `DO`, `CASE`), `FORM`-ähnliche Funktionsbausteine,
Klassen und Ausnahmen, `SELECT`-ähnliche Datenbankabfragen mit vorbereiteten Bindings,
Bildschirm-Feldzugriffe (PBO/PAI), Meldungsbehandlung, Sitzungsvariablen.

**Bewusst nicht unterstützt (MVP):**
rekursive Prozeduraufrufe über die Modulgrenze, dynamische Metadatenprogrammierung,
vollständige Objektorientierung mit Vererbung, Erweiterung des Compilers zur Laufzeit.

**Härtung:** CPU-, Speicher- und Zeitlimits pro Skript; kein Dateisystem- oder
Netzwerkzugriff ohne explizite Freigabe; der Interpreter läuft in einer Sandbox ohne
native Code-Ausführung.

---

## 7. MVP-Definition

> **MVP = ein Fachbereich, vollständig, mit echtem Nutzen.**

### 7.1 Fachlicher Scope (Abnahme des MVP)

Ein vollwertiger Prozess: **Stammdatenpflege — Beleg — Liste — Berechtigung**.

| # | Fähigkeit | MVP? | Abnahmekriterium |
|---|---|---|---|
| M1 | Anmeldung, Rollen, Rechteprüfung je Aktion | ✅ | Negativtest: gesperrte Aktion wird serverseitig verweigert, auch bei manipuliertem Client |
| M2 | Mandantentrennung | ✅ | Test: Mandant B sieht Daten von Mandant A nie — DB-seitig erzwungen |
| M3 | Masken-Engine (Felder, Table Control, Fehlerpflege) | ✅ | Maske mit Text-, Auswahl-, Datum-, Betrags-, Tabellenfeld; Eingabeprüfung blockiert ungültige Werte |
| M4 | Transaktionscode + Befehlsfeld + Navigationsverlauf | ✅ | Start über Code, Rücknavigation über Historie, Verlauf über 20 Schritte |
| M5 | Grid (ALV-ähnlich): Sortieren, Filtern, Summen, Export | ✅ | 1.000 Zeilen sortierbar und filterbar; Export als CSV/XLSX |
| M6 | Selektionsbild + Varianten | ✅ | Variante speichern, wieder laden, mandantweit nutzbar |
| M7 | Beleg anlegen/ändern mit Nummernkreis | ✅ | Fortlaufende Nummer ohne Lücke bei Abbruch mit Rollback |
| M8 | Audit-Log | ✅ | Jede Änderung mit Vor-/Nach-Wert, Benutzer, Zeitstempel, unveränderlich |
| M9 | Skriptbasierte Prozesslogik | ✅ | Skript ändert Feld, löst Meldung aus, verbucht Beleg |
| M10 | Verbuchung (LUW) | ✅ | Belegänderung ist atomar; Fehler führt zu vollständigem Rollback |
| M11 | Admin: Mandant, Benutzer, Rollen, Sperrliste | ✅ | Admin kann Benutzer sperren und Sperre aufheben; wirkt sofort |
| M12 | REST/OData-Schnittstelle | ✅ | Lesen und Ändern per API mit Token-Auth |
| M13 | OpenTelemetry + Healthcheck | ✅ | `/actuator/health` meldet DB und Redis; Metriken exportiert |
| M14 | Container-Deployment | ✅ | `docker compose -f server/docker-compose.yml up` → gesundes System in ≤ 5 Minuten |

### 7.2 Ausdrücklich außerhalb des MVP

Mehrere Fachmodule (Einkauf/Vertrieb/Lager/Finanz) — im MVP existiert **ein** Fachmodul
(Stammdaten + Beleg) vollständig. Branchen-Templates. EDI. Batch-Ketten. Transportwesen.
Mandanten-SaaS-Betrieb mit Abrechnung. Plugin-Marktplatz.

### 7.3 MVP-Akzeptanzkriterien (Release-Gate)

1. Alle Funktionstests grün; Abdeckung Server-Kern ≥ 80 %
2. Lasttest: 500 gleichzeitige Benutzer, p95 Dialogschritt < 300 ms
3. Keine offenen kritischen/hohen Schwachstellen in SAST/Dependency-/Container-Scan
4. SBOM für Server und Client erzeugt und archiviert
5. Mandantentrennungstests grün (Positiv- und Negativfälle)
6. Verbuchungstests grün (Fehlerfall: Rollback ohne Teilzustand)
7. WCAG 2.1 AA im Client geprüft
8. `docs/GAPS.md` enthält alle bekannten Abweichungen

---

## 8. Editionsmodell (Entwurf, Preise offen → `docs/GTM/PRICING.md`)

| Edition | Ziel | Kern |
|---|---|---|
| **Community** | Evaluation, kleine Teams, Entwickler | Basisplattform, 1 Mandant, Community-Support |
| **Professional** | Mittelstand im Regelbetrieb | Alle Fachmodule, Branchen-Templates, SLA-Support |
| **Enterprise** | Konzern, gehärteter Betrieb | HA/Cluster, SSO/SoD, Audit-Erweiterungen, Premium-Support |
| **Cloud** | Miete, monatlich kündbar | Vollständig betrieben, EU-Hosting, verbrauchs- oder nutzerbasiert |
| **Partner/OEM** | Softwarehersteller, ISV | White-Label, SDK, Marktplatz, Partner-Sandbox |

Die technische Durchsetzung der Lizenzierung (Lizenzserver, Edition-Merkmale,
Ablauf, Offline-Datei) ist Teil von C6 und wird in Phase 10 umgesetzt.

---

## 9. Erfolgsmetriken

| Metrik | Definition | Ziel (Release 1.0) |
|---|---|---|
| Time-to-first-Value | Erster Mandant mit produktivem Fachmodul | ≤ 4 Wochen |
| Aktivierungsrate | Mandanten mit aktiviertem Fachmodul / alle Mandanten | ≥ 60 % |
| Aktive Transaktionsnutzung | Nutzer mit ≥ 5 Transaktionen/Woche / aktive Nutzer | ≥ 70 % |
| Erfolgreiche Migration | Abgeschlossene Migrationen / gestartete Migrationsprojekte | ≥ 85 % |
| Erreichbarkeit Grid-Funktionen | Grid-Aufgaben (sortieren, filtern, exportieren) / 100 | ≥ 50 % |
| Churn (Monat) | Abgeschlossene Mandanten / aktive Mandanten | ≤ 1,5 % |
| NPS | quartalsweise | ≥ 40 |

Methodik und Erhebungswege: `docs/GTM/METRICS.md`.

---

## 10. Risiken auf Produktebene (Auszug)

| # | Risiko | Wirkung | Gegenmaßnahme |
|---|---|---|---|
| P1 | Zu breiter MVP → nichts fertig | Projektverzögerung | Ein Fachbereich vollständig statt alle halb; MoSCoW-gesteuert |
| P2 | Rechtliche Prüfung verzögert Markteinführung | Zeitverlust vor Release 1.0 | Frühe anwaltliche Prüfung ab Phase 0; Marketing-Aussagen bis dahin gesperrt |
| P3 | Vertraute Bedienung wird als Kopie gewertet | Abmahnung/Reputationsschaden | Eigenständige Begriffe, eigene Transaktionscode-Systematik, Clean-Room |
| P4 | Mandantentrennung unzureichend | Datenschutzverstoß, Bußgeld | DB-seitige Row-Level-Security + Negativtests als Release-Gate |
| P5 | Zwei Codebasen (Server/Client) driften auseinander | Wartungsaufwand | Gemeinsames Protokoll-Artefakt, generierte Typschemas, Vertrags-Tests |

---

## 11. Offene Punkte (Entscheidung Auftraggeber)

Siehe `docs/MASTERPLAN.md` §16 (E1–E5). Blockiert werden Phase 8 (E4), Phase 10/12
(E2, E3) und Phase 13 (E1).

---

## 12. Pflegehinweis

Dieses Dokument wird bei jeder fachlichen oder architektonischen Änderung
fortgeschrieben. Änderungen an der MVP-Definition erfordern eine Entscheidung im
`docs/DECISIONS.md`-Register.
