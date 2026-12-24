#requires -Version 5.1

<#
.SYNOPSIS
Starts the Go API and Bun frontend on Windows. Press Ctrl+C to stop both.
.DESCRIPTION
By default Docker Compose starts PostgreSQL and leaves it running on exit.
Set START_DEPS=0 to use an existing database. Database settings and log
directories follow start.sh. Occupied ports are reported before startup.
.EXAMPLE
.\start.ps1
.EXAMPLE
.\start.ps1 -SQLite
Starts with the local SQLite database (SQLITE_PATH) without starting Docker.
.EXAMPLE
.\start.ps1 -Wsl
Starts the Windows development servers using the PostgreSQL copy in WSL.
The WSL profile at /root/.local/share/token-gateway-test/start-local-db
starts the database and supplies the local connection settings.
.EXAMPLE
.\start.ps1 -BackendPort 3202 -FrontendPort 3203 -BackendReadyTimeoutSeconds 600
#>
param(
    [ValidateRange(1, 65535)]
    [int]$BackendPort = $(if ($env:BACKEND_PORT) { $env:BACKEND_PORT } else { 3200 }),
    [ValidateRange(1, 65535)]
    [int]$FrontendPort = $(if ($env:FRONTEND_PORT) { $env:FRONTEND_PORT } else { 3201 }),
    [ValidateRange(1, 2147483647)]
    [int]$BackendReadyTimeoutSeconds = $(if ($env:BACKEND_READY_TIMEOUT_SECONDS) { $env:BACKEND_READY_TIMEOUT_SECONDS } else { 600 }),
    [switch]$SQLite,
    [switch]$Wsl,
    [string]$WslDistribution = 'vantage-ubuntu',
    [switch]$Help
)

if ($Help) {
    Get-Help $PSCommandPath -Detailed
    return
}

$ErrorActionPreference = 'Stop'
$backend = $null
$frontend = $null
$wslSession = $null

# Windows PowerShell jobs own their native process trees, including the
# server spawned by go run and the dev server spawned by bun.
$runService = {
    param($directory, $program, $arguments, $settings, $logFile)
    $ErrorActionPreference = 'Stop'
    Set-Location -LiteralPath $directory
    foreach ($key in $settings.Keys) {
        [Environment]::SetEnvironmentVariable($key, $settings[$key], 'Process')
    }

    $writer = [IO.StreamWriter]::new($logFile, $false)
    try {
        $writer.AutoFlush = $true
        # Windows PowerShell represents redirected native stderr as ErrorRecords.
        $ErrorActionPreference = 'Continue'
        & $program @arguments 2>&1 | ForEach-Object {
            $line = $_.ToString()
            $writer.WriteLine($line)
            $line
        }
        if ($LASTEXITCODE -ne 0) {
            throw "$program exited with code $LASTEXITCODE. See $logFile"
        }
    } finally {
        $writer.Dispose()
    }
}

Push-Location -LiteralPath $PSScriptRoot
try {
    if ($Wsl -and $SQLite) { throw 'Choose either -Wsl or -SQLite.' }
    $startDeps = !$Wsl -and !$SQLite -and (!$env:START_DEPS -or $env:START_DEPS -eq '1')
    $goCommand = 'go'
    if ($Wsl -and !(Get-Command go -CommandType Application -ErrorAction SilentlyContinue)) {
        $goCommand = Join-Path $env:LOCALAPPDATA 'codex-tools\go-1.26.10\bin\go.exe'
    }
    $commands = @($goCommand, 'bun')
    if ($Wsl) { $commands += 'wsl.exe' }
    if ($startDeps) { $commands += 'docker' }
    foreach ($command in $commands) {
        if (!(Get-Command $command -CommandType Application -ErrorAction SilentlyContinue)) {
            throw "Missing required command: $command. Install it and reopen PowerShell."
        }
    }

    if ($BackendPort -eq $FrontendPort) { throw 'Backend and frontend ports must differ.' }
    $listeners = [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners()
    foreach ($port in @($BackendPort, $FrontendPort)) {
        if ($listeners.Port -contains $port) {
            throw "Port $port is in use. Stop its listener or choose -BackendPort and -FrontendPort."
        }
    }

    $webDir = Join-Path $PSScriptRoot 'web'
    $distDir = Join-Path $webDir 'dist'
    $logDir = if ($env:LOG_ROOT) { $env:LOG_ROOT } else { 'logs/dev' }
    $appLogDir = if ($env:BACKEND_APP_LOG_DIR) { $env:BACKEND_APP_LOG_DIR } else { 'logs/backend' }
    New-Item -ItemType Directory -Path $distDir, $logDir, $appLogDir -Force | Out-Null
    $index = Join-Path $distDir 'index.html'
    if (!(Test-Path -LiteralPath $index) -or
        (Select-String -LiteralPath $index -Quiet -SimpleMatch -Pattern '<!-- start.sh dev redirect -->', '<body>use frontend dev server</body>')) {
        [IO.File]::WriteAllText($index, @"
<!doctype html>
<!-- start.sh dev redirect -->
<meta charset="UTF-8">
<title>Opening frontend dev server</title>
<script>const url = new URL(location.href); url.port = '$FrontendPort'; location.replace(url.href);</script>
"@)
    }
    if (!(Test-Path -LiteralPath (Join-Path $webDir 'node_modules'))) {
        Push-Location -LiteralPath $webDir
        try {
            & bun install
            if ($LASTEXITCODE -ne 0) { throw 'Frontend dependency installation failed.' }
        } finally {
            Pop-Location
        }
    }

    if ($startDeps) {
        & docker compose -f docker-compose.dev.yml up -d --wait --wait-timeout 60 postgres
        if ($LASTEXITCODE -ne 0) { throw 'Compose PostgreSQL failed to start. Check Docker Desktop.' }
    }
    # The server accepts "local" for SQLite. It also survives Windows
    # PowerShell 5.1, where setting an empty environment variable removes it.
    $backendEnv = @{
        SQLITE_PATH = if ($env:SQLITE_PATH) { $env:SQLITE_PATH } else { 'one-api.db?_busy_timeout=30000' }
        TZ = if ($env:TZ) { $env:TZ } else { 'Asia/Shanghai' }
        ERROR_LOG_ENABLED = if ($env:ERROR_LOG_ENABLED) { $env:ERROR_LOG_ENABLED } else { 'true' }
        BATCH_UPDATE_ENABLED = if ($env:BATCH_UPDATE_ENABLED) { $env:BATCH_UPDATE_ENABLED } else { 'true' }
        PORT = "$BackendPort"
    }
    if ($Wsl) {
        $wslProfile = Join-Path $PSScriptRoot 'scripts\local-wsl-postgres.ps1'
        $backendEnv += & $wslProfile -Distribution $WslDistribution
        $wslSession = Start-Job -FilePath (Join-Path $PSScriptRoot 'scripts\local-wsl-session.ps1') -ArgumentList $WslDistribution, $wslProfile
        $backendEnv += @{
            LOG_SQL_DSN = ''
            REDIS_CONN_STRING = ''
            HOST = '127.0.0.1'
            NODE_TYPE = 'slave'
        }
    } else {
        $dsn = 'local'
        if (!$SQLite) {
            $dsn = & bun run ./scripts/local-postgres-dsn.ts
            if ($LASTEXITCODE -ne 0) { throw 'Could not read the local database configuration.' }
        }
        $backendEnv.SQL_DSN = if ($dsn) { $dsn } else { 'local' }
    }
    $backendLog = Join-Path (Resolve-Path -LiteralPath $logDir) 'backend.log'
    $backendArgs = @('run', '-tags', 'development', '.', '--port', "$BackendPort", '--log-dir', $appLogDir)
    $backend = Start-Job -ScriptBlock $runService -ArgumentList $PSScriptRoot, $goCommand, $backendArgs, $backendEnv, $backendLog

    $statusUrl = "http://127.0.0.1:$BackendPort/api/status"
    Write-Host "[start] Waiting up to ${BackendReadyTimeoutSeconds}s for $statusUrl"
    $timer = [Diagnostics.Stopwatch]::StartNew()
    while ($true) {
        Receive-Job $backend
        if ($backend.State -ne 'Running') { throw "Backend exited before it was ready. See $backendLog" }
        if ($timer.Elapsed.TotalSeconds -ge $BackendReadyTimeoutSeconds) {
            throw "Timed out waiting for $statusUrl. See $backendLog"
        }
        $request = [Net.HttpWebRequest]::Create($statusUrl)
        $request.Proxy = $null
        $request.Timeout = 1000
        $request.AllowAutoRedirect = $false
        try {
            $response = $request.GetResponse()
            try {
                $ready = [int]$response.StatusCode -eq 200
            } finally {
                $response.Close()
            }
            if ($ready) { break }
        } catch [Net.WebException] {
            if ($_.Exception.Response) { $_.Exception.Response.Close() }
        }
        Start-Sleep -Milliseconds 500
    }

    $frontendHost = if ($Wsl) { '127.0.0.1' } elseif ($env:FRONTEND_HOST) { $env:FRONTEND_HOST } else { '0.0.0.0' }
    $frontendEnv = @{
        VITE_REACT_APP_SERVER_URL = if ($Wsl) { "http://127.0.0.1:$BackendPort" } elseif ($env:VITE_REACT_APP_SERVER_URL) { $env:VITE_REACT_APP_SERVER_URL } else { "http://localhost:$BackendPort" }
    }
    $frontendLog = Join-Path (Resolve-Path -LiteralPath $logDir) 'frontend.log'
    $frontendArgs = @('run', 'dev', '--host', $frontendHost, '--port', "$FrontendPort", '--strict-port')
    $frontend = Start-Job -ScriptBlock $runService -ArgumentList $webDir, 'bun', $frontendArgs, $frontendEnv, $frontendLog
    Write-Host "[start] Frontend http://localhost:$FrontendPort | Backend http://localhost:$BackendPort | Ctrl+C to stop"
    do {
        Receive-Job $backend, $frontend
        if ($null -ne $wslSession) {
            Receive-Job $wslSession
            if ($wslSession.State -ne 'Running') { throw 'Local WSL database session exited.' }
        }
        Start-Sleep -Milliseconds 500
    } while ($backend.State -eq 'Running' -and $frontend.State -eq 'Running')
    Receive-Job $backend, $frontend
} finally {
    foreach ($job in @($frontend, $backend, $wslSession)) {
        if ($null -ne $job) { Remove-Job $job -Force }
    }
    Pop-Location
}
