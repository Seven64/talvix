# Datenbank-Backup (pg_dump, Custom-Format) nach backups/talvix-YYYYMMDD-HHmmss.dump
# Braucht eine Rolle, die RLS umgehen darf (Docker: postgres; sonst TALVIX_DB_ADMIN_DSN).
param([string]$OutDir = '')
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
if (-not $OutDir) { $OutDir = Join-Path $root 'backups' }
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$file = Join-Path $OutDir ("talvix-{0}.dump" -f (Get-Date -Format 'yyyyMMdd-HHmmss'))
$tmp = "$file.part"

# pg_dump schreibt die Datei selbst: Eine PowerShell-Pipeline wuerde Umlaute zerstoeren.
try {
    if (Get-Command docker -ErrorAction SilentlyContinue) {
        Push-Location $root
        try {
            docker compose exec -T postgres sh -c 'pg_dump -U $POSTGRES_USER -Fc -f /tmp/talvix.dump talvix'
            if ($LASTEXITCODE -ne 0) { throw 'pg_dump (Docker) fehlgeschlagen' }
            docker compose cp postgres:/tmp/talvix.dump $tmp
            if ($LASTEXITCODE -ne 0) { throw 'Kopieren des Backups fehlgeschlagen' }
            docker compose exec -T postgres rm -f /tmp/talvix.dump
        } finally { Pop-Location }
    } else {
        $dsn = $env:TALVIX_DB_ADMIN_DSN
        if (-not $dsn) {
            $envLines = Get-Content (Join-Path $root '.env')
            foreach ($key in 'TALVIX_DB_ADMIN_DSN', 'TALVIX_DB_DSN') {
                if (-not $dsn) { $dsn = ($envLines | Where-Object { $_ -like "$key=*" } | Select-Object -First 1) -replace "^$key=", '' }
            }
        }
        if (-not $dsn) { throw 'TALVIX_DB_DSN nicht gefunden (server/.env)' }
        $pgDump = 'pg_dump'
        $candidate = 'C:\Program Files\PostgreSQL\17\bin\pg_dump.exe'
        if (Test-Path $candidate) { $pgDump = $candidate }
        & $pgDump -Fc -f $tmp $dsn
        if ($LASTEXITCODE -ne 0) { throw "pg_dump fehlgeschlagen. Bei 'row-level security': TALVIX_DB_ADMIN_DSN setzen (s. docs/RUNBOOK.md)." }
    }
    Move-Item $tmp $file
} finally {
    if (Test-Path $tmp) { Remove-Item $tmp }
}
Write-Host "Backup erstellt: $file"
Write-Host 'Hinweis: server/.env separat sichern (Secrets sind nicht im Backup enthalten).'
