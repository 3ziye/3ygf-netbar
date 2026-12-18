# PowerShell entrypoint: run start.sh from PowerShell via .\start.ps1.
# Reuses start.sh (Git Bash) so the startup logic stays in one place.
# Usage:
#   .\start.ps1            start everything (both Electron UIs)
#   .\start.ps1 --no-ui    services + guardian only
$ErrorActionPreference = 'Stop'

$bash = (Get-Command bash -ErrorAction SilentlyContinue).Source
if (-not $bash) {
    Write-Host "bash not found. Install Git Bash and add C:\Program Files\Git\bin to PATH." -ForegroundColor Red
    exit 1
}

# Electron hosts may leak this variable and make electron.exe run as plain Node.
Remove-Item Env:ELECTRON_RUN_AS_NODE -ErrorAction SilentlyContinue

# Forward any argument (e.g. --no-ui) to start.sh.
$forward = @((Join-Path $PSScriptRoot 'start.sh')) + $args

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    & $bash @forward
} finally {
    Pop-Location
}
