# Installiert ein Windows-Paket still, startet die App, prüft ihr Fenster und entfernt sie wieder.
param([Parameter(Mandatory)][string]$Paket)
$ErrorActionPreference = 'Stop'
$msi = $Paket -like '*.msi'

function Get-Eintrag {
    Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*', 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*',
        'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*' -ErrorAction SilentlyContinue |
        Where-Object { $_.PSObject.Properties['DisplayName'] -and $_.DisplayName -like 'TALVIX ERP*' }
}
function Invoke-Schritt([string]$name, [string]$datei, [string[]]$argumente) {
    $p = Start-Process $datei -ArgumentList $argumente -PassThru -Wait
    if ($p.ExitCode -ne 0) { if (Test-Path paket.log) { Get-Content paket.log -Tail 40 }; throw "${name}: Exit-Code $($p.ExitCode)" }
    Write-Host "${name}: ok"
}

if (Get-Eintrag) { throw 'TALVIX ist schon installiert' }
if ($msi) { Invoke-Schritt 'Installation' 'msiexec.exe' @('/i', "`"$Paket`"", '/qn', '/norestart', '/l*v', 'paket.log') }
else { Invoke-Schritt 'Installation' $Paket @('/S') }

$exe = Get-ChildItem "$env:LOCALAPPDATA\Programs", $env:ProgramFiles, ${env:ProgramFiles(x86)} -Filter 'TALVIX ERP.exe' -Recurse -Depth 3 -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $exe) { throw 'Programmdatei nicht gefunden' }
if (-not (Get-Eintrag)) { throw 'Eintrag unter „Apps“ fehlt' }
Write-Host "Installiert nach $($exe.DirectoryName)"
# Jede installierte Programmdatei, beim Setup auch der Uninstaller
if ($env:SIGNATUR) { & "$PSScriptRoot\signieren.ps1" -Pfad $exe.DirectoryName -Pruefen; & "$PSScriptRoot\signieren.ps1" -Pfad $exe.FullName -Pruefen }

$profil = Join-Path $env:RUNNER_TEMP "talvix-$([guid]::NewGuid())"
$app = Start-Process $exe.FullName -ArgumentList "--user-data-dir=$profil", '--remote-debugging-port=18099' -PassThru
try {
    $seite = $null
    foreach ($i in 1..60) {
        Start-Sleep -Milliseconds 500
        try { $seite = (Invoke-RestMethod 'http://127.0.0.1:18099/json') | Where-Object { $_.type -eq 'page' -and $_.url -like '*renderer/index.html*' } } catch { continue }
        if ($seite) { break }
    }
    if (-not $seite) { throw 'App-Fenster lädt die Oberfläche nicht' }
    Write-Host "App läuft: $($seite.title)"
} finally {
    & taskkill.exe /pid $app.Id /T /F | Out-Null
    Start-Sleep 2
}

if ($msi) { Invoke-Schritt 'Deinstallation' 'msiexec.exe' @('/x', "`"$Paket`"", '/qn', '/norestart', '/l*v', 'paket.log') }
else { Invoke-Schritt 'Deinstallation' (Get-ChildItem $exe.DirectoryName -Filter 'Uninstall*.exe').FullName @('/S') }
foreach ($i in 1..40) { if (-not (Test-Path $exe.FullName) -and -not (Get-Eintrag)) { Write-Host 'Vollständig entfernt'; exit 0 }; Start-Sleep -Milliseconds 500 }
throw 'Nach der Deinstallation sind Programmdatei oder Eintrag noch vorhanden'
