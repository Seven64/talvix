<#
Signiert Programmdateien oder prüft ihre Signatur. Läuft in GitHub Actions, siehe docs/CODE-SIGNING.md.

  signieren.ps1 -Pfad DATEI|ORDNER            signieren; gültig signierte Dateien anderer Hersteller bleiben unverändert
  signieren.ps1 -Pfad DATEI|ORDNER -Pruefen   jede Programmdatei muss gültig signiert sein und einen Zeitstempel haben
  signieren.ps1 -Testzertifikat               Wegwerf-Zertifikat anlegen und diesem Rechner vertrauen lassen (nur Runner)

Umgebungsvariable SIGNATUR: azure (Azure Artifact Signing), test (Wegwerf-Zertifikat) oder leer (nichts tun).
#>
param([string[]]$Pfad, [switch]$Pruefen, [switch]$Testzertifikat)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$endungen = '.exe', '.dll', '.pyd', '.msi'
$zeitstempel = 'http://timestamp.acs.microsoft.com'
$testname = 'CN=Testsignatur ohne Vertrauen'

if ($Testzertifikat) {
    if (-not $env:GITHUB_ACTIONS) { throw 'Nur für GitHub Actions: Der Rechner vertraut danach diesem Zertifikat' }
    $zertifikat = New-SelfSignedCertificate -Type CodeSigningCert -Subject $testname -CertStoreLocation Cert:\CurrentUser\My
    $datei = Join-Path $env:RUNNER_TEMP 'test.cer'
    Export-Certificate -Cert $zertifikat -FilePath $datei | Out-Null
    Import-Certificate $datei -CertStoreLocation Cert:\LocalMachine\Root | Out-Null
    exit 0
}
if (-not $env:SIGNATUR) { Write-Host 'Ohne Signatur'; exit 0 }
if ($env:SIGNATUR -notin 'azure', 'test') { throw "SIGNATUR=$env:SIGNATUR ist unbekannt" }

# Ordner: alle Programmdateien darin. Einzelne Datei: genau diese, auch mit anderer Endung (Uninstaller von Inno Setup).
$dateien = @(foreach ($p in $Pfad) {
    $element = Get-Item -LiteralPath $p
    if ($element.PSIsContainer) { Get-ChildItem -LiteralPath $p -Recurse -File | Where-Object Extension -in $endungen } else { $element }
})
if (-not $dateien) { throw "Keine Programmdateien in $Pfad" }

if ($Pruefen) {
    $eigene = 0
    $fehler = @(foreach ($datei in $dateien) {
        $s = Get-AuthenticodeSignature -LiteralPath $datei.FullName
        if ($s.Status -ne 'Valid') { "$($datei.Name): $($s.Status)"; continue }
        if (-not $s.TimeStamperCertificate) { "$($datei.Name): Zeitstempel fehlt"; continue }
        $name = $s.SignerCertificate.GetNameInfo('SimpleName', $false)
        $erwartet = if ($env:SIGNATUR -eq 'test') { $testname.Substring(3) } else { $env:SIGNATUR_HERAUSGEBER }
        if ($name -ceq $erwartet) { $eigene++ }
        elseif ($dateien.Count -eq 1) { "$($datei.Name): signiert von $name statt $erwartet" }
    })
    if ($fehler) { throw "Signatur fehlerhaft:`n$($fehler -join "`n")" }
    if (-not $eigene) { throw 'Keine Datei trägt die eigene Signatur' }
    Write-Host "$($dateien.Count) Dateien gültig signiert, davon $eigene selbst"
    exit 0
}

# Werkzeuge von nuget.org, auf Version und Prüfsumme festgelegt
function Get-Paket([string]$name, [string]$version, [string]$sha256) {
    $ordner = Join-Path ([IO.Path]::GetTempPath()) "signieren\$name.$version"
    if (-not (Test-Path "$ordner\fertig")) {
        New-Item -ItemType Directory -Force $ordner | Out-Null
        $zip = "$ordner\paket.zip"
        Invoke-WebRequest "https://api.nuget.org/v3-flatcontainer/$name/$version/$name.$version.nupkg" -OutFile $zip -UseBasicParsing
        if ((Get-FileHash $zip -Algorithm SHA256).Hash -ne $sha256) { throw "${name}: falsche Prüfsumme" }
        Expand-Archive $zip $ordner -Force
        Remove-Item $zip
        New-Item -ItemType File "$ordner\fertig" | Out-Null
    }
    $ordner
}
$sdk = Get-Paket 'microsoft.windows.sdk.buildtools' '10.0.26100.4188' '180deb372659029864c10a0c04787833234d64aacd1d2c0661d2c00295d8e022'
$signtool = (Get-ChildItem "$sdk\bin" -Recurse -Filter signtool.exe | Where-Object { $_.Directory.Name -eq 'x64' } | Select-Object -First 1).FullName
$argumente = @('sign', '/q', '/fd', 'SHA256', '/tr', $zeitstempel, '/td', 'SHA256')

if ($env:SIGNATUR -eq 'test') {
    $zertifikat = Get-ChildItem Cert:\CurrentUser\My | Where-Object Subject -eq ([X500DistinguishedName]$testname).Name | Select-Object -First 1
    if (-not $zertifikat) { throw 'Testzertifikat fehlt, zuerst -Testzertifikat aufrufen' }
    $argumente += '/sha1', $zertifikat.Thumbprint
} else {
    foreach ($name in 'AZURE_SIGNING_ENDPOINT', 'AZURE_SIGNING_ACCOUNT', 'AZURE_SIGNING_PROFILE', 'SIGNATUR_HERAUSGEBER') {
        if (-not [Environment]::GetEnvironmentVariable($name)) { throw "$name fehlt, siehe docs/CODE-SIGNING.md" }
    }
    $client = Get-Paket 'microsoft.artifactsigning.client' '1.0.128' '74bd7d27e6ce1051409c38d9b46bc8df0400ecd643d51ffbf2ac00869061e40b'
    $angaben = Join-Path ([IO.Path]::GetTempPath()) 'signieren\angaben.json'
    # Angemeldet ist der Lauf über azure/login, andere Anmeldewege werden nicht versucht
    $json = @{
        Endpoint = $env:AZURE_SIGNING_ENDPOINT; CodeSigningAccountName = $env:AZURE_SIGNING_ACCOUNT; CertificateProfileName = $env:AZURE_SIGNING_PROFILE
        ExcludeCredentials = @('EnvironmentCredential', 'WorkloadIdentityCredential', 'ManagedIdentityCredential', 'SharedTokenCacheCredential',
            'VisualStudioCredential', 'VisualStudioCodeCredential', 'AzurePowerShellCredential', 'AzureDeveloperCliCredential', 'InteractiveBrowserCredential')
    } | ConvertTo-Json
    [IO.File]::WriteAllText($angaben, $json)
    $argumente += '/dlib', "$client\bin\x64\Azure.CodeSigning.Dlib.dll", '/dmdf', $angaben
}

$offen = @($dateien | Where-Object { $_.Extension -notin $endungen -or (Get-AuthenticodeSignature -LiteralPath $_.FullName).Status -ne 'Valid' })
# In Gruppen, sonst wird die Befehlszeile zu lang
for ($i = 0; $i -lt $offen.Count; $i += 40) {
    $gruppe = $offen[$i..([Math]::Min($i + 39, $offen.Count - 1))].FullName
    foreach ($versuch in 1..3) {
        & $signtool @argumente $gruppe
        if ($LASTEXITCODE -eq 0) { break }
        if ($versuch -eq 3) { throw "signtool: Exit-Code $LASTEXITCODE" }
        Start-Sleep (5 * $versuch) # Zeitstempel-Server antwortet gelegentlich nicht
    }
}
Write-Host "$($offen.Count) Dateien signiert, $($dateien.Count - $offen.Count) waren es schon"
