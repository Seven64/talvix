# Funktionskatalog (MoSCoW)

**Dokumentversion:** 0.3 · 2026-12-14 · Phase 0
**Abdeckung:** A1–A12 (Server), B1–B6 (Client), C1–C8 (Marktreife-Module)
**Zweck:** Verbindliche Priorisierung. **Must**-Funktionen definieren MVP und Release 1.0.

## Priorisierungsdefinition

| Priorität | Bedeutung | Regel |
|---|---|---|
| **M** — Must | Ohne diese Funktion ist das Produkt für die Zielgruppe nicht nutzbar | Muss im jeweiligen Release enthalten sein; kein Release ohne alle Musts des Releases |
| **S** — Should | Hoher Nutzen, starke Nachfrage, aber Produkt bleibt ohne nutzbar | Muss in 80 % der Releases enthalten sein |
| **C** — Could | Nice-to-have, Ausbaupotential | Optional, Planung nach Kapazität |
| **W** — Won't (dieses Release) | Bewusst nicht geplant | Wird nach Neu-Bewertung ggf. aufgenommen |

## Release-Zuordnung

| Release | Inhalt | Must-Grenze |
|---|---|---|
| **MVP** (Phase 3) | Fundament + ein Fachmodul vollständig | Alle M in A1–A7, B1–B3, die für Stammdaten/Beleg/Liste nötig sind |
| **1.0** (Phase 13) | Vollständiges Fundament + alle Kern-Fachmodule | Alle M in A1–A12, B1–B6, C1–C8 |

> Ein Element kann in einer früheren Release **S** und in einer späteren **M** sein.
> Die Spalte „MVP / 1.0" weist das jeweils aus.

---

## A) SERVER

### A1 — Architektur

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A1.1 | Dispatcher (Ingress, Lastverteilung, Auth-Gate) | M | ✅ | ✅ | 2 | |
| A1.2 | Worker-Pool Dialog | M | ✅ | ✅ | 2 | |
| A1.3 | Worker-Pool Update V1 | M | ✅ | ✅ | 5 | V1 = klassische synchrone Verbuchung |
| A1.4 | Worker-Pool Update V2 (asynchron, parallelisierbar) | S | — | ✅ | 5 | |
| A1.5 | Worker-Pool Batch | S | — | ✅ | 5 | |
| A1.6 | Worker-Pool Spool | C | — | ✅ | 5 | |
| A1.7 | Worker-Pool Enqueue | M | ✅ | ✅ | 5 | |
| A1.8 | Worker-Pool Message | C | — | ✅ | 7 | |
| A1.9 | Worker-Pool Gateway (Protokoll-Terminierung) | M | ✅ | ✅ | 1 | |
| A1.10 | Roll-in/Roll-out (Worker-Starts/Stopps ohne Ausfall) | S | — | ✅ | 5 | |
| A1.11 | Mandantenfähigkeit | M | ✅ | ✅ | 2 | |
| A1.12 | Mandantenkopie (Duplizieren eines Mandanten mit Daten) | S | — | ✅ | 2 | |
| A1.13 | Mehrere Systeme (DEV/QAS/PRD) | S | — | ✅ | 6 | |
| A1.14 | Horizontale Skalierung | S | — | ✅ | 10 | |
| A1.15 | Hochverfügbarkeit | C | — | ✅ | 10 | Enterprise-Edition |

### A2 — Benutzer, Rollen, Rechte

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A2.1 | Benutzerstamm (Pflege, Sperre, Aktiv-/Deaktivierung) | M | ✅ | ✅ | 2 | |
| A2.2 | Rollenpflege | M | ✅ | ✅ | 2 | |
| A2.3 | Berechtigungsobjekte mit Aktivitäten (Objekttyp + Aktivität je Aktion) | M | ✅ | ✅ | 2 | Serverseitig erzwungener Check |
| A2.4 | Authority-Check-Äquivalent | M | ✅ | ✅ | 2 | Äquivalent endet beim serverseitigen Check |
| A2.5 | Berechtigungsanalyse (Wer darf was?) | C | — | ✅ | 5 | |
| A2.6 | Audit-Log | M | ✅ | ✅ | 2 | Unveränderlich, Hash-Kette |
| A2.7 | SSO OIDC | S | — | ✅ | 2 | |
| A2.8 | SSO SAML | S | — | ✅ | 2 | |
| A2.9 | MFA | S | — | ✅ | 2 | |
| A2.10 | Funktionstrennungs-Prüfung (SoD) | C | — | ✅ | 10 | Enterprise |
| A2.11 | Notfallbenutzer-Konzept ( Break-Glass) | S | — | ✅ | 10 | |

### A3 — Data Dictionary

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A3.1 | Domänen | M | ✅ | ✅ | 2 | |
| A3.2 | Datenelemente (Typ, Länge, Domain) | M | ✅ | ✅ | 2 | |
| A3.3 | Strukturen | C | — | ✅ | 2 | |
| A3.4 | Tabellen (DDL-Definition) | M | ✅ | ✅ | 2 | |
| A3.5 | Views | S | — | ✅ | 2 | |
| A3.6 | Suchhilfen (F4-Auswahl) | M | ✅ | ✅ | 2 | Mandantweit konfigurierbar |
| A3.7 | Sperrobjekte (technische + fachliche Sperren) | M | ✅ | ✅ | 2 | |
| A3.8 | Fremdschlüssel | S | — | ✅ | 2 | |
| A3.9 | Texttabellen (Codes + mehrsprachige Texte) | M | ✅ | ✅ | 2 | |
| A3.10 | Aktivierung mit DDL-Generierung | S | — | ✅ | 2 | |
| A3.11 | Pufferung (Buffering: Akkumulator + Transfer) | S | — | ✅ | 2 | |
| A3.12 | Mehrsprachigkeit | M | ✅ | ✅ | 2 | DE/EN |
| A3.13 | Änderungsprotokoll am Datenkatalog | S | — | ✅ | 6 | |

### A4 — Skript-/ABAP-Subset-Laufzeit

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A4.1 | Typensystem (Zeichenkette, int, dec, bool, Zeitstempel, Tabelle, Objekt) | M | ✅ | ✅ | 4 | |
| A4.2 | Interne Tabellen (strukturiert, sortiert, mit Schlüsselzugriff) | M | ✅ | ✅ | 4 | |
| A4.3 | Kontrollstrukturen (IF/ELSE, LOOP, WHILE, CASE, DO) | M | ✅ | ✅ | 4 | |
| A4.4 | Open-SQL-Äquivalent mit Prepared Statements | M | ✅ | ✅ | 4 | |
| A4.5 | FORM/Funktionsbausteine | M | ✅ | ✅ | 4 | |
| A4.6 | Klassen, Interfaces, Ausnahmen | S | — | ✅ | 4 | |
| A4.7 | Ereignisse (Trigger, Callbacks) | S | — | ✅ | 4 | |
| A4.8 | Syntaxprüfung (statisch, vor Ausführung) | M | ✅ | ✅ | 4 | |
| A4.9 | Kurzdump (Auszug beim Fehler) | M | ✅ | ✅ | 4 | |
| A4.10 | Debugger-Schnittstelle (Haltepunkte, Schritt, Stack) | S | — | ✅ | 6 | |
| A4.11 | Sandboxing: CPU-/Speicher-/Zeitlimit | M | ✅ | ✅ | 4 | |
| A4.12 | Sandboxing: kein FS-/Netzwerkzugriff ohne Freigabe | M | ✅ | ✅ | 4 | |

### A5 — Dynpro-Engine

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A5.1 | Screens (Masken) mit Feldern und Feldtypen | M | ✅ | ✅ | 3 | |
| A5.2 | Subscreens | S | — | ✅ | 3 | |
| A5.3 | Tabstrips | S | — | ✅ | 3 | |
| A5.4 | Table Controls | M | ✅ | ✅ | 3 | |
| A5.5 | PBO/PAI-Zyklus (Prozess-/Ereignislogik) | M | ✅ | ✅ | 3 | |
| A5.6 | CHAIN (Verkettung von Aktionen) | S | — | ✅ | 3 | |
| A5.7 | OK-Codes (Maskenaktionen) | M | ✅ | ✅ | 3 | |
| A5.8 | GUI-Status (Feldaktivierung, Sichtbarkeit) | M | ✅ | ✅ | 3 | |
| A5.9 | Meldungstypen (Info, Warnung, Fehler, Abbruch) | M | ✅ | ✅ | 3 | |
| A5.10 | Delta-Updates (nur geänderte Felder übertragen) | C | — | ✅ | 3 | |

### A6 — Transaktionen/Reports

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A6.1 | Transaktionsregistry | M | ✅ | ✅ | 3 | |
| A6.2 | Selektionsbilder (Auswahlmasken) | M | ✅ | ✅ | 3 | |
| A6.3 | Varianten | M | ✅ | ✅ | 3 | |
| A6.4 | Listen (Auswertungstabellen) | M | ✅ | ✅ | 3 | |
| A6.5 | Parameter-IDs | C | — | ✅ | 4 | |
| A6.6 | Call-Stack/Modi | S | — | ✅ | 3 | |
| A6.7 | Speicherbereiche (ABAP-Memory-Äquivalent, mandantweit) | S | — | ✅ | 3 | |

### A7 — Datenhaltung

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A7.1 | LUW (logische Arbeitseinheit) | M | ✅ | ✅ | 5 | |
| A7.2 | Verbuchung | M | ✅ | ✅ | 5 | |
| A7.3 | Enqueue/Dequeue | M | ✅ | ✅ | 5 | |
| A7.4 | Nummernkreise | M | ✅ | ✅ | 5 | Lückenlos (GoBD) |
| A7.5 | Änderungsbelege (Belegprotokoll) | M | ✅ | ✅ | 5 | |
| A7.6 | Langtexte | C | — | ✅ | 5 | |
| A7.7 | Archivierung (Datenarchiv) | C | — | ✅ | 5 | |
| A7.8 | Löschkonzept (fristbasiert, protokolliert) | M | ✅ | ✅ | 5 | DSGVO/GoBD-Konflikt gelöst |

### A8 — Hintergrund/Integration

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A8.1 | Batch-Jobs | S | — | ✅ | 5 | |
| A8.2 | Batch-Ketten | S | — | ✅ | 5 | |
| A8.3 | Spool/PDF | S | — | ✅ | 5 | |
| A8.4 | Application Log | M | ✅ | ✅ | 5 | |
| A8.5 | Workflow | C | — | ✅ | 8 | |
| A8.6 | Mail | S | — | ✅ | 5 | |
| A8.7 | RFC-ähnliche Aufrufe (sync) | S | — | ✅ | 7 | |
| A8.8 | RFC-ähnliche Aufrufe (async/transaktional/gequeued) | S | — | ✅ | 7 | |
| A8.9 | REST/OData | M | ✅ | ✅ | 1 | |
| A8.10 | IDoc-ähnliche Nachrichten | S | — | ✅ | 7 | |
| A8.11 | Webhooks | C | — | ✅ | 7 | |
| A8.12 | EDI-Basis (EDIFACT) | C | — | ✅ | 8 | |
| A8.13 | XRechnung / ZUGFeRD | S | — | ✅ | 8 | DE-Kompliance |

### A9 — Transport & Lifecycle

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A9.1 | Transportaufträge (Erzeugung, Sammlung) | S | — | ✅ | 6 | |
| A9.2 | Freigabe/Import (Zielsystem) | S | — | ✅ | 6 | |
| A9.3 | Objekt- und Systemsperren | S | — | ✅ | 6 | |
| A9.4 | Customizing/Workbench-Trennung | S | — | ✅ | 6 | |
| A9.5 | Mehrsystem-Landschaft | S | — | ✅ | 6 | |
| A9.6 | Rollback | S | — | ✅ | 6 | |

### A10 — Administration/Monitoring

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A10.1 | Prozessübersicht (Worker, Sitzungen) | S | — | ✅ | 7 | |
| A10.2 | Sperrliste (Sperren auflösen) | M | ✅ | ✅ | 2 | |
| A10.3 | Verbucher-Übersicht | S | — | ✅ | 7 | |
| A10.4 | Dumps (Bereinigung, Export) | C | — | ✅ | 7 | |
| A10.5 | Systemlog | M | ✅ | ✅ | 5 | |
| A10.6 | Profilparameter | S | — | ✅ | 7 | |
| A10.7 | Healthchecks | M | ✅ | ✅ | 1 | |
| A10.8 | Metriken | M | ✅ | ✅ | 1 | Prometheus |
| A10.9 | Alerting | S | — | ✅ | 7 | |
| A10.10 | Backup/Restore | M | ✅ | ✅ | 7 | Mandantenspezifisch |

### A11 — Fachmodule

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A11.1 | Stammdaten Material | M | ✅ | ✅ | 8 | |
| A11.2 | Stammdaten Debitor | M | ✅ | ✅ | 8 | |
| A11.3 | Stammdaten Kreditor | M | ✅ | ✅ | 8 | |
| A11.4 | Sachkonto / Kontenplan | M | ✅ | ✅ | 8 | |
| A11.5 | Kostenstelle | S | — | ✅ | 8 | |
| A11.6 | Einkauf | S | — | ✅ | 8 | Beleg, Bestellung, Wareneingang |
| A11.7 | Vertrieb | S | — | ✅ | 8 | Auftrag, Rechnung, Versand |
| A11.8 | Lager | S | — | ✅ | 8 | Bestand, Buchung, Inventur |
| A11.9 | Finanzbuchhaltung mit Belegprinzip | S | — | ✅ | 8 | Buchung, Beleg, Abschluss |
| A11.10 | Anlagenbuchhaltung (Basis) | C | — | ✅ | 8 | |
| A11.11 | Controlling (Basis) | C | — | ✅ | 8 | |
| A11.12 | Personal (Basis) | C | — | ✅ | 8 | Stammdaten, Abwesenheit — **kein Lohn** |

### A12 — Entwicklerwerkzeuge als Transaktionen

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| A12.1 | Dictionary-Browser (Transaktion) | S | — | ✅ | 6 | |
| A12.2 | Tabellenbrowser | S | — | ✅ | 6 | |
| A12.3 | Funktionsbaustein-/Folgeroutinen-Editor (Server) | S | — | ✅ | 6 | |
| A12.4 | Editor (Client) mit Highlighting/Completion | S | — | ✅ | 6 | |
| A12.5 | Object Navigator | S | — | ✅ | 6 | |
| A12.6 | Transaktionspflege | S | — | ✅ | 6 | |
| A12.7 | Tabellenpflege | C | — | ✅ | 6 | |
| A12.8 | User-/Rollenpflege (Transaktion) | M | ✅ | ✅ | 6 | |

---

## B) CLIENT

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| **B1 — Navigation** ||||||
| B1.1 | Befehlsfeld (`/n /o /i /h /nex`) | M | ✅ | ✅ | 3 | |
| B1.2 | Verlaufshistorie | M | ✅ | ✅ | 3 | |
| B1.3 | Rollenmenü | S | — | ✅ | 3 | |
| B1.4 | Favoriten | S | — | ✅ | 3 | |
| B1.5 | Multi-Modus (6 Modi) | S | — | ✅ | 3 | Hinzufügen/Bearbeiten/Anzeigen/Bearbeiten+Löschen/Kopieren/Abbrechen |
| B1.6 | Statusleiste | M | ✅ | ✅ | 3 | |
| B1.7 | Mehrsystem-Anmeldung | S | — | ✅ | 6 | |
| **B2 — Generischer Masken-Renderer** ||||||
| B2.1 | Alle Feldtypen (Text, Zahl, Betrag, Datum, Uhrzeit, Auswahl, radio, Toggle, Textfeld) | M | ✅ | ✅ | 3 | |
| B2.2 | Table Controls | M | ✅ | ✅ | 3 | |
| B2.3 | Tabstrips | S | — | ✅ | 3 | |
| B2.4 | Trees | S | — | ✅ | 3 | |
| B2.5 | Eingabeprüfung (clientseitig, spiegelbildlich zum Server) | M | ✅ | ✅ | 3 | |
| B2.6 | Cursorsteuerung, Tabulator-Reihenfolge | M | ✅ | ✅ | 3 | |
| B2.7 | Vollständige Tastaturbedienung (F1–F12, Pos1/Ende, Bild ↑↓) | M | ✅ | ✅ | 3 | |
| **B3 — Standardfunktionen** ||||||
| B3.1 | F1 (Hilfe), F4 (Suchhilfe) | M | ✅ | ✅ | 3 | |
| B3.2 | Mehrfachselektion | M | ✅ | ✅ | 3 | |
| B3.3 | Drucken | S | — | ✅ | 3 | |
| B3.4 | Upload/Download | S | — | ✅ | 3 | |
| B3.5 | Zwischenablage | S | — | ✅ | 3 | |
| B3.6 | Themes (Light/Dark/Hochkontrast) | M | ✅ | ✅ | 3 | WCAG-relevant |
| B3.7 | Schriftgrößen (Skalierung) | M | ✅ | ✅ | 3 | WCAG 1.4.4 |
| B3.8 | Benutzervorgaben (Mandant/User gespeichert) | S | — | ✅ | 3 | |
| **B4 — Grids/Controls** ||||||
| B4.1 | Sortierung | M | ✅ | ✅ | 3 | |
| B4.2 | Filter | M | ✅ | ✅ | 3 | |
| B4.3 | Summen | S | — | ✅ | 3 | |
| B4.4 | Layouts (Spalten ein-/ausblenden, Reihenfolge) | S | — | ✅ | 3 | |
| B4.5 | Zellbearbeitung | S | — | ✅ | 3 | |
| B4.6 | Hotspots | C | — | ✅ | 3 | |
| B4.7 | Export (XLSX/PDF/CSV) | M | ✅ | ✅ | 3 | |
| B4.8 | Baum-Auswertungstabelle | C | — | ✅ | 4 | |
| B4.9 | Editor-/HTML-Control | C | — | ✅ | 4 | |
| B4.10 | Splitter | S | — | ✅ | 3 | |
| **B5 — Entwicklerwerkzeuge** ||||||
| B5.1 | Editor mit Highlighting/Completion/Pretty Printer | S | — | ✅ | 6 | |
| B5.2 | Object Navigator | S | — | ✅ | 6 | |
| B5.3 | Dictionary-/Screen-/Menü-Painter (grafisch) | C | — | ✅ | 6 | |
| B5.4 | Debugger-UI | S | — | ✅ | 6 | |
| **B6 — Technik & Plattform** ||||||
| B6.1 | TLS | M | ✅ | ✅ | 1 | |
| B6.2 | Wiederverbindung (Reconnect, Wiederaufnahme der Maske) | M | ✅ | ✅ | 3 | |
| B6.3 | Offline-Toleranz (Lese-Cache, Klartext bei Verbindungsverlust) | C | — | ✅ | 3 | |
| B6.4 | i18n (DE/EN, erweiterbar) | M | ✅ | ✅ | 3 | |
| B6.5 | Barrierefreiheit (WCAG 2.1 AA) | M | ✅ | ✅ | 11 | |
| B6.6 | Skripting-API für Automatisierung/Tests | S | — | ✅ | 11 | |
| B6.7 | Auto-Update | C | — | ✅ | 10 | Signiert |
| B6.8 | Telemetrie (opt-in, DSGVO-konform) | S | — | ✅ | 10 | Default aus |

---

## C) MARKTREIFE-MODULE

| ID | Funktion | Prio | MVP | 1.0 | Phase | Anmerkung |
|---|---|---|---|---|---|---|
| **C1 — Migration & Onboarding** ||||||
| C1.1 | Import-Assistent (CSV/XLSX/XML/IDoc-ähnlich) | S | — | ✅ | 9 | |
| C1.2 | Mapping-Designer (Quell-→Zielfeld, Transformationsregeln) | S | — | ✅ | 9 | |
| C1.3 | Validierungs-/Probelauf mit Fehlerprotokoll | S | — | ✅ | 9 | |
| C1.4 | Migrationsleitfaden je Fachbereich | C | — | ✅ | 9 | |
| C1.5 | Datenqualitäts-Dashboard | C | — | ✅ | 9 | |
| C1.6 | Initial-Setup-Wizard (Firmenstruktur, Kontenplan, Nummernkreise) | S | — | ✅ | 9 | |
| **C2 — Branchen-Templates** ||||||
| C2.1 | Template Handel | S | — | ✅ | 8 | |
| C2.2 | Template Fertigung | S | — | ✅ | 8 | |
| C2.3 | Template Dienstleistung | S | — | ✅ | 8 | |
| C2.4 | Kontenrahmen SKR03 | S | — | ✅ | 8 | |
| C2.5 | Kontenrahmen SKR04 | S | — | ✅ | 8 | |
| C2.6 | Standardrollen je Template | S | — | ✅ | 8 | |
| **C3 — Lokalisierung/Compliance** ||||||
| C3.1 | DE-Umsatzsteuer-Voranmeldung | S | — | ✅ | 8 | |
| C3.2 | DE-E-Rechnung (XRechnung/ZUGFeRD) | S | — | ✅ | 8 | |
| C3.3 | DATEV-Export | S | — | ✅ | 8 | |
| C3.4 | GoBD-Archiv | S | — | ✅ | 8 | |
| C3.5 | Länder-Plugin-Schnittstelle | C | — | ✅ | 8 | |
| **C4 — Erweiterbarkeit/Ökosystem** ||||||
| C4.1 | Öffentliches SDK | S | — | ✅ | 6 | |
| C4.2 | Plugin-/Extension-Framework | S | — | ✅ | 6 | |
| C4.3 | Signierung und Versionierung von Plugins | S | — | ✅ | 6 | |
| C4.4 | Marktplatz-Spezifikation | C | — | ✅ | 6 | |
| C4.5 | Partner-Sandbox | C | — | ✅ | 6 | |
| C4.6 | Entwicklerportal (Tutorials, API-Referenz) | S | — | ✅ | 12 | |
| C4.7 | OpenAPI-Referenz | M | ✅ | ✅ | 1 | |
| C4.8 | Beispiel-Erweiterungen | S | — | ✅ | 12 | |
| **C5 — Mandanten-SaaS-Betrieb** ||||||
| C5.1 | Multi-Tenant-Isolation (Härtetest) | S | — | ✅ | 10 | |
| C5.2 | Provisionierung per API | S | — | ✅ | 10 | |
| C5.3 | Self-Service-Portal | C | — | ✅ | 10 | |
| C5.4 | Nutzungsmessung (Metering) | C | — | ✅ | 10 | |
| C5.5 | Abrechnungsschnittstelle | C | — | ✅ | 10 | |
| C5.6 | Backup je Mandant | M | ✅ | ✅ | 7 | |
| C5.7 | Datenexport/Exit-Strategie | S | — | ✅ | 10 | Portabilität |
| C5.8 | Daten-Residenz EU | M | ✅ | ✅ | 10 | |
| **C6 — Betrieb & Support** ||||||
| C6.1 | Admin-Konsole | S | — | ✅ | 7 | |
| C6.2 | Lizenzserver (Editionen, Benutzerzahl, Zeiträume) | S | — | ✅ | 10 | |
| C6.3 | Offline-Lizenzdatei | C | — | ✅ | 10 | |
| C6.4 | Update-/Patch-Mechanismus mit Rollback | S | — | ✅ | 10 | |
| C6.5 | Diagnosepaket-Export | S | — | ✅ | 10 | |
| C6.6 | Runbooks | S | — | ✅ | 12 | |
| C6.7 | SLA-Metriken | C | — | ✅ | 12 | |
| C6.8 | In-App-Support-Ticket | C | — | ✅ | 12 | |
| **C7 — Sicherheit & Zertifizierungsreife** ||||||
| C7.1 | Threat Model (STRIDE) | S | — | ✅ | 11 | |
| C7.2 | Pentest-Vorbereitung | S | — | ✅ | 11 | |
| C7.3 | Secrets-Management | M | ✅ | ✅ | 11 | Keine Secrets im Image |
| C7.4 | Härtungsleitfaden | S | — | ✅ | 11 | |
| C7.5 | Schwachstellen-Disclosure-Prozess (Security Policy) | S | — | ✅ | 11 | |
| C7.6 | ISO 27001-Kontrollmapping | C | — | ✅ | 11 | |
| C7.7 | SOC-2-Kontrollmapping | C | — | ✅ | 11 | |
| **C8 — UX & Onboarding** ||||||
| C8.1 | Geführte Touren | S | — | ✅ | 9 | |
| C8.2 | Kontextsensitive Hilfe | S | — | ✅ | 9 | |
| C8.3 | Demo-Daten-Generator | M | ✅ | ✅ | 9 | |
| C8.4 | „Vertraute Kürzel → neue Funktion" | **W** | — | — | — | **Gesperrt bis anwaltliche Freigabe** |

---

## D) Zusammenfassung

| Bereich | Must | Should | Could | Won't | Summe |
|---|---|---|---|---|---|
| A1–A12 (Server) | 55 | 52 | 18 | 0 | 125 |
| B1–B6 (Client) | 19 | 19 | 6 | 0 | 44 |
| C1–C8 (Marktreife) | 5 | 33 | 13 | 1 | 52 |
| **Gesamt** | **79** | **104** | **37** | **1** | **221** |

> Die Zählung ist reproduzierbar: `docs/GTM/count-features.sh` liest diese Tabelle und
> bricht bei Abweichung zwischen Abschnitts- und Gesamtsumme mit Fehler ab.

### D.1 MVP-Schnitt (nur Must + Phase-3-relevante Should)

Die 14 MVP-Abnahmekriterien aus `docs/PRODUCT.md` §7.1 sind die verbindliche
MVP-Schnittmenge. Alle dort genannten Fähigkeiten sind Must über die Phasen 2–5.

### D.2 Bewusste Auslassungen (jeweils mit Begründung)

| Ausgelassen | Begründung | Wiedereinführung |
|---|---|---|
| C8.4 „Vertraute Kürzel" | Rechtlich nicht freigegeben (R-04) | Nach anwaltlicher Prüfung, ggf. nur als Migrationshilfe |
| A11.12 Personal ohne Lohn | Lohn ist zertifizierungspflichtig und regulatorisch aufwendig; als Schnittstelle statt Modul | Phase 8+/später |
| A2.10 SoD, A1.15 HA | Enterprise-Bedarf, kein Mittelstands-MVP-Bedarf | Phase 10 |
| A8.x EDI außer XRechnung/ZUGFeRD | Breitere EDI-Unterstützung erst mit konkretem Partnerbedarf | Phase 8 |
| B6.3 Offline-Toleranz | ERP-Anwendungen arbeiten i. d. R. onlineverbunden; Investition in Phase 3/Kern-Betrieb | Phase 11 |

---

## E. Änderungshistorie

| Version | Datum | Änderung | Autor |
|---|---|---|---|
| 0.3 | 2026-12-14 | Initiale Erstellung, vollständige Abdeckung A1–A12, B1–B6, C1–C8 | Entwicklungsteam |
