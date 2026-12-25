# TALVIX-Installation (Windows, PowerShell). Mit Docker übernimmt docker-install.ps1,
# sonst wird der Server mit Go gebaut und lokal gestartet (PostgreSQL muss laufen).
# Wiederholbar: vorhandene Werte in server\.env bleiben erhalten.
#
#   -Check      nur prüfen, nichts ändern
#   -NoStart    server\.env anlegen, nicht starten
#   -Port N     Port des Servers (Standard 8080)
#   -Lan, -Bind X   Zugriff im eigenen Netz, nur mit Docker (siehe docker-install.ps1)
#   -Domain X   HTTPS über Caddy, nur mit Docker
#   -NoDocker   Weg ohne Docker, auch wenn Docker installiert ist
param(
    [ValidateRange(0, 65535)][int]$Port = 0,
    [switch]$Lan,
    [string]$Bind = '',
    [string]$Domain = '',
    [switch]$Check,
    [switch]$NoStart,
    [switch]$NoDocker,
    [ValidateRange(1, 3600)][int]$TimeoutSec = 180
)
if (-not $NoDocker -and (Get-Command docker -ErrorAction SilentlyContinue)) {
    & (Join-Path $PSScriptRoot 'docker-install.ps1') -Port $Port -Lan:$Lan -Bind $Bind -Domain $Domain -Check:$Check -NoStart:$NoStart -TimeoutSec $TimeoutSec
    exit $LASTEXITCODE
}
. (Join-Path $PSScriptRoot 'install-common.ps1')

Push-Location $root
try {
    Write-Host '== TALVIX: Installation ohne Docker =='
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw 'Weder Docker noch Go gefunden. Eines davon installieren: docs\INSTALLATION.md, Voraussetzungen.'
    }
    if ($Lan -or $Bind) { throw '-Lan und -Bind gibt es nur mit Docker. Ohne Docker legt TALVIX_HTTP_ADDR in server\.env die Adresse fest.' }
    if ($Domain) { throw '-Domain gibt es nur mit Docker. Ohne Docker einen eigenen TLS-Proxy vorschalten.' }
    $cfg = Read-EnvFile
    $new = [ordered]@{}
    if ($Port) { $new.TALVIX_HTTP_ADDR = ":$Port" } elseif (-not $cfg.TALVIX_HTTP_ADDR) { $new.TALVIX_HTTP_ADDR = ':8080' }
    $addr = if ($new.TALVIX_HTTP_ADDR) { $new.TALVIX_HTTP_ADDR } else { $cfg.TALVIX_HTTP_ADDR }
    $listenPort = [int]($addr -replace '^.*:', '')
    $dsnMissing = -not $cfg.TALVIX_DB_DSN -or $cfg.TALVIX_DB_DSN -match 'CHANGE_ME|@postgres:'
    $dsnHint = "In server\.env fehlt TALVIX_DB_DSN mit der Adresse der PostgreSQL-Datenbank.`n  Anleitung: docs\INSTALLATION.md, Weg B."
    if ($dsnMissing -and -not $NoStart) { throw $dsnHint }
    if (-not $NoStart -and (Test-PortUsed $listenPort)) { throw "Port $listenPort ist belegt. Laufenden Server beenden oder -Port angeben." }
    if ($Check) { Write-Host 'Prüfung bestanden, nichts geändert.'; exit 0 }

    foreach ($key in 'TALVIX_MFA_SECRET', 'TALVIX_BOOTSTRAP_PASSWORD') {
        if (Test-Missing $cfg $key) { $new[$key] = New-Secret; Write-Host "Secret erzeugt: $key" }
    }
    $defaults = [ordered]@{
        TALVIX_LOG_LEVEL = 'info'; TALVIX_SESSION_TTL = '8h'; TALVIX_BCRYPT_COST = '12'; TALVIX_PASSWORD_MIN_LENGTH = '8'
        TALVIX_BOOTSTRAP_TENANT = 'DEMO'; TALVIX_BOOTSTRAP_USERNAME = 'admin'
    }
    foreach ($key in $defaults.Keys) { if (-not $cfg[$key]) { $new[$key] = $defaults[$key] } }
    # /app/... stammt aus einer früheren Docker-Installation
    if (-not $cfg.TALVIX_MIGRATIONS_DIR -or $cfg.TALVIX_MIGRATIONS_DIR -like '/app/*') { $new.TALVIX_MIGRATIONS_DIR = 'db/migrations' }
    Set-EnvValues $new
    if ($NoStart) {
        if ($dsnMissing) { Write-Warning $dsnHint }
        Write-Host 'Vorbereitet, nicht gestartet (-NoStart).'
        exit 0
    }

    $cfg = Read-EnvFile
    foreach ($key in $cfg.Keys) { Set-Item "Env:$key" $cfg[$key] }
    Write-Host 'Baue den Server ...'
    go build -o talvix-server.exe ./cmd/server
    if ($LASTEXITCODE -ne 0) { throw 'Go-Build fehlgeschlagen (Meldung oben).' }
    Write-Host 'Lege Tabellen, Mandant und ersten Benutzer an ...'
    & .\talvix-server.exe bootstrap
    if ($LASTEXITCODE -ne 0) { throw 'Anlegen des ersten Benutzers fehlgeschlagen (Meldung oben).' }
    $p = Start-Process -FilePath .\talvix-server.exe -ArgumentList 'serve' -WorkingDirectory (Get-Location) `
        -RedirectStandardOutput server-dev.log -RedirectStandardError server-dev.err.log -PassThru
    $p.Id | Set-Content (Join-Path $env:TEMP 'sapops-server.pid') # von update.ps1 gelesen
    Write-Host "Server läuft im Hintergrund, Prozess $($p.Id) (Stopp: Stop-Process -Id $($p.Id))"
    if (-not (Wait-Ready "http://127.0.0.1:$listenPort/readyz" $TimeoutSec)) {
        throw "Der Server war nach $TimeoutSec s nicht bereit. Protokoll: server\server-dev.err.log"
    }
    Write-Summary "http://localhost:$listenPort" $cfg
    exit 0
} catch {
    Write-Host "FEHLER: $($_.Exception.Message)" -ForegroundColor Red
    exit 1
} finally { Pop-Location }
