#requires -Version 5.1
param(
    [Parameter(Mandatory)][string]$Distribution,
    [Parameter(Mandatory)][string]$ProfileScript
)

$ErrorActionPreference = 'Stop'

# WSL may stop a distribution running only systemd services. Keep one foreground
# client for the lifetime of the dev job, even when the SQL pool is empty.
while ($true) {
    try {
        & wsl.exe -d $Distribution --exec /usr/bin/sleep infinity 2>$null
    } catch {
        # A terminated distribution can also close the native stderr stream.
    }

    # The profile recreates the temporary port forward after a WSL restart.
    Write-Warning 'Local WSL session ended. Restoring the PostgreSQL connection.'
    $delay = 2
    while ($true) {
        Start-Sleep -Seconds $delay
        try {
            $null = & $ProfileScript -Distribution $Distribution
            Write-Output '[start] Local WSL PostgreSQL profile restored.'
            break
        } catch {
            $delay = [Math]::Min(30, $delay * 2)
            Write-Warning "Local PostgreSQL is unavailable. Retrying in $delay seconds."
        }
    }
}
