# Signatur der Windows-Pakete

Setup-EXE und MSI entstehen bei jedem Versions-Tag in GitHub Actions ([release.yml](../.github/workflows/release.yml)). Signiert werden sie über
[Azure Artifact Signing](https://learn.microsoft.com/azure/artifact-signing/), der private Schlüssel liegt bei Microsoft und nie im Repository.
**Solange das nicht eingerichtet ist, sind die Pakete unsigniert.** Der Release-Text sagt bei jeder Version, was gilt.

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
2. Probelauf: Actions, „Release“, „Run workflow“. Baut und prüft alles, veröffentlicht nichts. Mit `test` läuft auch die Signatur, mit einem
   Wegwerf-Zertifikat. Solche Pakete nicht weitergeben.
3. Tag `vx.y.z` pushen. Passt er nicht zur Version oder fehlt der Abschnitt, bricht der Lauf vor dem Bauen ab.
4. Mit eingerichteter Signatur den Lauf in GitHub freigeben (Umgebung `signatur`).
5. Der Lauf signiert App, Bibliotheken, Uninstaller, Setup-EXE und MSI. Danach installiert, startet und entfernt er beide Pakete, prüft dabei
   Signatur und Zeitstempel jeder Programmdatei und den Herausgeber und legt das Release an.

| Lage | Ergebnis |
|---|---|
| Variable `AZURE_SIGNING_ACCOUNT` fehlt | Warnung im Lauf, unsignierte Pakete, Hinweis im Release-Text |
| Variable da, Signatur schlägt fehl oder wird abgelehnt | Abbruch, kein Release |
| Release besteht schon | fehlende Dateien kommen dazu; eine Datei mit anderem Inhalt führt zum Abbruch |

Dateien im Release: `TALVIX-Setup-x.y.z.exe`, `TALVIX-x.y.z.msi`, `SHA256SUMS`.

## Einrichtung

### 1. Azure

Nötig sind ein Azure-Abonnement und ein Unternehmen in einem unterstützten Land. Privatpersonen nimmt Microsoft nur in den USA und Kanada an.
Kosten: etwa 10 US-Dollar im Monat, ein Konto reicht für mehrere Projekte. Kostenlose Angebote für Open-Source-Projekte kommen für TALVIX
wegen der [Lizenz](../LICENSING.md) nicht in Frage.

1. Im [Azure-Portal](https://portal.azure.com) beim Abonnement den Ressourcenanbieter `Microsoft.CodeSigning` registrieren.
2. Ein „Artifact Signing Account“ anlegen, zum Beispiel in der Region „West Europe“.
3. Sich selbst die Rolle „Artifact Signing Identity Verifier“ geben und unter „Identity validations“ eine öffentliche Prüfung für die
   Organisation beantragen. Das dauert laut Microsoft 1 bis 30 Werktage.
4. Danach ein Zertifikatprofil vom Typ „Public Trust“ anlegen.

### 2. Anmeldung für GitHub

1. In Microsoft Entra ID eine App-Registrierung anlegen, ohne Geheimnis.
2. Unter „Certificates & secrets“, „Federated credentials“ GitHub Actions eintragen: Repository `Seven64/talvix`, Entity type „Environment“,
   Name `signatur`.
3. Der App am Zertifikatprofil die Rolle „Artifact Signing Certificate Profile Signer“ geben.

### 3. GitHub

Unter Settings, Environments die Umgebung `signatur` anlegen, nur Tags `v*` zulassen und sich selbst als „Required reviewer“ eintragen. Dazu eine
Regel (Settings, Rules), dass nur Verantwortliche Tags `v*` anlegen dürfen. Unter „Secrets and variables“, Actions, Variables:

| Variable | Inhalt |
|---|---|
| `AZURE_CLIENT_ID` | Anwendungs-ID der App-Registrierung |
| `AZURE_TENANT_ID` | Verzeichnis-ID |
| `AZURE_SIGNING_ENDPOINT` | Adresse der Region, für West Europe `https://weu.codesigning.azure.net` |
| `AZURE_SIGNING_ACCOUNT` | Name des Signing Accounts. Diese Variable schaltet die Signatur ein |
| `AZURE_SIGNING_PROFILE` | Name des Zertifikatprofils |
| `SIGNATUR_HERAUSGEBER` | Name (CN) im Zertifikat; der Lauf vergleicht ihn genau |

Keiner der Werte ist geheim. Ohne die Anmeldung aus der Umgebung `signatur` lässt sich damit nichts signieren.

## Grenzen

- Gegen den echten Azure-Dienst ist der Ablauf noch nicht gelaufen, dafür fehlt das Konto.
- Server-Image und Quelltext sind nicht signiert. Das Image wird nicht veröffentlicht, sondern lokal gebaut.
