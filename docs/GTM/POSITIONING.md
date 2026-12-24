# Positionierung und Zielgruppen

**Dokumentversion:** 0.3 · 2026-12-14 · Phase 0
**Klassifikation:** INTERN — Freigabe von Kernbotschaften und USP erst nach Prüfung
durch Fachanwalt für IT-/Markenrecht
**Bezug:** `docs/GTM/MARKET_ANALYSIS.md`, `docs/PRODUCT.md`

---

## 1. Positionierungssatz

> **Für mittelständische Unternehmen, die ein transaktionsorientiertes ERP brauchen, aber
> weder ein mehrjähriges Einführungsprojekt noch ein spezialisiertes ERP-Betriebsteam
> finanzieren wollen, ist TALVIX die ERP-Plattform, die die vertraute Masken- und
> Aktionscode-Bedienung mit einer offenen, container-basierten Technologie verbindet —
> und die Altsysteme über einen First-Class-Migrationspfad migriert statt sie zu
> umgehen.**

### 1.1 Kernaussagen ( Messaging-Hierarchie)

| # | Botschaft | Zielgruppe | Belegpflicht |
|---|---|---|---|
| M1 | „**Vertraut bedienen, neu betreiben.**" | Anwender + IT-Leiter | Designentscheidung, kein Rechtsrisiko |
| M2 | „**Migration ist ein Produkt, kein Projekt.**" | IT-Leiter + Controller | Feature-Existenz |
| M3 | „**Offene Plattform, kein Vendor-Lock-in.**" | IT-Leiter + ISV | SDK + dokumentierte Schnittstellen |
| M4 | „**Compliance ist eingebaut, nicht nachgerüstet.**" | Controller + Prüfer | Merkmalsliste, **nicht** „konform" |
| M5 | „**Ein Branchen-Template statt einer Individualentwicklung.**" | IT-Leiter + Berater | Template-Umfang |
| M6 | „**Transparente Kosten und selbst betreibbarer Betrieb.**" | IT-Leiter + GF | Kostenmodell in `docs/GTM/PRICING.md`, Deployment-Architektur |
| M7 | „**Risikoreduktion durch Vorlagen und dokumentierte Migration.**" | Geschäftsführung | Branchen-Templates, Migrationsprotokoll mit Fehlerbericht |

### 1.2 Nicht zu verwendende Botschaften

Siehe `docs/GTM/MARKET_ANALYSIS.md` §7 — insbesondere keine Wettbewerber-Nennungen,
keine Zeitversprechen ohne Referenz, keine Konformitätserklärungen.

---

## 2. Personas im Detail

### 2.1 Primär: Fachbereichsleitung im Mittelstand

| Aspekt | Beschreibung |
|---|---|
| **Firma** | 80–600 Mitarbeitende; Produktion, Handel oder Dienstleistung; eine bestehende ERP-Einführung (oder ein gescheiterter Einführungsversuch) |
| **Rolle** | Leitung Einkauf, Produktion, Vertrieb oder Buchhaltung |
| **Technologie-Affinität** | Gering; beherrscht aber ERP-Konzepte |
| **Was sie auslöst** | „Ich muss den Lieferantenstatus sehen."; „Wo finde ich den offenen Auftrag?"; „Warum wurde mein Beleg nicht gespeichert?" |
| **Erfolg** | Findet die Funktion ohne Schulung; versteht die Meldung; erledigt die Aufgabe in der erwarteten Zeit |
| **Ärger** | Such-Menüs, Icons ohne Text, Dashboard ohne Aktion, Tooltips als einzige Hilfe |
| **Kernbotschaft** | M1 |
| **Belegpflichtige Fähigkeit** | Masken-Renderer, Aktionscode, Auswertungstabelle, Meldungslogik |

### 2.2 Primär: IT-Leitung / Systemadministration

| Aspekt | Beschreibung |
|---|---|
| **Firma** | 50–2.000 Mitarbeitende; 1–5 IT-Mitarbeitende; selten dedizierte ERP-Administratoren |
| **Rolle** | Verantwortet Betrieb, Backup, Security, Kosten, Integrationen |
| **Was sie auslöst** | „Wie sichere ich das System?"; „Was kostet der Betrieb?"; „Wie komme ich an die Daten, wenn der Anbieter wechselt?" |
| **Erfolg** | Kein Hersteller-Notfallpult nötig; Backup/Restore selbst durchführbar; Datenexport jederzeit möglich |
| **Ärger** | Undurchsichtige Lizenzkosten, proprietäre Administrationskonsolen, Hersteller-Zwang für jede Wartung |
| **Kernbotschaft** | M1, M3, M6 (Transparenz) |
| **Belegpflichtige Fähigkeit** | Container-Deployment, Admin-Konsole, Backup/Restore, Export, Metriken |

### 2.3 Sekundär: Implementierungsberatung (Partner)

| Aspekt | Beschreibung |
|---|---|
| **Firma** | Systemintegrator, ERP-Beratung, Softwarehaus (5–100 Mitarbeitende) |
| **Rolle** | Konfiguriert Branchenlösungen, schult Kunden, verantwortet die Einführung |
| **Was sie auslöst** | „Kann ich diese Branche in drei Wochen liefern?"; „Bleibt mein Code auch beim nächsten Release lauffähig?" |
| **Erfolg** | Template + SDK + stabile Schnittstellen; klare Versions- und Kompatibilitätszusage |
| **Ärger** | Jeder Kunde ein Eigenbau; Breaking Changes ohne Vorlauf |
| **Kernbotschaft** | M5, M3 |
| **Belegpflichtige Fähigkeit** | SDK, Plugin-Framework, Marktplatz-Spezifikation, Transportwesen |

### 2.4 Sekundär: Kaufentscheider / Geschäftsführung

| Aspekt | Beschreibung |
|---|---|
| **Rolle** | Verantwortet Budget und Investitionsentscheidung |
| **Was sie auslöst** | „Wann ist das Projekt fertig?"; „Was kostet uns das über die Laufzeit?"; „Wie schnell können wir den Betrieb aufsetzen?" |
| **Erfolg** | Belastbare Zeitschätzung, transparente Kosten, funktionierender Produktivstart am Tag 1 des Plans |
| **Ärger** | Offene Projekte; Beratungsstunden ohne Ergebnis |
| **Kernbotschaft** | M2, M5, M7 (Risikoreduktion durch Templates und Migration) |
| **Belegpflichtige Fähigkeit** | Branchen-Templates, Migrations-Assistent, belegbare Aufwandsschätzung |

### 2.5 Sekundär: ISV / Softwarehersteller (Partner-Edition)

Entwickeln Branchen-Erweiterungen, verkaufen unter eigener Marke. Erwartung:
White-Label, SDK, Signierung, Marktplatz, faire Entgeltordnung.

---

## 3. Unique Selling Points (differenzierend und belegbar)

| # | USP | Warum differenzierend | Beleg / Nachweis |
|---|---|---|---|
| U1 | **Transaktionsparadigmen als Produktkern, nicht als Skin** | Die meisten modernen Web-ERPs bieten Masken nur als Notlösung; wir bauen Masken-Engine, Aktionscodes, Auswertungstabellen und Meldungslogik als tragende Architektur | Architektur (Phase 3), Feature-Matrix |
| U2 | **Migrationswerkzeug ist Funktionsumfang, kein Dienstleistungsanteil** | Der teuerste Block im ERP-Einführungsprojekt ist die Datenhistorie; ein integriertes Werkzeug adressiert Kosten, die Wettbewerber als Projekt verkaufen | Feature C1, Fallstudie (Phase 9/12) |
| U3 | **Selbst hostbar ohne Hersteller-Zwang** | Container + offene Schnittstellen + Datenexport halten Wechselkosten niedrig | Deployment-Architektur, Export-Interface |
| U4 | **Compliance-by-Design statt Compliance-Paket** | Unveränderbarkeitsnachweis, Audit-Kette und Löschfristen sind Architekturmerkmale, nicht Nachrüstung | Audit-Log-Implementierung, Architektur |
| U5 | **Ein durchgängiges Skriptmodell statt Inselskripte** | Prozesslogik, Maskenfluss und Berichte in einer Sprache | Interpreter-Spezifikation (Phase 4) |
| U6 | **Ein Produkt für Desktop und Web aus einer Codebasis** | Kein Second-System für Kunden ohne Desktop | Monorepo-Struktur, Client-Build |

### 3.1 Ehrliche Schwächen (was wir nicht besser können)

| # | Schwäche | Umgang |
|---|---|---|
| W1 | **Keine Branchentiefe** wie etablierte Anbieter | Offen kommunizieren; über Templates und Partner-Netzwerk adressieren; Partnersegmente als Wachstumschancen |
| W2 | **Keine verhüllte Implementierung** — Inbetriebnahme erfordert trotzdem Fachwissen | transparente Angebote (Aufwandsbandbreiten, nicht Fixpreise) |
| W3 | **Geringe Markenbekanntheit und keine Referenzhistorie** | Pilotprogramm als Referenzaufbau; keine Referenzbehauptungen ohne Beleg |
| W4 | **Kein Personalabrechnung (Lohn)** von Haus aus | Integration mit etablierten Lösungen statt Nachbau (Schnittstelle, nicht Modul) |
| W5 | **Ökosystem noch jung** | Öffentliche SDK-Versionierung, Partnerprogramm, Marktplatz-Spezifikation |

---

## 4. Positionierungsmatrix

```
                    Geringe Einführungs- & Betriebskosten
                                   ▲
                                   │
            W4 (Self-Serve-SaaS)  │        W1 (Etablierte Suites)
            W3 (Moderne Web-ERP)  │        W2 (Open-Source-ERP)
                                   │        ● unser Zielgebiet:
                                   │          transaktionsorientiert
                                   │          + geringe Betriebskosten
              ────────────────────┼──────────────────────────▶
               Geringe             │            Hohe
               Bedienvertrautheit   │            Bedienvertrautheit
               (moderne            │            (transaktionsorientiert)
                Paradigmen)         │
                                   ▼
                    Hohe Einführungs- & Betriebskosten
```

**Lesart:** Wir besetzen die Lücke „transaktionsorientierte Bedienung **und** geringe
Einführungs-/Betriebskosten". Das ist anspruchsvoll, aber nicht unmöglich — die
Einführungsaufwandsreduktion kommt aus Vorlagen, Migrationstools und Standardisierung,
nicht aus reduzierter fachlicher Tiefe.

---

## 5. Botschaft je Kanal

| Kanal | Kernbotschaft | Beweis |
|---|---|---|
| Landingpage | „Vertraut bedienen. In Wochen produktiv." | Demo-Umgebung, 15-Min-Skript |
| Produktseite | „Migration und Branchen-Templates inklusive." | Feature-Matrix, Template-Katalog |
| Fachartikel | „Warum Migration der teuerste Block ist — und was dagegen hilft." | Migrations-Whitepaper (nur mit belegten Daten) |
| Vertrieb/Partner | „Ein Template, ein SDK, eine Lizenz." | Partnerportal, Preisblatt |
| Onboarding | „Ihre Daten sind migriert — hier ist Ihre erste Transaktion." | Onboarding-Wizard, Migrationsprotokoll |

---

## 6. Messaging-Leitplanken

1. **Sachlich statt enthusiastisch.** ERP-Entscheider reagieren auf Belegbarkeit.
2. **Keine Zeitversprechen ohne Beleg.** „Wochen statt Jahre" nur mit dokumentierter
   Methodik und Referenzdaten (gesperrt, siehe `docs/GTM/MARKET_ANALYSIS.md` §7).
3. **Keine Konformitätserklärungen.** „Unterstützt die Erfüllung von GoBD/DSGVO/XRechnung"
   statt „GoBD-konform".
4. **Keine Wettbewerber-Nennungen** ohne anwaltliche Freigabe.
5. **Migration ernst nehmen.** Wer den teuersten Block des Projekts adressiert, gewinnt
   Glaubwürdigkeit — das muss die Produktentwicklung widerspiegeln.
6. **Fachliche Tiefe eingestehen.** Lieber „Branchentiefe über Templates und Partner"
   als überdehnte Funktionsversprechen.

---

## 7. Validierung der Positionierung

| Hypothese | Test | Erfolgsmaßstab | Termin |
|---|---|---|---|
| Transaktionsparadigmen verkürzen die Einarbeitung | A/B: erfahrene Anwender lösen dieselbe Aufgabe in beiden Paradigmen | ≥ 30 % Zeitreduktion | Pilot Phase 12 |
| Migrationswerkzeug senkt die Projektdauer | Aufwandsvergleich je Stammdatenobjekt | ≥ 50 % Reduktion der Migrationsaufwands | Pilot Phase 9 |
| IT-Teams wollen selbst hosten | Angebotsgespräche | ≥ 40 % bevorzugen On-Prem/Managed gegenüber reinem SaaS | Phase 12 |
| Templates verkürzen die Branchen-Einführung | Template-Aufwand vs. Individualaufwand | ≥ 60 % Reduktion | Phase 8 |
| „Migration ist ein Produkt" ist ein starkes Versprechen | A/B Buyer-Testing der Botschaft | messbare Conversion-Differenz | Phase 12 |

---

## 8. Offene Punkte

- **Markenname**: Ungeklärt bis zur Prüfung; alle
  Botschaften sind mit „TALVIX" als Platzhalter formuliert und später auszutauschen.
- **Preisanker**: Die Preisniveaus werden in `docs/GTM/PRICING.md` mit einem eigenen
  Kostenmodell hergeleitet (nicht aus Wettbewerberpreisen).
- **Segmentpriorisierung**: Die Branchenreihenfolge (Handel/Fertigung/Dienstleistung)
  hängt an E4 (Pilotkunde) im `docs/MASTERPLAN.md`.
