# GAPS — Bekannte Abweichungen und nicht (sofort) realisierbare Punkte

**Regel (MASTERPLAN §0):** Nichts wird stillschweigend weggelassen. Jede Abweichung vom
Ziel-/Vorbildverhalten und jeder in der aktuellen Umgebung nicht realisierbare Punkt steht
hier mit Begründung und bestmöglicher Näherung.

**Stand:** 2026-12-23 · Phase 1/2

---

## Legende

| Feld | Bedeutung |
|---|---|
| Status | `offen` (aktiv begrenzt) · `akzeptiert` (bewusste, dauerhafte Abweichung) · `gelöst` |
| Näherung | Was wir stattdessen liefern |

---

## G-01 — Marktanalyse nicht extern verifiziert

| | |
|---|---|
| **Bereich** | `docs/GTM/MARKET_ANALYSIS.md` |
| **Abweichung** | Web-Recherche-Tooling (WebSearch/Agent-Dispatch) war in der Sitzung 2026-12-14 zeitweise nicht verfügbar → Markt- und Wettbewerberzahlen konnten nicht per Primärquelle gegengeprüft werden. |
| **Begründung** | Tooling-Ausfall; keine Alternativquelle mit gleicher Verlässlichkeit verfügbar. |
| **Näherung** | Jede quantitative Aussage trägt den Marker **PRÜFUNG NÖTIG** oder **SCHÄTZUNG**; es wurden keine Zahlen erfunden. Vor jedweder externen Verwendung (Marketing, Investoren) ist eine Verifikations-Checkliste abzuarbeiten (Quellen-URL je Zeile). |
| **Status** | offen — Verifikation vor Phase 12 (GTM-Veröffentlichung) Pflicht |
| **Review** | Sobald Web-Recherche wieder stabil läuft, Zeile für Zeile verifizieren. |

## G-02 — Kein Docker in der Entwicklungsumgebung

| | |
|---|---|
| **Bereich** | Container-Build, Compose, Helm |
| **Abweichung** | Docker und Helm fehlen auf dem Entwicklungsrechner. Dockerfile, Compose und Docker-Installer laufen in der CI (Installation, Anmeldung, Wiederholung, Deinstallation). Helm-Chart und Caddy-Proxy (TLS) wurden nie ausgeführt. |
| **Begründung** | Umgebung ohne Docker-Daemon. |
| **Näherung** | CI-Job `docker-install` unter Linux. Die PowerShell-Fassung des Installers ist nur gegen eine Docker-Attrappe geprüft. |
| **Status** | teilweise gelöst — offen: Helm, TLS-Proxy, Docker Desktop unter Windows |

## G-03 — Kein Java-Compiler (nur JRE 11)

| | |
|---|---|
| **Bereich** | Server-Toolchain (ADR-0001) |
| **Abweichung** | Kotlin/Spring-Boot-Pfad ist lokal nicht kompilierbar (JRE ohne `javac`, zudem veraltete Major-Version 11). |
| **Begründung** | Umgebungsbedingung; fachlich in ADR-0001 gewichtet. |
| **Näherung** | Server in Go (ADR-0001); Go-Toolchain als einzelnes Archiv ladbar. |
| **Status** | gelöst durch ADR-0001 |

## G-04 — goose statt Flyway

| | |
|---|---|
| **Bereich** | Schema-Migrationen (MASTERPLAN 1.6) |
| **Abweichung** | Die Vorgabe nennt Flyway. Verwendet wird `pressly/goose` mit goose-Dateinamen (`00001_init_schema.sql`) und `+goose`-Abschnitten, also nicht mehr im Flyway-Format. |
| **Begründung** | Flyway bräuchte ein JDK (G-03). |
| **Näherung** | Reines SQL; ein Umstieg erfordert nur Umbenennen und Entfernen der Markierungen. |
| **Status** | akzeptiert |

## G-05 — Skriptsprache ist bewusst ein Subset

| | |
|---|---|
| **Bereich** | A4 Skript-/ABAP-Subset-Laufzeit |
| **Abweichung** | Kein vollständiges OO mit Vererbung, keine rekursiven Modulgrenzen, keine Laufzeit-Compilererweiterung, keine dynamische Metadatenprogrammierung (MVP). |
| **Begründung** | Scope-Schärfe (Risiko P1: zu breiter MVP); Sandboxing und Prüfbarkeit des Kerns. |
| **Näherung** | Vollständige Liste in `docs/PRODUCT.md` §6 (unterstützt vs. bewusst nicht im MVP). Erweiterungspfad: je Release eigene ADR. |
| **Status** | akzeptiert (MVP), erweiterbar nach Phase 4 |

## G-06 — Protokoll zuerst JSON, Protobuf verschoben

| | |
|---|---|
| **Bereich** | Kommunikation (Stack: WebSocket + Protobuf/JSON) |
| **Abweichung** | Phase 1–3 arbeiten mit JSON-Nachrichten auf dem WebSocket; Protobuf erst später. |
| **Begründung** | Debuggbarkeit im MVP (lesbare Frames, einfache Vertrags-Tests); Performance-Ziel p95 < 300 ms ist mit JSON lokal erreichbar. |
| **Näherung** | Gemeinsames Nachrichtenschema als einzige Quelle (OpenAPI/Proto), serverseitig und clientseitig generiert — Formatwechsel später ohne Modell-Drift. |
| **Status** | akzeptiert bis Phase 4/5, dann Performance-Messung (docs/PERFORMANCE.md) entscheidet |

## G-07 — „Vertraute Kürzel → neue Funktion" nur nach Rechtsprüfung

| | |
|---|---|
| **Bereich** | C8 UX-Onboarding / Marketing |
| **Abweichung** | Die geplante Einstiegshilfe (Mapping-Tabelle bekannter Kürzel) wird **nicht** im MVP ausgeliefert. |
| **Begründung** | Rechtsrahmen §2: vergleichende/verwechslungsnahe Aussagen nur nach anwaltlicher Prüfung. |
| **Näherung** | Onboarding basada auf eigenen Begriffen („Aktionscode", eigene Beispiele); Mapping-Tabelle als Entwurf in Phase 12, Freigabe durch Fachanwalt Pflicht. |
| **Status** | offen — blockiert auf E1/Rechtsprüfung |

## G-08 — Demo per Docker nicht gezeigt

| | |
|---|---|
| **Bereich** | Phase 3 Demo-Meilenstein |
| **Abweichung** | Der Compose-Stack startet in der CI und nimmt Anmeldungen an; eine Vorführung mit Demo-Daten im Container gab es nicht. |
| **Begründung** | Umgebung ohne Docker-Daemon. |
| **Näherung** | Desktop-App gegen echten Server lokal nachgewiesen (`client/scripts/e2e-electron.mjs`), dazu Demo-Modus ohne Backend. |
| **Status** | weitgehend gelöst — mit G-02 |

## G-09 — Session-Tabelle von RLS ausgenommen

| | |
|---|---|
| **Bereich** | `session`-Tabelle, `authn.ValidateSession`, Migration 00003 |
| **Abweichung** | Alle anderen Mandantentabellen sind FORCE-RLS-geschützt (ADR-0003), die `session`-Tabelle nicht. |
| **Begründung** | Der Mandant wird erst aus dem Token ermittelt (Lookup *vor* jedem Mandanten-Kontext). Eine RLS-Policy könnte diesen Lookup nicht auswerten — vorher (ohne FORCE) war die Policy zudem wirkungslos, weil der Tabellen-Eigentümer RLS umgeht. |
| **Näherung** | Lookup ausschließlich über SHA-256-Hash eines 256-Bit-Zufallstokens (Capability-Prinzip); Roh-Token werden nie gespeichert. `ValidateSession` prüft danach unter RLS mit gesetztem Mandanten, dass Benutzer und Mandant aktiv sind. Dasselbe Muster gilt für `api_key`. (Bis 2026-12-23 lief diese Prüfung ohne Mandant; mit einer Rolle ohne Superuser-Rechte war dadurch jede Session ungültig.) |
| **Status** | akzeptiert — Review bei OIDC-Einführung (Phase 2.4) |

## G-10 — Listen und nicht registrierte Codes sind Platzhalter

| | |
|---|---|
| **Bereich** | `server/internal/api/ws.go` (`buildInitialScreen`, `processScreenInput`, Listen-Helfer), `internal/modules` |
| **Abweichung** | Alle zwölf Menüeinträge sind umgesetzt (`TRANSACTIONS.md`). Andere Codes wie `MM.PUR.001` zeigen eine leere Maske mit Hinweis, `list.render` und `list.action` liefern keine Daten. |
| **Begründung** | Für diese Codes und Listen gibt es noch keine fachliche Vorgabe. |
| **Näherung** | Antworten folgen dem Client-Vertrag (`shared/types.ts`). |
| **Status** | teilweise gelöst — Rest mit Phase 3 (MASTERPLAN §5) |

## G-11 — Audit-Log unvollständig

| | |
|---|---|
| **Bereich** | `internal/audit`, `internal/api` |
| **Abweichung** | Passwort-Anmeldungen, Fehlversuche und Transaktionsstarts stehen nicht im Audit-Log. Einträge von vor Migration 00005 sind nur auf Verkettung prüfbar, nicht auf Inhalt. Die Liste zeigt höchstens 100 Einträge und weist darauf hin, der Export ist vollständig. |
| **Begründung** | Der alte Hash umfasste nicht exakt die gespeicherten Werte. Der Umfang der Protokollierung ist eine fachliche Entscheidung. |
| **Näherung** | `audit-verify` prüft neue Einträge vollständig und weist Altbestand aus. |
| **Status** | offen |

## G-12 — Schutzzähler nur je Prozess

| | |
|---|---|
| **Bereich** | Rate-Limit, MFA-Versuche, Einmal-Challenges |
| **Abweichung** | Die Zähler liegen im Speicher. Bei mehreren Instanzen vervielfachen sich die erlaubten Versuche, ein Neustart setzt sie zurück. |
| **Begründung** | Redis ist noch nicht angebunden. |
| **Näherung** | Challenges laufen kurz ab; `TALVIX_MFA_SECRET` muss auf allen Instanzen gleich sein. |
| **Status** | offen — vor Betrieb mit mehreren Instanzen |

## G-13 — Connectoren erreichen private Netze

| | |
|---|---|
| **Bereich** | `internal/connector/httpclient.go`, ADR-0010 |
| **Abweichung** | Wer Connectoren oder Webhooks anlegen darf, kann Dienste im internen Netz und auf dem Server selbst ansprechen. `TALVIX_CONN_*` ist allen Mandanten gemeinsam. |
| **Begründung** | Interne Systeme sind das übliche Ziel. |
| **Näherung** | Cloud-Metadaten und Link-Local sind gesperrt, Secrets nur mit Präfix lesbar. |
| **Status** | offen — vor Betrieb mit fremden Mandanten Positivliste je Mandant |

## G-14 — Externe Identitäten nur über den Benutzernamen

| | |
|---|---|
| **Bereich** | OIDC, LDAP (`auth_extra.go`, `ldap.go`) |
| **Abweichung** | Zuordnung per Benutzername statt `iss`+`sub`, Mandant aus der Anfrage. TOTP wird bei externer Anmeldung nicht verlangt. OIDC und LDAP wurden nicht gegen echte Gegenstellen getestet. |
| **Begründung** | Braucht ein Schema für externe Identitäten. |
| **Näherung** | Beides ist standardmäßig aus, JIT-Anlage ebenso. |
| **Status** | offen — vor Aktivierung in Produktion |

## G-15 — Veraltete Desktop-Abhängigkeiten

| | |
|---|---|
| **Bereich** | `client/package.json`, `pnpm-workspace.yaml` |
| **Abweichung** | Behoben: Electron 45, electron-builder 26, vite 8, vitest 5. Der Abhängigkeits-Scan der CI (OSV, Trivy) meldet nichts mehr. |
| **Begründung** | electron-builder 26 verlangt ältere Bereiche von `semver`, `tar`, `node-gyp` und `minimatch`. |
| **Näherung** | Overrides in `pnpm-workspace.yaml`. electron-builder 26 ist für diese Versionen nicht offiziell freigegeben; geprüft ist der Windows-Build (NSIS, MSI), nicht macOS und Linux. |
| **Status** | geschlossen — Overrides mit electron-builder 27 entfernen; Electron laufend nachziehen (Support nur für die drei neuesten Hauptversionen) |

## G-16 — Windows-Dienst startet voraussichtlich nicht

| | |
|---|---|
| **Bereich** | `server/scripts/install-service.ps1` |
| **Abweichung** | Der Server meldet sich nicht beim Dienst-Manager. |
| **Begründung** | Anbindung fehlt im Go-Code; nicht erprobt. |
| **Näherung** | Docker oder Dienst-Wrapper. |
| **Status** | offen |

## G-17 — Connectoren und Webhooks: Grenzen

| | |
|---|---|
| **Bereich** | `internal/connector`, `internal/api/webhooks.go` |
| **Abweichung** | Webhooks ohne Wiederholung, Läufe enden still bei 10000 Zeilen, mehrere Katalogeinträge ohne Treiber, einzelne Formate (XLSX, LDIF, CSV) mit bekannten Schwächen. |
| **Begründung** | Umfang des MVP. |
| **Näherung** | Siehe `docs/CONNECTOR_API.md`. |
| **Status** | offen |

## G-18 — OpenAPI deckt nur einen Teil der Routen ab

| | |
|---|---|
| **Bereich** | `server/proto/openapi.yaml` |
| **Abweichung** | Beschrieben sind Health, Anmeldung und Benutzeranlage; Rollen, Audit, Connectoren, Webhooks, API-Keys, MFA, OIDC und SCIM fehlen. Typen werden von Hand gepflegt statt generiert. |
| **Begründung** | Codegenerierung (ADR-0004) nicht umgesetzt. |
| **Näherung** | Maßgeblich sind `internal/api` und `docs/PROTOCOL.md` §0. |
| **Status** | offen |

## G-19 — Weitreichende Rechte und Ablage von Geheimnissen

| | |
|---|---|
| **Bereich** | Rollenmodell, `user_account`, Client |
| **Abweichung** | `role/change` erlaubt faktisch volle Adminrechte. `tenant/*` und globale Meldungen wirken über den eigenen Mandanten hinaus. TOTP-Secrets liegen unverschlüsselt in der Datenbank, das Session-Token im localStorage. `list.action` prüft keine Berechtigung (derzeit ohne Funktion). |
| **Begründung** | Entscheidungen zu Rollenmodell und Schlüsselverwaltung stehen aus. |
| **Näherung** | Diese Rechte nur an Betreiber vergeben; Backups wie Zugangsdaten schützen. |
| **Status** | offen — P1 vor Produktivbetrieb |

## G-20 — Fachlicher Umfang der Transaktionen

| | |
|---|---|
| **Bereich** | `internal/modules`, `docs/transactions` |
| **Abweichung** | Bestellung und Kundenauftrag sind mit Bestand, Rechnung, Steuer und Buchhaltung verbunden (`MIGO`, `MIRO`, `VL01N`, `VF01`, Migration 00007), Zahlungen gleichen Rechnungen aus, und Buchungsperioden sind sperrbar (`F-28`, `F-53`, `OB52`, Migration 00008). Es fehlen Jahresabschluss, Skonto, Anzahlung, Fälligkeit und Mahnung, Freigaben, Inventur, Umrechnung von Einheiten und Währungen sowie Belegdruck mit eigenem Formular. Steuerkennzeichen und Kontenfindung sind nur per SQL änderbar. Konten, Lieferanten und Kunden lassen sich anlegen, aber noch nicht ändern oder sperren. SU01 löst keine Webhooks aus. |
| **Begründung** | Umgesetzt ist die Kette vom Auftrag bis zur bezahlten Rechnung. |
| **Näherung** | Grenzen stehen je Transaktion in `docs/transactions`. |
| **Status** | offen — kein Ersatz für eine geprüfte Buchhaltung |

## G-21 — Menü nutzt fremde Transaktionskürzel

| | |
|---|---|
| **Bereich** | `internal/txn/catalog.go`, `internal/modules`, `docs/transactions` |
| **Abweichung** | Menü und Server verwenden Kürzel wie `ME21N` und `VA01`. Die Clean-Room-Regel des Projekts und G-07 verlangen eigene Codes. |
| **Begründung** | Die Kürzel standen bereits im Menü; die Umbenennung ist eine Produkt- und Rechtsentscheidung. |
| **Näherung** | Jede Transaktion hat zusätzlich einen eigenen Code (`internal/txn/catalog.go`, z. B. `MM.MAT.010`). Mit `TALVIX_FAMILIAR_CODES=false` sind nur diese startbar und in `txn.catalog` und Masken-IDs sichtbar; Standard ist `true`. Rechte, Sperren und Doku verwenden intern weiter die Kürzel, die Rechteverwaltung zeigt sie deshalb an. |
| **Status** | konfigurierbar — vor jeder Weitergabe `false` setzen oder die Kürzel rechtlich klären |

## G-22 — Wiederaufnahme nach Verbindungsabbruch

| | |
|---|---|
| **Bereich** | `internal/api/resume.go`, `client/src/renderer/stores/transactionStore.ts` |
| **Abweichung** | Offene Transaktionen warten 2 Minuten im Speicher des Serverprozesses. Nach einem Neustart oder bei mehreren Instanzen ohne feste Zuordnung sind sie verloren; der Client bietet dann „Mit Eingaben neu öffnen“ an. |
| **Begründung** | Der Dialogzustand liegt bewusst nicht in der Datenbank. |
| **Näherung** | Nichts wird automatisch wiederholt, ein Schrittzähler verhindert doppelte Buchungen. Ein Beleg bleibt nach einem Abbruch bis zu 2 Minuten für andere gesperrt. |
| **Status** | akzeptiert |

## G-23 — UI-Scripting

| | |
|---|---|
| **Bereich** | `client/src/renderer/scripting`, `internal/api/script.go` |
| **Abweichung** | Listenzeilen öffnen, Benutzerpflege und Verwaltung sind nicht skriptbar. Der Server kann einen veränderten Client, der keinen Lauf meldet, nicht von Handeingaben unterscheiden. |
| **Begründung** | Zeilen sind nicht stabil nummeriert; Rechte und Passwörter sollen von Hand gepflegt werden. |
| **Näherung** | Standardmäßig aus (`TALVIX_UI_SCRIPTING`), Lauf mit den Rechten der angemeldeten Person, Beginn und Ende im Audit-Log. |
| **Status** | akzeptiert |

## G-24 — Desktop-Paket nicht signiert

| | |
|---|---|
| **Bereich** | `client/electron-builder.json` |
| **Abweichung** | Setup-EXE und MSI sind nicht signiert, Windows SmartScreen warnt. Installation und Deinstallation der EXE sind still geprüft, nicht per Klick; MSI, automatisches Update, macOS und Linux gar nicht. |
| **Begründung** | Es gibt kein Zertifikat zur Codesignatur. |
| **Näherung** | Hinweis im Installationshandbuch. |
| **Status** | offen |
