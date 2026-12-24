# Lädt das Electron-Binary zur installierten Paketversion.
# Seit Electron 42 gibt es kein Postinstall mehr; das Paket bringt dafür install.js mit
# (Download von GitHub, geprüft gegen die mitgelieferten checksums.json). Idempotent.
$ErrorActionPreference = 'Stop'
$electron = Join-Path (Split-Path -Parent $PSScriptRoot) 'node_modules\electron'
if (-not (Test-Path (Join-Path $electron 'install.js'))) {
    Write-Host '[setup-electron] Electron-Paket fehlt, erst "pnpm install" im Projektordner starten.'
    exit 1
}
node (Join-Path $electron 'install.js')
if ($LASTEXITCODE -ne 0) { throw '[setup-electron] Download fehlgeschlagen' }
$version = (Get-Content (Join-Path $electron 'dist\version') -Raw).Trim()
Write-Host "[setup-electron] Electron $version bereit"
