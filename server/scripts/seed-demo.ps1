# Demo-Seed (NUR Dev, idempotent): Rollen/Berechtigungen per SQL, Demo-Benutzer per REST-API.
# Voraussetzungen: Server läuft, `server bootstrap` wurde ausgeführt (Mandant DEMO + Admin aus server/.env).
# Passwörter (Demo!) per Umgebungsvariable überschreibbar:
#   TALVIX_DEMO_CLERK_PASSWORD, TALVIX_DEMO_VIEWER_PASSWORD, TALVIX_DEMO_MANAGER_PASSWORD
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

# .env laden (server/.env, gitignored)
Get-Content "$root\.env" | ForEach-Object {
    if ($_ -match '^(?<k>[^=]+)=(?<v>.*)$') { Set-Item -Path "Env:$($Matches.k)" -Value $Matches.v }
}
# Seeds schreiben mandantenuebergreifend: Rolle mit SUPERUSER/BYPASSRLS noetig
$dsn = if ($env:TALVIX_DB_ADMIN_DSN) { $env:TALVIX_DB_ADMIN_DSN } else { $env:TALVIX_DB_DSN }

$psql = 'C:\Program Files\PostgreSQL\17\bin\psql.exe'
if (-not (Test-Path $psql)) { $psql = 'psql' }
$psqlArgs = @('-d', $dsn, '-v', 'ON_ERROR_STOP=1', '-q')

Write-Host '[seed] Berechtigungen FULL_ACCESS (Bestand-Seed) …'
& $psql @psqlArgs -f "$root\db\seeds\00001_permissions.sql"
if ($LASTEXITCODE -ne 0) { throw 'Seed 00001_permissions fehlgeschlagen' }

Write-Host '[seed] Demo-Rollen/Dictionary (seed-demo.sql) …'
& $psql @psqlArgs -f "$root\scripts\seed-demo.sql"
if ($LASTEXITCODE -ne 0) { throw 'Seed seed-demo.sql fehlgeschlagen' }

Write-Host '[seed] Login als Bootstrap-Admin …'
$loginBody = @{ tenant = $env:TALVIX_BOOTSTRAP_TENANT; username = $env:TALVIX_BOOTSTRAP_USERNAME; password = $env:TALVIX_BOOTSTRAP_PASSWORD } | ConvertTo-Json
$login = Invoke-RestMethod -Method Post -Uri 'http://localhost:8080/api/v1/auth/login' -ContentType 'application/json' -Body $loginBody
$headers = @{ Authorization = "Bearer $($login.token)" }

function Or-Default($value, $fallback) { if ([string]::IsNullOrEmpty($value)) { return $fallback } return $value }

$users = @(
    @{ Username = 'demo';    Password = (Or-Default $env:TALVIX_DEMO_CLERK_PASSWORD 'demo-clerk-2026');    Roles = @('CASE_WORKER') },
    @{ Username = 'viewer';  Password = (Or-Default $env:TALVIX_DEMO_VIEWER_PASSWORD 'viewer-demo-2026');  Roles = @('VIEWER') },
    @{ Username = 'manager'; Password = (Or-Default $env:TALVIX_DEMO_MANAGER_PASSWORD 'manager-demo-2026'); Roles = @('FULL_ACCESS') }
)
foreach ($u in $users) {
    try {
        $body = @{ username = $u.Username; password = $u.Password; roles = $u.Roles } | ConvertTo-Json
        $null = Invoke-RestMethod -Method Post -Uri 'http://localhost:8080/api/v1/admin/users' -Headers $headers -ContentType 'application/json' -Body $body
        Write-Host "[seed] Benutzer erstellt: $($u.Username) ($($u.Roles -join ','))"
    } catch {
        # Idempotenz: Benutzer existiert bereits — Passwort-Login gegenprüfen
        try {
            $check = @{ tenant = $env:TALVIX_BOOTSTRAP_TENANT; username = $u.Username; password = $u.Password } | ConvertTo-Json
            $null = Invoke-RestMethod -Method Post -Uri 'http://localhost:8080/api/v1/auth/login' -ContentType 'application/json' -Body $check
            Write-Host "[seed] Benutzer existiert bereits (Login ok): $($u.Username)"
        } catch {
            Write-Warning "[seed] Benutzer $($u.Username): Anlage fehlgeschlagen und Login mit Demo-Passwort nicht möglich"
        }
    }
}
# Demo-Connector (CSV inline) — idempotent per Name
try {
    $existing = Invoke-RestMethod -Uri 'http://localhost:8080/api/v1/admin/connectors' -Headers $headers
    if (-not ($existing.connectors | Where-Object { $_.name -eq 'demo-csv' })) {
        $connBody = @{ connector_id = 'file_csv'; name = 'demo-csv'; config = @{ content = "id;name`n1;Alpha`n2;Beta"; delimiter = ';'; has_header = $true }; mapping = @{}; schedule_interval_minutes = 0; enabled = $true } | ConvertTo-Json -Depth 5
        $null = Invoke-RestMethod -Method Post -Uri 'http://localhost:8080/api/v1/admin/connectors' -Headers $headers -ContentType 'application/json' -Body $connBody
        Write-Host '[seed] Demo-Connector demo-csv angelegt (Dry-Run in der Verwaltung testen)'
    } else {
        Write-Host '[seed] Demo-Connector demo-csv existiert bereits'
    }
} catch {
    Write-Warning "[seed] Demo-Connector konnte nicht angelegt werden: $($_.Exception.Message)"
}
Write-Host '[seed] Beispiel-Systemliste: server\scripts\demo-systems.json (Import im Verbindungsdialog)'
Write-Host '[seed] fertig.'
