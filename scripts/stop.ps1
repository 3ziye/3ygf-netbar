# PowerShell entrypoint: stop everything started by scripts/start.sh.
# Usage: .\stop.ps1
$ErrorActionPreference = 'Stop'

# PATH may resolve "bash" to the Windows WSL stub, which cannot open D:/... paths.
# Locate a real Git Bash instead; NETBAR_BASH can override.
function Find-GitBash {
    if ($env:NETBAR_BASH -and (Test-Path $env:NETBAR_BASH)) { return $env:NETBAR_BASH }
    foreach ($c in (Get-Command bash -All -ErrorAction SilentlyContinue)) {
        if ($c.Source -and $c.Source -notmatch 'System32|WindowsApps' -and (Test-Path $c.Source)) { return $c.Source }
    }
    $git = (Get-Command git -ErrorAction SilentlyContinue).Source
    if ($git) {
        $gitRoot = Split-Path -Parent (Split-Path -Parent $git)
        foreach ($rel in @('bin\bash.exe', 'usr\bin\bash.exe')) {
            $p = Join-Path $gitRoot $rel
            if (Test-Path $p) { return $p }
        }
    }
    foreach ($p in @(
        "$env:ProgramFiles\Git\bin\bash.exe",
        "${env:ProgramFiles(x86)}\Git\bin\bash.exe",
        "$env:LOCALAPPDATA\Programs\Git\bin\bash.exe",
        "$env:ProgramFiles\WorkBuddy\resources\vendor\PortableGit\usr\bin\bash.exe"
    )) {
        if ($p -and (Test-Path $p)) { return $p }
    }
    return $null
}

$bash = Find-GitBash
if (-not $bash) {
    Write-Host "Git Bash not found. Install Git for Windows or set NETBAR_BASH." -ForegroundColor Red
    exit 1
}

# Git Bash treats backslashes as escapes, so pass a forward-slash path.
$script = (Join-Path $PSScriptRoot 'stop.sh').Replace('\', '/')
$forward = @($script) + $args

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    & $bash @forward
} finally {
    Pop-Location
}
