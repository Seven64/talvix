# Installiert den TALVIX-Server mit Docker Compose (Windows PowerShell 5.1 oder neuer).
# Wiederholbar: vorhandene Secrets und Daten bleiben erhalten. Installiert Docker nicht selbst.
#
#   server\scripts\docker-install.ps1                          Installation auf http://localhost:8080
#   server\scripts\docker-install.ps1 -Port 9090               anderer Port
#   server\scripts\docker-install.ps1 -Lan                     im ganzen Netz erreichbar, unverschlüsselt (wie -Bind 0.0.0.0)
#   server\scripts\docker-install.ps1 -Bind 192.168.1.50       nur auf dieser IPv4-Adresse; zurück mit -Bind 127.0.0.1
#   server\scripts\docker-install.ps1 -Domain erp.firma.de     zusätzlich HTTPS über Caddy (Ports 80 und 443)
#   server\scripts\docker-install.ps1 -Check                   nur prüfen, nichts ändern
#   server\scripts\docker-install.ps1 -NoStart                 prüfen und server\.env anlegen, nicht starten
param(
    [ValidateRange(0, 65535)][int]$Port = 0,
    [switch]$Lan,
    [string]$Bind = '',
    [string]$Domain = '',
    [switch]$Check,
    [switch]$NoStart,
    [ValidateRange(1, 3600)][int]$TimeoutSec = 180
)
. (Join-Path $PSScriptRoot 'install-common.ps1')

$oldVolumeHint = @"
Das vorhandene Datenbank-Volume stammt von einem alten Stand: Die Rolle talvix ist dort
  Superuser und umgeht die Mandantentrennung. Der Server startet damit nicht.
  Die Daten sind unverändert. Umstellung: docs\RUNBOOK.md, Abschnitt 3 (Datenbankrolle).
"@

# Liefert 'ok', 'superuser' oder 'unbekannt' (Datenbank antwortet nicht).
function Get-RoleState([string[]]$compose) {
    $sql = "SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname='talvix'"
    $r = Invoke-DockerQuiet ($compose + @('exec', '-T', 'postgres', 'psql', '-U', 'talvix', '-d', 'talvix', '-tAc', $sql))
    switch ("$r".Trim()) { 't' { return 'superuser' } 'f' { return 'ok' } default { return 'unbekannt' } }
}

$bootstrapKeys = 'TALVIX_BOOTSTRAP_TENANT', 'TALVIX_BOOTSTRAP_USERNAME', 'TALVIX_BOOTSTRAP_PASSWORD'
Push-Location $root
try {
    Write-Host '== TALVIX: Installation mit Docker =='
    if ($Lan) {
        if ($Bind -and $Bind -ne '0.0.0.0') { throw "-Lan bedeutet -Bind 0.0.0.0 und passt nicht zu -Bind $Bind. Nur einen der Schalter angeben." }
        $Bind = '0.0.0.0'
    }
    Assert-Docker
    Write-Host 'Docker und Docker Compose: bereit'

    $cfg = Read-EnvFile
    if (-not $Port) { $Port = if ($cfg.TALVIX_PORT) { [int]$cfg.TALVIX_PORT } else { 8080 } }
    if (-not $Domain -and $cfg.TALVIX_DOMAIN -and $cfg.TALVIX_DOMAIN -ne 'localhost') { $Domain = $cfg.TALVIX_DOMAIN }
    if ($Domain -and $Domain -notmatch '^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$') {
        throw "Ungültige Domain '$Domain'. Nur den Namen angeben, zum Beispiel erp.firma.de (ohne https://)."
    }
    # Typ nötig: Ein einzelnes Argument (ohne server\.env) käme sonst als Text statt als Liste an.
    [string[]]$compose = Get-ComposeArgs ([bool]$Domain)
    # Reihenfolge: Schalter, server\.env, Variable der Sitzung, Standard
    $saveBind = [bool]$Bind
    if (-not $Bind) { $Bind = if ($cfg.TALVIX_BIND) { $cfg.TALVIX_BIND } elseif ($env:TALVIX_BIND) { $env:TALVIX_BIND } else { '127.0.0.1' } }
    if (-not (Test-IPv4 $Bind)) {
        throw "Ungültige Adresse '$Bind' (-Bind oder TALVIX_BIND). Erwartet wird eine IPv4-Adresse,`n  zum Beispiel 0.0.0.0, 192.168.1.50 oder 127.0.0.1 (nicht localhost)."
    }
    $url = "http://$(if ($Bind -in '0.0.0.0', '127.0.0.1') { 'localhost' } else { $Bind }):$Port"
    $readyHost = if ($Bind -eq '0.0.0.0') { '127.0.0.1' } else { $Bind }
    $netUrl = if ($Bind -like '127.*') { '' } elseif ($Bind -eq '0.0.0.0') { "http://<IP dieses Rechners>:$Port" } else { $url }
    $volume = Get-DataVolume $compose
    $volumeExists = Test-Volume $volume
    $problems = @()

    # Ein vorhandenes Volume behält das Passwort, mit dem es angelegt wurde.
    if ($volumeExists -and (Test-Missing $cfg 'POSTGRES_PASSWORD')) {
        $problems += "Das Volume $volume enthält schon eine Datenbank, aber in server\.env fehlt POSTGRES_PASSWORD.`n  Das bisherige Passwort dort eintragen (ohne server\.env gestartet war es: talvix)."
    } elseif (-not (Test-Missing $cfg 'POSTGRES_PASSWORD') -and $cfg.POSTGRES_PASSWORD -notmatch '^[A-Za-z0-9._~-]+$') {
        $problems += 'POSTGRES_PASSWORD darf nur Buchstaben, Ziffern und . _ ~ - enthalten (es ist Teil einer Verbindungsadresse).'
    }

    # Ports: belegt ist in Ordnung, wenn der eigene Container dort schon lauscht.
    $dbPort = if ($cfg.TALVIX_DB_PORT) { [int]$cfg.TALVIX_DB_PORT } else { 5432 }
    $redisPort = if ($cfg.TALVIX_REDIS_PORT) { [int]$cfg.TALVIX_REDIS_PORT } else { 6379 }
    $ports = @(
        @('server', 8080, $Port, 'anderen Port wählen: -Port 9090'),
        @('postgres', 5432, $dbPort, 'anderen Port in server\.env eintragen: TALVIX_DB_PORT=15432'),
        @('redis', 6379, $redisPort, 'anderen Port in server\.env eintragen: TALVIX_REDIS_PORT=16379')
    )
    if ($Domain) {
        $ports += , @('proxy', 80, 80, 'für HTTPS muss Port 80 frei sein, das andere Programm beenden')
        $ports += , @('proxy', 443, 443, 'für HTTPS muss Port 443 frei sein, das andere Programm beenden')
    }
    foreach ($p in $ports) {
        if (-not (Test-PortUsed $p[2])) { continue }
        $own = Invoke-DockerQuiet ($compose + @('port', $p[0], "$($p[1])"))
        if ("$own" -notmatch ":$($p[2])(\s|$)") { $problems += "Port $($p[2]) ($($p[0])) ist belegt: $($p[3])" }
    }

    # Läuft die Datenbank schon, lässt sich die Rolle ohne Eingriff prüfen.
    $role = if ($volumeExists) { Get-RoleState $compose } else { 'ok' }
    if ($role -eq 'superuser') { $problems += $oldVolumeHint }
    if ($problems) { throw ($problems -join "`nFEHLER: ") }

    Write-Host "Ports: frei oder von TALVIX selbst belegt (Server: ${Bind}:$Port)"
    Write-Host "Datenbank-Volume: $(if ($volumeExists) { "$volume vorhanden, Daten bleiben erhalten" } else { "$volume wird neu angelegt" })"
    if ($netUrl) {
        Write-Host @"
ACHTUNG: Der Server ist damit im Netz erreichbar (${Bind}:$Port), und zwar unverschlüsselt (HTTP).
  - Passwörter und Daten sind im Netz im Klartext lesbar: nur im eigenen, vertrauenswürdigen Netz nutzen.
  - Nie ins Internet: keine Portweiterleitung, kein Rechner mit öffentlicher IP.
    Auf Linux umgehen von Docker veröffentlichte Ports die Firewall ufw.
  - Die Desktop-App erlaubt http nur zu localhost. Von anderen Rechnern aus den Browser nutzen.
  - Verschlüsselt: -Bind 127.0.0.1 -Domain <IP dieses Rechners>, oder ein SSH-Tunnel.
  - Zurück auf nur diesen Rechner: -Bind 127.0.0.1
"@ -ForegroundColor Yellow
    }
    if ($Check) {
        if ($role -eq 'unbekannt') { Write-Host 'Hinweis: Die Datenbank läuft nicht. Ihre Rolle wird erst bei der Installation geprüft.' }
        Write-Host 'Prüfung bestanden, nichts geändert.'
        exit 0
    }

    $new = [ordered]@{}
    $secrets = @('POSTGRES_PASSWORD', 'TALVIX_MFA_SECRET', 'TALVIX_BOOTSTRAP_PASSWORD')
    if ($Domain -or $netUrl) { $secrets += 'TALVIX_METRICS_TOKEN' } # /metrics wäre sonst im Netz offen
    foreach ($key in $secrets) {
        if (Test-Missing $cfg $key) { $new[$key] = New-Secret; Write-Host "Secret erzeugt: $key" }
    }
    if (-not $cfg.TALVIX_BOOTSTRAP_TENANT) { $new.TALVIX_BOOTSTRAP_TENANT = 'DEMO' }
    if (-not $cfg.TALVIX_BOOTSTRAP_USERNAME) { $new.TALVIX_BOOTSTRAP_USERNAME = 'admin' }
    if ("$Port" -ne $cfg.TALVIX_PORT) { $new.TALVIX_PORT = "$Port" }
    if ($saveBind -and $Bind -ne $cfg.TALVIX_BIND) { $new.TALVIX_BIND = $Bind }
    if ($Domain) {
        if ($Domain -ne $cfg.TALVIX_DOMAIN) { $new.TALVIX_DOMAIN = $Domain }
        # Netz der Compose-Container, sonst zählt das Rate-Limit alle Clients als eine Adresse
        if (-not $cfg.TALVIX_TRUSTED_PROXIES) { $new.TALVIX_TRUSTED_PROXIES = '172.16.0.0/12' }
    }
    Set-EnvValues $new
    $cfg = Read-EnvFile
    $compose = Get-ComposeArgs ([bool]$Domain)
    if ($NoStart) { Write-Host 'Vorbereitet, nicht gestartet (-NoStart).'; exit 0 }

    if ($role -eq 'unbekannt') {
        Write-Host 'Prüfe die Datenbankrolle im vorhandenen Volume ...'
        & docker @compose up -d postgres
        if ($LASTEXITCODE -ne 0) { throw 'Der Datenbank-Container startet nicht (Meldung oben).' }
        $clock = [Diagnostics.Stopwatch]::StartNew()
        while (($role = Get-RoleState $compose) -eq 'unbekannt' -and $clock.Elapsed.TotalSeconds -lt $TimeoutSec) { Start-Sleep -Seconds 1 }
        if ($role -ne 'ok') {
            $null = Invoke-DockerQuiet ($compose + @('stop', 'postgres'))
            if ($role -eq 'superuser') { throw $oldVolumeHint }
            throw "Die Datenbank im Volume $volume antwortet nicht. Protokoll: docker compose -f server/docker-compose.yml logs postgres"
        }
    }

    Write-Host 'Baue und starte die Container (beim ersten Mal mehrere Minuten) ...'
    & docker @compose up --build -d
    if ($LASTEXITCODE -ne 0) { throw "'docker compose up' ist fehlgeschlagen (Meldung oben)." }

    if (-not (Wait-Ready "http://${readyHost}:$Port/readyz" $TimeoutSec)) {
        Write-Host '--- Letzte Meldungen des Servers ---'
        & docker @compose logs --tail 30 server
        throw "Der Server war nach $TimeoutSec s nicht bereit. Die Container laufen weiter.`n  Ursache suchen: docs\RUNBOOK.md, Abschnitt 2. Danach dieses Skript erneut ausführen."
    }

    Write-Host 'Lege Mandant und ersten Benutzer an ...'
    # Nur den Namen der Variablen übergeben: Das Passwort steht so in keiner Befehlszeile.
    foreach ($key in $bootstrapKeys) { Set-Item "Env:$key" $cfg[$key] }
    & docker @compose exec -T -e TALVIX_BOOTSTRAP_TENANT -e TALVIX_BOOTSTRAP_USERNAME -e TALVIX_BOOTSTRAP_PASSWORD server /app/server bootstrap
    if ($LASTEXITCODE -ne 0) { throw 'Anlegen des ersten Benutzers fehlgeschlagen (Meldung oben).' }

    Write-Summary $(if ($Domain) { "https://$Domain" } else { $url }) $cfg $netUrl
    if ($Domain) { Write-Host "Geräte:     http://$Domain/zertifikat/ (nur nötig ohne öffentliche Domain: Zertifikat einmal installieren)" }
    exit 0
} catch {
    Write-Host "FEHLER: $($_.Exception.Message)" -ForegroundColor Red
    exit 1
} finally {
    foreach ($key in $bootstrapKeys) { Remove-Item "Env:$key" -ErrorAction SilentlyContinue }
    Pop-Location
}
