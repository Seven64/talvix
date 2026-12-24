param([string]$Tenant = 'DEMO', [string]$Username = 'admin', [string]$Password)
$ErrorActionPreference = 'Stop'
$body = @{ tenant = $Tenant; username = $Username; password = $Password } | ConvertTo-Json
$response = Invoke-RestMethod -Method Post -Uri 'http://localhost:8080/api/v1/auth/login' -ContentType 'application/json' -Body $body
Write-Output $response.token