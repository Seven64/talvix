# Optional: Talvix-Server als Windows-Dienst installieren (ohne Docker).
# Voraussetzungen: Admin-Rechte, server\talvix-server.exe gebaut, server\.env gesetzt.
# Der Dienst startet `talvix-server.exe serve`; Umgebungswerte kommen aus server\.env
# (werden in die Dienst-Registry eingetragen — Datei daher vor Zugriffen schützen!).
$ErrorActionPreference = 'Stop'
$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $isAdmin) { throw 'Bitte PowerShell als Administrator ausführen.' }

$root = Split-Path -Parent $PSScriptRoot
$exe = Join-Path $root 'talvix-server.exe'
$envFile = Join-Path $root '.env'
if (-not (Test-Path $exe)) { throw "Binary fehlt: $exe - erst bauen: cd server; go build -o talvix-server.exe ./cmd/server" }
if (-not (Test-Path $envFile)) { throw "Konfiguration fehlt: $envFile - erst server\scripts\install.ps1 ausführen (ohne Start -NoStart)." }

$existing = Get-Service TALVIXServer -ErrorAction SilentlyContinue
if ($existing) {
    Write-Host 'Dienst existiert bereits — stoppe und entferne ihn.'
    Stop-Service TALVIXServer -Force -ErrorAction SilentlyContinue
    sc.exe delete TALVIXServer | Out-Null
}
& sc.exe create TALVIXServer binPath= "`"$exe`" serve" start= auto DisplayName= "TALVIX ERP Server"
if ($LASTEXITCODE -ne 0) { throw 'sc.exe create fehlgeschlagen' }

# Umgebungswerte aus server\.env in die Dienst-Registry schreiben
$regPath = 'HKLM:\SYSTEM\CurrentControlSet\Services\TALVIXServer'
$envLines = Get-Content $envFile | Where-Object { $_ -match '^[^#=]+=' }
# Arbeitsverzeichnis über Environment-Variable setzen (Migrations-Pfad relativ)
$envLines += "TALVIX_MIGRATIONS_DIR=$root\db\migrations"
New-ItemProperty -Path $regPath -Name Environment -Value $envLines -PropertyType MultiString -Force | Out-Null
& sc.exe failure TALVIXServer reset= 86400 actions= restart/60000/restart/60000/restart/60000 | Out-Null
& sc.exe description TALVIXServer "TALVIX ERP Server (Go, PostgreSQL-Backend)" | Out-Null

Write-Host 'Dienst installiert. Starten mit: Start-Service TALVIXServer'
Write-Host 'Status: sc.exe query TALVIXServer | Deinstallieren: server\scripts\install-service.ps1 -Uninstall (prüfen) bzw. sc.exe delete TALVIXServer'
