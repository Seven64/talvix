# Gemeinsame Funktionen für install.ps1, docker-install.ps1 und uninstall-docker.ps1.
# Wird per Dot-Sourcing geladen, nicht direkt starten.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$root = Split-Path -Parent $PSScriptRoot
$envFile = Join-Path $root '.env'

function New-Secret {
    $b = New-Object byte[] 24
    [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b)
    ($b | ForEach-Object { $_.ToString('x2') }) -join ''
}

# Liest server/.env wie Docker Compose: letzter Eintrag zählt, Anführungszeichen
# und Kommentare hinter dem Wert gehören nicht zum Wert.
function Read-EnvFile {
    $h = @{}
    if (Test-Path $envFile) {
        foreach ($line in [IO.File]::ReadAllLines($envFile)) {
            if ($line -notmatch '^\s*([A-Za-z_][A-Za-z0-9_]*)=(.*)$') { continue }
            $key = $Matches[1]; $value = $Matches[2].Trim()
            if ($value -match '^"(.*)"' -or $value -match "^'(.*)'") { $value = $Matches[1] }
            else { $value = $value -replace '(^|\s+)#.*$', '' }
            $h[$key] = $value
        }
    }
    return $h
}

# Setzt einzelne Werte; alle anderen Zeilen (auch Kommentare) bleiben unverändert.
function Set-EnvValues([System.Collections.IDictionary]$values) {
    if ($values.Count -eq 0) { return }
    $isNew = -not (Test-Path $envFile)
    $lines = New-Object System.Collections.Generic.List[string]
    if (-not $isNew) { $lines.AddRange([string[]][IO.File]::ReadAllLines($envFile)) }
    foreach ($key in $values.Keys) {
        $found = $false
        for ($i = 0; $i -lt $lines.Count; $i++) {
            if ($lines[$i] -match "^\s*$key=") { $lines[$i] = "$key=$($values[$key])"; $found = $true }
        }
        if (-not $found) { $lines.Add("$key=$($values[$key])") }
    }
    if ($isNew) {
        # Zugriff vor dem Schreiben einschränken: Benutzer, SYSTEM, Administratoren
        [IO.File]::WriteAllText($envFile, '')
        $sid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
        & icacls.exe $envFile /inheritance:r /grant:r "*${sid}:F" '*S-1-5-18:F' '*S-1-5-32-544:F' | Out-Null
        if ($LASTEXITCODE -ne 0) { Write-Warning "Zugriffsrechte von $envFile konnten nicht eingeschränkt werden." }
    }
    [IO.File]::WriteAllLines($envFile, $lines, (New-Object Text.UTF8Encoding $false))
    Write-Host "Konfiguration geschrieben: $envFile"
}

# Fehlt der Wert oder steht dort noch der Platzhalter aus .env.example?
function Test-Missing($cfg, [string]$key) {
    return [string]::IsNullOrWhiteSpace($cfg[$key]) -or $cfg[$key] -like 'CHANGE_ME*'
}

# IPv4-Adresse ohne führende Nullen (die lehnt Docker ab).
function Test-IPv4([string]$address) {
    $o = '(25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])'
    return $address -match "^$o(\.$o){3}\z"
}

function Test-PortUsed([int]$port) {
    $listeners = [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners()
    return [bool]($listeners | Where-Object { $_.Port -eq $port })
}

# Wartet, bis der Server samt Datenbank bereit ist (/readyz liefert 200).
function Wait-Ready([string]$url, [int]$timeoutSec) {
    Write-Host "Warte auf $url (höchstens $timeoutSec s) ..."
    $clock = [Diagnostics.Stopwatch]::StartNew()
    while ($clock.Elapsed.TotalSeconds -lt $timeoutSec) {
        try {
            # Ohne Proxy: Für eine IP im eigenen Netz gilt sonst der Systemproxy.
            $request = [Net.WebRequest]::Create($url)
            $request.Proxy = $null
            $request.Timeout = 3000
            $response = $request.GetResponse()
            $status = [int]$response.StatusCode
            $response.Close()
            if ($status -eq 200) { return $true }
        } catch { Write-Verbose $_.Exception.Message }
        Start-Sleep -Seconds 1
    }
    return $false
}

function Write-Summary([string]$url, $cfg, [string]$netUrl = '') {
    Write-Host ''
    Write-Host '== Fertig =='
    Write-Host "Adresse:    $url"
    if ($netUrl -and $netUrl -ne $url) { Write-Host "Im Netz:    $netUrl (unverschlüsselt, siehe ACHTUNG oben)" }
    Write-Host "Mandant:    $($cfg.TALVIX_BOOTSTRAP_TENANT)"
    Write-Host "Benutzer:   $($cfg.TALVIX_BOOTSTRAP_USERNAME)"
    Write-Host "Passwort:   steht in $envFile, Eintrag TALVIX_BOOTSTRAP_PASSWORD"
    Write-Host '            (gilt für die erste Anlage; ein später geändertes Passwort bleibt gültig)'
    Write-Host 'Weiter mit: docs\INSTALLATION.md, Abschnitt Erste Anmeldung'
}

# ---------- Docker ----------

# Führt docker aus, unterdrückt Fehlertext und merkt sich den Exit-Code. Windows
# PowerShell 5.1 macht aus umgeleitetem stderr sonst einen Abbruch.
function Invoke-DockerQuiet([string[]]$arguments) {
    $ErrorActionPreference = 'Continue'
    $out = & docker @arguments 2>$null
    $script:dockerExit = $LASTEXITCODE
    return $out
}

function Assert-Docker {
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
        throw "Docker ist nicht installiert.`n  Docker Desktop laden: https://docs.docker.com/desktop/setup/install/windows-install/`n  Danach Docker Desktop starten und dieses Skript erneut ausführen."
    }
    $os = Invoke-DockerQuiet @('info', '--format', '{{.OSType}}')
    if ($script:dockerExit -ne 0 -or -not $os) {
        throw "Docker ist installiert, aber der Docker-Dienst antwortet nicht.`n  Docker Desktop starten und warten, bis es 'Engine running' meldet.`n  Prüfen mit: docker info"
    }
    if ("$os".Trim() -ne 'linux') {
        throw "Docker läuft im Modus für Windows-Container, TALVIX braucht Linux-Container.`n  Rechtsklick auf das Docker-Symbol in der Taskleiste, 'Switch to Linux containers' wählen."
    }
    $null = Invoke-DockerQuiet @('compose', 'version')
    if ($script:dockerExit -ne 0) {
        throw "Docker Compose V2 fehlt ('docker compose version' schlägt fehl).`n  Docker Desktop aktualisieren: Compose ist dort enthalten."
    }
}

# Argumente für 'docker compose'. server/.env hat Vorrang vor gleichnamigen
# Variablen der Sitzung, die Compose sonst bevorzugt.
function Get-ComposeArgs([bool]$tls) {
    $a = @('compose')
    if (Test-Path $envFile) {
        $a += @('--env-file', '.env')
        foreach ($key in (Read-EnvFile).Keys) { Remove-Item "Env:$key" -ErrorAction SilentlyContinue }
    }
    if ($tls) { $a += @('--profile', 'tls') }
    return $a
}

function Get-DataVolume([string[]]$compose) {
    $config = Invoke-DockerQuiet ($compose + 'config')
    $name = $config | Where-Object { $_ -match '^name:\s*(\S+)' } | Select-Object -First 1
    if ($script:dockerExit -ne 0 -or -not $name) {
        throw "docker-compose.yml lässt sich nicht auswerten. Prüfen mit: docker compose config --quiet"
    }
    return ($name -replace '^name:\s*', '').Trim('"', "'", ' ') + '_pgdata'
}

function Test-Volume([string]$volume) {
    $null = Invoke-DockerQuiet @('volume', 'inspect', $volume)
    return $script:dockerExit -eq 0
}
