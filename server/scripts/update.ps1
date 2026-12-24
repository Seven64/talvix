# Talvix-Update: Server neu bauen und (Docker) neu starten bzw. (lokal) Binary ersetzen.
# Vorher automatisch ein Backup unter backups/ erzeugen.
param([switch]$SkipBackup)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
if (-not $SkipBackup) {
    & (Join-Path $PSScriptRoot 'backup.ps1')
}
if (Get-Command docker -ErrorAction SilentlyContinue) {
    Push-Location $root
    try {
        # Ohne --env-file startet der Server mit dem Standardpasswort und ohne MFA-Secret.
        $compose = @('compose')
        if (Test-Path '.env') { $compose += @('--env-file', '.env') }
        docker @compose build server
        if ($LASTEXITCODE -ne 0) { throw 'Docker-Build fehlgeschlagen' }
        docker @compose up -d server
        if ($LASTEXITCODE -ne 0) { throw 'Server-Neustart fehlgeschlagen' }
    } finally { Pop-Location }
    Write-Host 'Docker-Update abgeschlossen (Migrationen laufen beim Serverstart).'
} elseif (Get-Command go -ErrorAction SilentlyContinue) {
    Push-Location $root
    try {
        # Erst bauen: schlaegt der Build fehl, laeuft der alte Server weiter.
        go build -o talvix-server.new.exe ./cmd/server
        if ($LASTEXITCODE -ne 0) { throw 'Go-Build fehlgeschlagen' }
        # Laufenden Dev-Server (PID-Datei) stoppen, Binary ersetzen, neu starten
        $pidFile = Join-Path $env:TEMP 'sapops-server.pid'
        if (Test-Path $pidFile) {
            $oldPid = Get-Content $pidFile
            # PIDs werden wiederverwendet: nur beenden, wenn es wirklich der Server ist
            $old = Get-Process -Id $oldPid -ErrorAction SilentlyContinue
            if ($old -and $old.ProcessName -eq 'talvix-server') {
                Stop-Process -Id $oldPid -Force
                $old.WaitForExit(10000) | Out-Null
            }
        }
        Move-Item -Force talvix-server.new.exe talvix-server.exe
        $envFile = Join-Path $root '.env'
        if (Test-Path $envFile) {
            Get-Content $envFile | ForEach-Object {
                if ($_ -match '^(?<k>[^=]+)=(?<v>.*)$') { Set-Item -Path "Env:$($Matches.k)" -Value $Matches.v }
            }
        }
        $p = Start-Process -FilePath .\talvix-server.exe -ArgumentList 'serve' -WorkingDirectory (Get-Location) `
            -RedirectStandardOutput server-dev.log -RedirectStandardError server-dev.err.log -PassThru
        $p.Id | Set-Content $pidFile
        Write-Host "Server neu gestartet (PID $($p.Id))."
    } finally { Pop-Location }
} else {
    throw 'Weder Docker noch Go gefunden.'
}
