param([Parameter(Mandatory = $true)][string]$Token, [Parameter(Mandatory = $true)][string]$Password)
$ErrorActionPreference = 'Stop'
$body = @{ username = 'wstest_rest'; password = $Password; roles = @('VIEWER') } | ConvertTo-Json
$headers = @{ Authorization = "Bearer $Token" }
try {
    $result = Invoke-RestMethod -Method Post -Uri 'http://localhost:8080/api/v1/admin/users' -Headers $headers -ContentType 'application/json' -Body $body
    Write-Output "REST: OK - $($result.id)"
} catch {
    Write-Output "REST: ERROR - $($_.Exception.Message)"
    if ($_.ErrorDetails) { Write-Output $_.ErrorDetails.Message }
}