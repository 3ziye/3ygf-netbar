# PowerShell entrypoint: stop everything started by scripts/start.sh.
# Usage: .\stop.ps1
$ErrorActionPreference = 'Stop'

$bash = (Get-Command bash -ErrorAction SilentlyContinue).Source
if (-not $bash) {
    Write-Host "bash not found. Install Git Bash and add C:\Program Files\Git\bin to PATH." -ForegroundColor Red
    exit 1
}

$forward = @((Join-Path $PSScriptRoot 'stop.sh')) + $args

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    & $bash @forward
} finally {
    Pop-Location
}
