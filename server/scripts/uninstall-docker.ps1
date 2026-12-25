# Entfernt die TALVIX-Container und das gebaute Server-Image. Die Daten bleiben erhalten.
#
#   server\scripts\uninstall-docker.ps1                Container entfernen, Datenbank behalten
#   server\scripts\uninstall-docker.ps1 -DeleteData    zusätzlich Datenbank und Zertifikate löschen (mit Rückfrage)
param([switch]$DeleteData)
. (Join-Path $PSScriptRoot 'install-common.ps1')

Push-Location $root
try {
    Assert-Docker
    $compose = Get-ComposeArgs $true # mit Profil tls, sonst bliebe der Proxy stehen
    $volume = Get-DataVolume $compose
    $down = @('down', '--rmi', 'local')
    if ($DeleteData) {
        Write-Host "ACHTUNG: Löscht die Datenbank (Volume $volume) und die TLS-Zertifikate endgültig."
        Write-Host "Auch Backups im Volume $($volume -replace '_pgdata$', '_backups') gehen verloren, vorher herauskopieren (docs/BACKUP.md)."
        Write-Host 'Ein Backup erstellt server\scripts\backup.ps1 (vorher, bei laufenden Containern).'
        if ((Read-Host 'Zum Löschen den Namen des Volumes eingeben') -cne $volume) {
            Write-Host 'Abgebrochen, nichts geändert.'
            exit 1
        }
        $down += '--volumes'
    }
    & docker @compose @down
    if ($LASTEXITCODE -ne 0) { throw "'docker compose down' ist fehlgeschlagen (Meldung oben)." }
    if ($DeleteData) {
        Write-Host "Container und Daten sind gelöscht. $envFile enthält noch die Secrets, bei Bedarf selbst löschen."
    } else {
        Write-Host "Container entfernt. Die Daten liegen weiter im Volume $volume, die Secrets in $envFile."
        Write-Host 'Beides zusammen aufbewahren. Erneut installieren: server\scripts\docker-install.ps1'
    }
    exit 0
} catch {
    Write-Host "FEHLER: $($_.Exception.Message)" -ForegroundColor Red
    exit 1
} finally { Pop-Location }
