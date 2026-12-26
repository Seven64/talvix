# Signatur der Windows-Pakete

Setup-EXE und MSI entstehen bei jedem Versions-Tag in GitHub Actions ([release.yml](../.github/workflows/release.yml)). Signiert werden sie über
[SignPath](https://signpath.io), der private Schlüssel liegt dort und nie im Repository. **Solange das nicht eingerichtet ist, sind
die Pakete unsigniert.** Der Release-Text sagt bei jeder Version, was gilt.

## Prüfen

Für alle, die ein Paket heruntergeladen haben. In PowerShell im Download-Ordner:

```powershell
Get-FileHash .\TALVIX-Setup-0.7.0.exe -Algorithm SHA256
Get-AuthenticodeSignature .\TALVIX-Setup-0.7.0.exe | Format-List Status, StatusMessage, SignerCertificate, TimeStamperCertificate
```

- Der Hash muss dem Eintrag in `SHA256SUMS` beim [Release](https://github.com/Seven64/talvix/releases) entsprechen.
- Bei einem signierten Paket ist `Status` gleich `Valid`. Herausgeber ist der im Zertifikat genannte Name, nicht unbedingt „TALVIX“.
- `NotSigned` ist nur in Ordnung, wenn der Release-Text das Paket als unsigniert bezeichnet. `HashMismatch` heißt: verändert, nicht
  installieren.

Die Prüfsumme schützt vor beschädigten Downloads. Sie liegt neben dem Paket und beweist allein nicht die Herkunft. Auch bei einem
signierten Paket kann SmartScreen anfangs warnen, bis Windows den Herausgeber kennt.

## Ablauf eines Release

1. Version in `client/package.json` setzen und in `CHANGELOG.md` den Abschnitt `## [x.y.z] - Datum` schreiben. Er wird zum Release-Text.
2. Probelauf: Actions, „Release“, „Run workflow“. Baut und prüft alles, veröffentlicht nichts. Mit „signieren“ läuft auch die Signatur.
3. Tag `vx.y.z` pushen. Passt er nicht zur Version oder fehlt der Abschnitt, bricht der Lauf vor dem Bauen ab.
4. Mit eingerichteter Signatur die Anfrage in SignPath freigeben. Der Lauf wartet bis zu zwei Stunden.
5. Der Lauf prüft Signatur, Herausgeber und Zeitstempel, installiert, startet und entfernt beide Pakete und legt das Release an.

| Lage | Ergebnis |
|---|---|
| Secret fehlt | Warnung im Lauf, unsignierte Pakete, Hinweis im Release-Text |
| Secret da, Signatur schlägt fehl oder wird abgelehnt | Abbruch, kein Release |
| Release besteht schon | fehlende Dateien kommen dazu; eine Datei mit anderem Inhalt führt zum Abbruch |

Dateien im Release: `TALVIX-Setup-x.y.z.exe`, `TALVIX-x.y.z.msi`, `SHA256SUMS`.

## Einrichtung

### 1. Zugang bei SignPath

Nötig sind ein Abonnement und ein eigenes Zertifikat zur Codesignatur, beides kostenpflichtig. Das kostenlose Angebot für
Open-Source-Projekte kommt für TALVIX wegen der [Lizenz](../LICENSING.md) nicht in Frage.

- Mehr-Faktor-Anmeldung für alle Beteiligten einschalten, bei GitHub und SignPath.
- Jede Signatur von Hand freigeben.
- Gebaut wird nur auf von GitHub gestellten Runnern. Der Workflow erfüllt das.

### 2. Projekt in SignPath

1. Das vordefinierte Trusted Build System „GitHub.com“ zur Organisation hinzufügen und mit dem Projekt verknüpfen.
2. Repository `https://github.com/Seven64/talvix` eintragen.
3. Artefakt-Konfiguration anlegen. GitHub liefert die Pakete als ZIP:

   ```xml
   <artifact-configuration xmlns="http://signpath.io/artifact-configuration/v1">
     <zip-file>
       <pe-file path="TALVIX-Setup-*.exe">
         <authenticode-sign/>
       </pe-file>
       <msi-file path="TALVIX-*.msi">
         <authenticode-sign/>
       </msi-file>
     </zip-file>
   </artifact-configuration>
   ```

4. Signing Policy anlegen, am besten mit Origin Verification und nur für Tags `v*`. Ein signierter Probelauf muss dann auf einem Tag starten.
5. Einen CI-Benutzer nur mit dem Recht „Submitter“ für diese Policy anlegen und sein API-Token erzeugen.

### 3. GitHub

Unter Settings, „Secrets and variables“, Actions:

| Art | Name | Inhalt |
|---|---|---|
| Secret | `SIGNPATH_API_TOKEN` | Token des CI-Benutzers |
| Variable | `SIGNPATH_ORGANIZATION_ID` | ID der Organisation |
| Variable | `SIGNPATH_PROJECT_SLUG` | Kürzel des Projekts |
| Variable | `SIGNPATH_SIGNING_POLICY_SLUG` | Kürzel der Signing Policy |
| Variable | `SIGNPATH_PUBLISHER` | Name (CN) im Zertifikat; der Lauf vergleicht ihn genau |
| Variable, optional | `SIGNPATH_ARTIFACT_CONFIGURATION_SLUG` | nur bei mehreren Artefakt-Konfigurationen |

Dazu eine Regel (Settings, Rules), dass nur Verantwortliche Tags `v*` anlegen dürfen. Zuerst einen Probelauf mit „signieren“ starten.
Ein Testzertifikat von SignPath besteht die Prüfung nicht, weil Windows ihm nicht vertraut.

## Grenzen

- Der Ablauf mit SignPath ist noch nicht gegen den echten Dienst gelaufen, dafür fehlt der Zugang.
- Signiert sind Setup-EXE und MSI selbst. Das installierte Programm `TALVIX ERP.exe` und der Uninstaller bleiben unsigniert.
- Server-Image und Quelltext sind nicht signiert. Das Image wird nicht veröffentlicht, sondern lokal gebaut.
