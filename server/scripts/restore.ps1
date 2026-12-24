# Datenbank aus einem Backup wiederherstellen (ueberschreibt die DB!).
# Alles oder nichts: laeuft in einer Transaktion. Server vorher stoppen.
param([Parameter(Mandatory = $true)][string]$File, [switch]$Force)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
if (-not (Test-Path $File)) { throw "Datei nicht gefunden: $File" }
$File = (Resolve-Path $File).Path
if (-not $Force) {
    $answer = Read-Host "DB WIRD UEBERSCHRIEBEN mit $File - fortfahren? (j/N)"
    if ($answer -ne 'j' -and $answer -ne 'J' -and $answer -ne 'y') { Write-Host 'Abgebrochen.'; return }
}
$restoreArgs = @('--clean', '--if-exists', '--exit-on-error', '--single-transaction')
# Aeltere Klartext-Backups (.sql) lassen sich nur in eine leere Datenbank einspielen.
$isSql = $File -like '*.sql'
if (Get-Command docker -ErrorAction SilentlyContinue) {
    Push-Location $root
    try {
        $compose = @('compose')
        if (Test-Path '.env') { $compose += @('--env-file', '.env') }
        docker @compose stop server
        docker @compose cp $File postgres:/tmp/talvix.restore
        if ($LASTEXITCODE -ne 0) { throw 'Kopieren des Backups fehlgeschlagen' }
        if ($isSql) {
            docker @compose exec -T postgres sh -c 'psql -v ON_ERROR_STOP=1 --single-transaction -q -U $POSTGRES_USER -d talvix -f /tmp/talvix.restore'
        } else {
            docker @compose exec -T postgres sh -c "pg_restore $restoreArgs -U `$POSTGRES_USER -d talvix /tmp/talvix.restore"
        }
        if ($LASTEXITCODE -ne 0) { throw 'Restore (Docker) fehlgeschlagen - Datenbank unveraendert, Server ist gestoppt' }
        docker @compose exec -T postgres rm -f /tmp/talvix.restore
        docker @compose start server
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
    $bin = 'C:\Program Files\PostgreSQL\17\bin\'
    if (-not (Test-Path $bin)) { $bin = '' }
    if ($isSql) {
        & "${bin}psql" -v ON_ERROR_STOP=1 --single-transaction -q -d $dsn -f $File
    } else {
        & "${bin}pg_restore" @restoreArgs -d $dsn $File
    }
    if ($LASTEXITCODE -ne 0) { throw 'Restore fehlgeschlagen - Datenbank unveraendert' }
}
Write-Host 'Restore abgeschlossen. Server neu starten.'
