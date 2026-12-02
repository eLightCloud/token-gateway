#requires -Version 5.1
param([Parameter(Mandatory)][string]$Distribution)

$ErrorActionPreference = 'Stop'
$profilePath = '/root/.local/share/token-gateway-test/start-local-db'
try {
    $output = & wsl.exe -d $Distribution -u root -- $profilePath 2>$null
    if ($LASTEXITCODE -ne 0) { throw 'Profile failed.' }
    $profileData = ($output -join "`n") | ConvertFrom-Json
} catch {
    throw "Could not load the local PostgreSQL profile at $profilePath in $Distribution."
}
$uri = $null
if (![Uri]::TryCreate($profileData.SQL_DSN, [UriKind]::Absolute, [ref]$uri) -or
    $uri.Scheme -notin @('postgres', 'postgresql') -or !$uri.IsLoopback -or
    [string]::IsNullOrWhiteSpace($profileData.SESSION_SECRET)) {
    throw 'The WSL database profile must supply a loopback PostgreSQL URL and a session key.'
}
$backendSettings = @{ SQL_DSN = $profileData.SQL_DSN; SESSION_SECRET = $profileData.SESSION_SECRET }
foreach ($key in @('MFA_STORAGE_KEY', 'CRYPTO_SECRET', 'EMAIL_DELIVERY_STORAGE_KEY')) {
    if (![string]::IsNullOrWhiteSpace($profileData.$key)) { $backendSettings[$key] = $profileData.$key }
}
return $backendSettings
