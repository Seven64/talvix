# ADR-0001 — Serversprache und Laufzeit

| | |
|---|---|
| **Status** | Angenommen |
| **Datum** | 2026-12-14 |
| **Phase** | 1 |
| **Decider** | Entwicklungsteam |
| **Bezug** | `docs/MASTERPLAN.md` Phase 1 |

## Kontext

Die Vorgabe erlaubt zwei Server-Optionen: **Kotlin/Spring Boot** oder **Go**.
Die Wahl ist reversibel, bindet aber Protokoll, Datenbank-Zugriff, Deployment,
Teststrategie und das Ökosystem für Erweiterungen (C4) über die gesamte Laufzeit.

Wir haben zusätzlich die **tatsächlich verfügbare Entwicklungsumgebung** geprüft.
Das ist eine reale Randbedingung für die Umsetzbarkeit, kein abstraktes Argument:

| Fähigkeit | Befund in der Zielumgebung |
|---|---|
| Java-Compiler (`javac`) | **nicht vorhanden** — nur eine JRE 11 (`JAVA_HOME` zeigt auf `zulu-11-jre`) |
| Gradle/Maven | Gradle-Wrapper 9.5.0 im Cache vorhanden, kein System-Build-Tool |
| Go-Toolchain | nicht installiert, aber über offizielles Archiv beziehbar |
| Docker | nicht installiert (Image-Build und Compose-Stack lokal nicht testbar) |
| PostgreSQL / Redis | nicht lokal installiert (Testcontainer laufen ohne Docker nicht) |
| Node / pnpm | **vorhanden** (v24 / pnpm 12) — Client ist unverändert buildbar |
| Netzwerkzugang | Maven Central, npm, GitHub, Go-Downloads erreichbar |

## Entscheidung

**Der Server wird in Go implementiert.** Das Stack-Rahmenwerk nennt Kotlin/Spring Boot
als erste Option; wir begründen die Abweichung hier.

### Begründung

1. **Buildbare Umgebung ohne Compiler-Lücke.** Go bringt ein vollständiges Toolchain
   (Compiler + Vektorizer + Test + Profiling) als **ein** Archiv ohne Systeminstallation
   mit. Der JVM-Pfad erfordert hier eine vollständige JDK-Installation (die JRE 11
   genügt nicht zum Kompilieren) und läuft zudem in eine **nicht mehr unterstützte
   Major-Version** (Java 11 ist für aktuelle Spring-Boot-3.x- und Kotlin-2.x-Stacks
   nicht mehr vorgesehen; das bedeutet zusätzliche Quest-Version-Pflege).

2. **Betriebsprofil.** Ein ERP-Applikationsserver mit vielen Worker-Pools, langlebigen
   Dialogen und horizontaler Skalierung profitiert von:
   - niedriger Speicherbelastung pro Worker → mehr Mandanten pro Knoten
   - schnellem Start → Roll-in/Roll-out und horizontale Skalierung ohne Warm-up-Fenster
   - statischen Binaries → minimalen Container-Images (kein JRE, kein Tools-Layer)

3. **Interoperabilität mit dem Client.** Client und Server teilen sich das
   Protokoll-Artefakt (JSON zuerst, Protobuf später). Für die Code-Erzeugung von
   TypeScript-Client und Go-Server existieren etablierte Werkzeuge auf beiden Seiten
   (`oapi-codegen` für Go, `openapi-typescript` für TS). Beide Seiten generieren aus
   **einer** OpenAPI-Quelle — kein Drift-Risiko durch zwei handgeschriebene Modelle.

4. **Lizenzhygiene.** Die Go-Kette (Go-Compiler selbst: Apache-2.0) hält den proprietären
   Kern vollständig frei von Copyleft. Spring Boot selbst ist Apache-2.0, aber die
   Spring-Ökosystem-Abhängigkeiten (Hibernate als LGPL, diverse Transitive)
   erfordern eine beständige Lizenzprüfung.

5. **Skript-Laufzeit (A4).** Der Interpreter wird mit **ANTLR** gebaut. Für Go existiert
   eine offizielle, gepflegte ANTLR-Runtime (`antlr/antlr4` → Go-Target). Damit bleibt
   die Vorgabe „Interpreter: ANTLR" erfüllt.

### Konsequenzen

**Positiv**
- Ein einziges, herunterladbares Toolchain-Artefakt; reproduzierbare Builds.
- Statisches Binary ohne Laufzeitabhängigkeiten → Container-Image sehr klein.
- Gute Eignung für die Worker-Pool-Architektur (A1) und die vierstufige
  Belastungsanforderung (500 gleichzeitige Benutzer, p95 < 300 ms).

**Negativ / Risiken**
- **Kein Spring-Ökosystem.** Rollenmodell, Migration, Batch, Transaktionsverwaltung
  und Security werden selbst implementiert bzw. bewusst schlank gehalten. Das ist mehr
  Eigencode und damit mehr Verantwortung für uns — wird durch schlanke, explizite
  Komponenten kompensiert statt durch Framework-Magie.
- **Weniger verfügbare ERP-Kenntnis im Go-Ökosystem.** Für C4 (SDK, Partner-Ökosystem)
  ist ein zusätzlicher Polyglot-Support (TypeScript-Plugin-SDK) vorgesehen, damit
  Partner-Entwickler nicht Go lernen müssen. **Das ist die wichtigste Kompensationsmaßnahme.**
- **Golang-Version:** wird per `toolchain`-Direktive in `go.mod` gepinnt, damit
  Builds reproduzierbar bleiben.

### Betroffene Module

| Modul | Konsequenz |
|---|---|
| A1 Worker-Pools | Go-Routines + Channels; Pool-Größen als Konfiguration |
| A2 Berechtigungen | Eigenes, schlankes RBAC-Modell mit Aktivitätsprüfung (kein Spring Security) |
| A3 Datenkatalog | Eigene Metadaten-Tabellen; DDL-Generierung selbst |
| A4 Interpreter | ANTLR Go-Target; Sandbox über Goroutine-Timeout + Speicherlimit |
| A7 Verbuchung | Eigene Transaktionsgrenzensteuerung |
| A8 Schnittstellen | REST/OData via `oapi-codegen` + Router; RFC-ähnliche Calls intern |
| A10 Monitoring | OpenTelemetry-Go + Prometheus-Exporter |
| C4 SDK | Plugin-SDK in **TypeScript** (Zielgruppe: Web-/Node-Entwickler) |

## Vermerk zur Schema-Migration

Die Vorgabe nennt **Flyway**. Flyway ist ein Java-Werkzeug und würde die JDK-Pflicht
in die Toolchain zurückholen. Wir behalten das **Migrationsformat** von Flyway
(`V<version>__<description>.sql`, `R__<repeatable>.sql`) und führen die Migrationen
mit einem Go-Werkzeug aus, das dieses Format unterstützt (`pressly/goose`, MIT).
**Damit bleiben bestehende Flyway-Skripte unverändert weiterverwendbar** und ein
Wechsel auf das echte Flyway-CLI auf einem Java-fähigen Buildsystem jederzeit möglich.
→ Vermerk zu `docs/DECISIONS.md`; **Abweichung von der Vorgabe dokumentiert** in
`docs/GAPS.md` (G-04).

## Alternativen verworfen

| Alternative | Warum verworfen |
|---|---|
| Kotlin/Spring Boot | Verlangt vollständiges JDK (hier nur JRE 11 ohne Compiler); Java-11-Major ist für den Ziel-Stack veraltet; schwerere Container-Images; höhere Lizenzprüflast im Ökosystem |
| Go + ORM-Frameworks (GORM) | Verdeckt SQL und erschwert das Auditing/Transaktionsverhalten; wir setzen auf explizites SQL mit `sqlc`-artiger Generierung |
| Polyglot (Go-Server + JVM-Module) | Drei Toolchains für ein Team — Betriebs- und Onboarding-Aufwand steigt, Vorteil ist marginal |

## Wiederevaluierung

Triggers: (a) Ökosystem-Reife verlangt JVM-Komponenten, (b) ein Teammitglied kann
ausschließlich JVM, (c) der Partner-SDK-Bedarf rechtfertigt eine JVM-Serviceregion.
Eine Wiederevaluierung spätestens vor Phase 6 (SDK/Plugin-Framework).
