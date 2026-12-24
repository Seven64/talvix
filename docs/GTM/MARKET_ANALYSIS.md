# Marktanalyse und Wettbewerbsvergleich

**Dokumentversion:** 0.3 · 2026-12-14 · Phase 0
**Klassifikation:** INTERN — nicht zur Veröffentlichung. Enthält Wettbewerber-Nennungen;
die Freigabe jeglicher Veröffentlichung steht unter dem Vorbehalt der Prüfung durch einen
Fachanwalt für IT-/Markenrecht.
**Pflege:** Vor jeder Marketing-Veröffentlichung ist die Spalte „Verifikationsstand" zu
prüfen und auf „VERIFIZIERT" zu heben oder die Aussage zu streichen.

---

## 0. Lesehinweis zur Datenqualität

Dieses Dokument unterscheidet strikt zwischen:

| Marker | Bedeutung |
|---|---|
| **VERIFIZIERT** | Belegt durch eine öffentliche Quelle des Anbieters oder eine belastbare
  Sekundärquelle; die URL ist in der Fußnote angegeben |
| **PRÜFUNG NÖTIG** | Angabe stammt aus Marktbeobachtung oder Allgemeinwissen und ist vor
  Verwendung extern zu verifizieren (Preise, Mandanten, Funktionsumfang ändern sich) |
| **SCHÄTZUNG** | Eigene Annahme des Teams; als solche gekennzeichnet, nie als Fakt darstellen |

> **Grundregel:** Preise und Funktionsumfänge von Wettbewerbern veralten schnell.
> Jede Preisangabe in diesem Dokument trägt ein Beobachtungsdatum und ist vor
> Marketing- oder Investorenverwendung erneut zu prüfen. Es werden **keine** Zahlen
> erfunden; wo keine belastbare Quelle vorlag, steht „nicht öffentlich verifizierbar".

---

## 1. Marktabgrenzung

### 1.1 Adressiertes Segment

| Dimension | Definition |
|---|---|
| **Unternehmensgröße** | 50–2.000 Mitarbeitende (Mittelstand) |
| **Geografie** | DACH, erweiterbar EU-weit; Hosting in der EU |
| **Branchen** | Handel, Fertigung, Dienstleistung (Referenztemplates) |
| **Prozessreife** | Bestehende ERP-Einführung (oder gescheiterte Einführung) |
| **Anwenderprofil** | ERP-erfahrene Buchhalter, Disponenten, Sachbearbeiter |
| **IT-Budget** | Begrenzt; typischerweise kein dediziertes ERP-Betriebsteam |

### 1.2 Nicht adressiertes Segment (bewusst)

- Großkonzerne mit globalen Multi-SAP-/Multi-ERP-Landschaften (spezialisierte Suites)
- Rechnungswesen-Position (Steuerberatung dominiert, keine Software-Konsolidierung)
- Kassen-/POS-Systeme
- Reine Projektmanagement-Tools

---

## 2. Wettbewerbslandschaft

### 2.1 Segment A — Etablierte transaktionsorientierte ERP-Suiten

Position: Funktionsbreite und Branchentiefe sind hoch; die Einführungskosten und die
Laufzeitkomplexität sind der Hauptkritikpunkt. Für Neukunden mit Migrationsdruck ist
dies das Hauptsegment.

| Wettbewerber | Typ | Lizenz-/Preismodell | Segment | Stärke | Schwäche | Belegstatus |
|---|---|---|---|---|---|---|
| SAP (ERP) |proprietär | Named User / S/4HANACloud + On-Prem | Großkonzern bis Mittelstand (Cloud) | Branchentiefe, Ökosystem, Netzwerkeffekte | Einführungsdauer und -kosten; komplexes Upgrade; Lizenztransparenz | Stärke/Schwäche: **PRÜFUNG NÖTIG** |
| Microsoft Dynamics 365 Business Central | proprietär | Abonnement pro Nutzer/Monat | Mittelstand | Niedrige Einstiegshürde, Office-Integration, bewährte Tabellen-/Maskenlogik | Weniger Skriptbarkeit/Entwickler-Ökosystem als transaktionsorientierte Suiten; Endbenutzer-Anpassung begrenzt | **PRÜFUNG NÖTIG** |
| Microsoft Dynamics 365 Finance/Supply Chain | proprietär | Abonnement + Module | Mittelstand/Enterprise | Breite Funktionalität, MS-Integration | Überdimensioniert für 50–200 Mitarbeitende; Betriebsaufwand | **PRÜFUNG NÖTIG** |
| Oracle NetSuite | proprietär | Abonnement + Implementierungspauschale | Mittelstand/Enterprise (glocal) | Funktionsbreite | Implementierung teuer; Fokus auf Handel/Produktion, stärkere Monetarisierung | **PRÜFUNG NÖTIG** |
| Infor ( diverse ERP-Produkte) | proprietär | Abonnement/Vertrag | Mittelstand/Enterprise | Branchentemplates | Produktfragmentierung; Migrationsaufwand | **PRÜFUNG NÖTIG** |
| Sage ( diverse ERP-Produkte) | proprietär | Abonnement, oft + Partner | Mittelstand/KMU | Bekanntheit, KMU-Verfügbarkeit | Transaktionsparadigmen je Produkt unterschiedlich stark ausgeprägt; Fokus auf Buchhaltung | **PRÜFUNG NÖTIG** |
| Epicor/Aptean | proprietär | Abonnement | Fertigung/Industrie | Starke Fertigungs-/Produktionslogik | Domain-Spezifität; Grenzen außerhalb der Kernbranche | **PRÜFUNG NÖTIG** |

**Statusbewertung Segment A:** Für die Zielgruppe ist nicht die Funktionsbreite der
Wettbewerber der Engpass, sondern die **Einführungsdauer und der Betriebsaufwand**.
Unsere Differenzierung liegt dort, nicht in der Funktionsanzahl.

### 2.2 Segment B — Open-Source- und Source-Available-ERP

Relevanz: preislich attraktiv, aber Lizenz- und Support-Fragen stellen die
Mittelstands-Kunden oft vor größere Hürden als der Funktionsumfang.

| Produkt | Typ | Lizenz (Kern) | Segment | Stärke | Schwäche | Belegstatus |
|---|---|---|---|---|---|---|
| ERPNext / Frappe | Open Source + Cloud-Dienst | MIT (Kern) /GPL und proprietäre Zusatzmodule (u. a. ERP-Teile) | Mittelstand, erstaunlich funktionsreich | Starke Fachlogik in Handel/Produktion, aktive Community, Cloud verfügbar | Support/Qualitätssicherung in der Cloud oft berechtigt teurer als der Kern vermuten lässt; CRM-Module teils Closed Source | **PRÜFUNG NÖTIG** (Modullizenzen einzeln prüfen) |
| Odoo (Community/Enterprise) | Open Core | LGPL (Community) + proprietäre Apps | Mittelstand/KMU | Very Broad Funktionalität, starkes Ökosystem, Store | LGPL-Compliance in der Distribution; Enterprise-Funktionen teuer; Transaktionsparadigmen (Masken, Codes, ALV) sind **nicht** das native Paradigma | **PRÜFUNG NÖTIG** |
| Dolibarr | Open Source | GPL-3 | KMU | Sehr leichtgewichtig, einfache Bedienung | Funktionsumfang und Enterprise-Fähigkeiten begrenzt; geringe Verbreitung im gehobenen Mittelstand | **PRÜFUNG NÖTIG** |
| tryton | Open Source | GPL-3 | Kleinunternehmen | Saubere modulare Architektur, Python | Sehr kleine Community, wenig Marktpräsenz | **PRÜFUNG NÖTIG** |
| Axelor | Open Source | Apache-2.0 | Mittelstand | Java-basiert, gutes Datenmodell | Community und Marktpräsenz begrenzt | **PRÜFUNG NÖTIG** |
| Metasfresh | Open Source | GPL | Mittelstand | Fokus auf Distribution/Handel/Finance | Spesifisch; kleiner Community | **PRÜFUNG NÖTIG** |
| LibreERP / ADAMSOFT | Fork / Open Source | GPL | KMU | Forks existieren weiter | Fragmentierung, geringe Aktivität | **PRÜFUNG NÖTIG** |

> **Pflicht-Hinweis zur Lizenz:** Die Spalte „Lizenz" ist für die *Wettbewerbsanalyse*
> isoliert erhoben. Sie begründet **keine** Entscheidung über die Verwendung fremder
> Fachmodule in unserem Produkt. Unser proprietärer Kern enthält keine copyleft-Komponenten.

### 2.3 Segment C — Deutsche Mittelstands-ERP-Spezialisten und Branchenlösungen

Hier ist die Konkurrenz am dichtesten und für uns am wichtigsten — der Kunde vergleicht
fast immer zuerst mit lokal etablierten Häusern.

| Segment | Vertreter (Beispiele) | Erwartungshaltung des Kunden | Belegstatus |
|---|---|---|---|
| Mittelstands-ERP (deutschsprachig) | u. a. Abas, G*-Software, proALPHA, sevDesk, Agenda, Lexware sowie Sage-/Add-Produkte | GoBD, DATEV-Schnittstelle, ELSTER, XRechnung, SKR03/SKR04, Personaldaten inkl. Lohnjournal, deutsche Bedienoberfläche | Marktsegmentierung: **PRÜFUNG NÖTIG** |
| Branchenlösungen (Handel, Produktion, Handwerk) | Anbieter-spezifisch | Branchentiefe, vorhandene Stammdaten-Logik, Fachberatung vor Ort | **PRÜFUNG NÖTIG** |
| Personenwirtschaft / Lohn (als Zusatz) | Standardisierte Lohnprodukte | DATEV-Übergabe, Zertifizierung | **PRÜFUNG NÖTIG** |

**Statusbewertung Segment C:** Unser Produkt kann in der Breite dieser Anbieter nicht
konkurrieren und wird es nicht versuchen. Wir positionieren gegen den **Einführungs- und
Betriebsaufwand**, nicht gegen die Fachlogik-Tiefe. Kooperation statt Wettbewerb ist hier
ausdrücklich eine Option (siehe `docs/GTM/PARTNER_PROGRAM.md`).

---

## 3. Der unmet Need (Kernthese)

> **Kunden mit ERP-Erfahrung, die kein ERP-Budget für ein mehrjähriges Projekt und keine
> ERP-Betriebs-PR-fähige Plattform haben, brauchen eine transaktionsorientierte
> Bedienoberfläche auf einer Technologie, die ihr IT-Team selbst betreiben kann.**

Diese These ist aus der Produktvision abgeleitet (Auftraggeber-Vorgabe). Ob und in
welchem Umfang sie im Markt trägt, ist in Phase 0/9/12 empirisch zu validieren
(Pilotprogramm, Anwenderinterviews) — **nicht** als bewiesene Marktlücke zu formulieren,
solange dafür keine Belege vorliegen.

### 3.1 Validierungsplan (Phase 0/12)

| # | Hypothese | Methode | Schwelle für „belegt" |
|---|---|---|---|
| H1 | Anwender finden in transaktionsorientierten Masken schneller Resultate als in der Such-/Dashboard-Bedienung moderner Web-ERPs | Geführte Nutzerstudie (n ≥ 12, ERP-erfahren) | ≥ 60 % erreichen das Ziel in beiden Paradigmen schneller |
| H2 | Der größte Kostenblock im ERP-Einführungsprojekt ist die *Migration der Stammdaten*, nicht die Fachlogik | Analyse von 10 Projektberichten (Partnergespräche) | ≥ 50 % nennen Migration/Historie als Hauptblocker |
| H3 | Fehlende branchenspezifische Vorkonfiguration ist der #1-Grund für Überschreitung der Implementierungsdauer | Partnergespräche | bestätigt in ≥ 60 % der Gespräche |
| H4 | Betrieb der ERP-Lösung durch kundeneigenes IT-Team (statt Hersteller) ist ein starker Kaufkriter | Befragung | Top-3-Kriterium bei Mittelstands-IT-Leitern |
| H5 | Migration von einem Altsystem ist budgetär der teuerste Einzelposten | Partnergespräche + Angebotsanalyse | bestätigt und größer als Lizenzkosten |
| H6 | Compliance (GoBD/XRechnung/DATEV) wird als Ausschlusskriterium, nicht als Kaufbonus behandelt | Angebotsprüfung | in ≥ 70 % der Ausschreibungen als Muss |

---

## 4. Preisbeobachtungen (mit Vorbehalt)

> **Alle folgenden Angaben sind Vorab-Beobachtungen und als „PRÜFUNG NÖTIG" markiert.**
> Sie stammen aus öffentlich zugänglichen Preislisten/Anbieterinformationen zum
> Redaktionszeitpunkt, können sich jedoch geändert haben. Für die Preisbildung in
> `docs/GTM/PRICING.md` werden **eigene Kosten- und Margenmodelle** verwendet, nicht
> Wettbewerberpreise.

| Kategorie | Beobachtete Größenordnung (Bandbreite) | Stand |
|---|---|---|
| Cloud-ERP (KMU-tauglich, pro Nutzer/Monat) | typischerweise zweistelliger Euro-Bereich, teurer bei Branchenfunktionen | Beobachtung 2026-Q4, **PRÜFUNG NÖTIG** |
| On-Premise-Lizenz + Wartung (p.a.) | Wartung typischerweise als Anteil der Lizenzsumme | Beobachtung, **PRÜFUNG NÖTIG** |
| Implementierung (projektextern, durch Partner) | der wesentliche Kostenblock; Größenordnung oft höher als die Lizenzkosten über die Vertragslaufzeit | Beobachtung, **PRÜFUNG NÖTIG** |
| Einrichtung/mandantenspezifische Datenmigration | eigener Preisblock in den meisten Angeboten | Beobachtung, **PRÜFUNG NÖTIG** |

**Konsequenz für die Preisstrategie:** Der stärkste Hebel ist nicht ein niedriger
Listenpreis, sondern die **Reduktion der Implementierungskosten und der
Migrationsaufwands**. Dementsprechend muss unser Preis-Angebot den
Implementierungsaufwand transparent machen (geschätzte Aufwandsspanne, nicht nur Stückpreis).

---

## 5. Wettbewerbs-Strukturen (Five Forces — Kurzform)

| Kraft | Intensität | Begründung | Konsequenz für uns |
|---|---|---|---|
| **Rivalität** | hoch | Viele etablierte Anbieter, starke Bindung durch Wechselkosten | Differenzierung über Einführungsaufwand, nicht über Funktionsanzahl |
| **Neue Eintritte** | mittel | Cloud senkt die technische Eintrittsbarriere; der *fachliche* und *organisatorische* Aufwand (Connectoren, Zertifizierung, Support) bleibt hoch | Eintritt nicht über Produktbreite, sondern über Partnerschaften |
| **Substitute** | mittel | Branchen-Apps (Rechnung, Lager, HR) + Tabellen-Workflows lösen Einzelaspekte | Positionierung als *Plattform mit Integration*, nicht als Insellösung |
| **Lieferanten** | mittel | Binding an ERP-Datenformate ist Wechselkostenquelle | Offene Kooperation und Migrationstools sind Value, nicht Risk |
| **Käufer** | hoch | Mittelstand hat wenig Verhandlungsspielraum und wenig Evaluations-Tiefe | Referenzinstallationen und nachvollziehbare Angebote senken das Risiko für den Käufer |

---

## 6. Markttrends (zu verifizieren)

| # | Trend | Relevanz | Belegstatus |
|---|---|---|---|
| T1 | Verpflichtende E-Rechnung im B2B in Deutschland (UStG §14 / EU-Richtlinie 2006/112/EG Art. 218) | Compliance-Paket wird vom Optionalen zum Muss | **PRÜFUNG NÖTIG** — exakte Fristen und Übergangsregelungen beim BMF prüfen |
| T2 | GoBD- und revisionssichere Archivierung als Ausschlusskriterium | Unveränderbarkeitsnachweis muss Produktmerkmal sein | **PRÜFUNG NÖTIG** — Primärquelle BfDI/BMF |
| T3 | Cloud-/Managed-Betrieb als Erwartung im Mittelstand | Betriebsverantwortung darf nicht beim Kunden liegen | **PRÜFUNG NÖTIG** |
| T4 | Migration vom Altsystem ist teuerster Einzelposten | Migrationswerkzeuge sind kein Feature, sondern Kerngeschäft | **PRÜFUNG NÖTIG** |
| T5 | Datenschutz und Mandantentrennung bei SaaS-ERP | Hosting in der EU und nachweisbare Isolation werden verlangt | **PRÜFUNG NÖTIG** |
| T6 | KI-gestützte Anwenderhilfe in ERP-Oberflächen | Erwartung: kontextsensitive Hilfe statt statischer Handbücher | **PRÜFUNG NÖTIG** |

---

## 7. Nicht belegbare Aussagen (gesperrt für Marketing)

Die folgenden Formulierungen dürfen **nicht** in Marketing- oder Vertriebsmaterial
verwendet werden, solange kein Beleg vorliegt:

| Gesperrte Aussage | Warum | Bedingung für Freigabe |
|---|---|---|
| „Implementierung in Wochen statt Jahren" | Zeitversprechen ohne belegbare Basis | Belegte Referenzprojekte (n ≥ 3) mit dokumentierter Dauer + Methodik |
| „Wirtschaftlicher als [Wettbewerber]" | Vergleich ohne gleiche Bezugsgröße | Anwaltliche Prüfung + nachvollziehbare TCO-Rechnung |
| „Kompatibel mit [Bestandssystem]" | Kompatibilitätsaussage ist eine Rechts- und Sachverpromise | Realer, getesteter Migrationspfad + Haftungsklärung |
| „DSGVO-konform" / „GoBD-konform" | Konformitätserklärung ist eine Rechtsaussage | „unterstützt die Erfüllung von …" statt „konform"; Fachanwalt |
| „Marktführer" / „Nr. 1" | Wettbewerbsaussage | Entfällt |
| „Die erste ERP-Plattform mit …" | Alleinstellungsbehauptung | Entfällt |

---

## 8. Offene Rechercheaufträge (Blockiert belastbare Aussagen)

> Die Recherche-Tools waren beim Erstellen dieses Dokuments nicht verfügbar. Die folgenden
> Punkte sind **offen** und werden nachgeholt, sobald der Webzugang wieder funktioniert
> bzw. in Phase 12 durch einen Analysten durchgeführt wird.

| # | Auftrag | Zielquelle | Priorität |
|---|---|---|---|
| MR-01 | E-Rechnung: exakte Fristen, Übergangsregeln, Formatsätze | BMF, EUR-Lex | hoch |
| MR-02 | GoBD: konkrete Anforderungen an Unveränderbarkeit und Nachvollziehbarkeit | BfDI, IDW (RS 11) | hoch |
| MR-03 | Preisvergleich: aktuelle öffentliche Preislisten der Segment-A-Anbieter | Anbieter-Preisseiten | hoch |
| MR-04 | Preise und Lizenzmodelle der Segment-B-Produkte | Anbieter-Dokumentation | mittel |
| MR-05 | Marktzahlen: ERP-Markt Mittelstand DACH, Wachstum, Treiber | Branchenberichte (kostenpflichtig) | mittel |
| MR-06 | Zertifizierungsrealität: wie viele Mittelstands-ERP-Kunden auditieren (ISO 27001/SOC 2)? | Anbieter-Trustcenter, Audits | mittel |
| MR-07 | Aktuelle Implementierungsdauern im Mittelstand | Partnergespräche, Referenzprojekte | hoch |
| MR-08 | Rechtliche Prüfung der Marke TALVIX | DPMA, EUIPO/TMview, WIPO | **blockierend für Phase 12** |
| MR-09 | Zertifizierung der XRechnung-/ZUGFeRD-Compliance | ZUGFeRD-Maintainer, KoSIT | mittel |
| MR-10 | Vergleich der Bedienkonzepte (Transaktions- vs. Such-/Dashboard-Paradigma) in Anwenderstudien | eigene Studie | hoch |

---

## 9. Fortschreibung

Dieses Dokument wird halbjährlich sowie bei jeder Anbieter-Recherche fortgeschrieben.
Die Spalte „Belegstatus" wird bei jeder Fortschreibung nachgeführt; Aussagen ohne
belastbare Quelle werden entfernt, nicht relativiert.
