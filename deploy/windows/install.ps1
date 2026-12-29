<#
.SYNOPSIS
  三叶芽 Windows 原生服务部署脚本（不使用容器）。

.DESCRIPTION
  借助 tools/winsvc 生成的 winsvc.exe 将任意 Go 程序注册为自动启动、失败自动重启的 Windows 服务。
  c-guardian 自带 Windows 服务支持，请用 `c-guardian.exe -service install`，无需本脚本。

.EXAMPLE
  # 先把 winsvc.exe 与程序放在同一目录，然后以管理员身份执行
  .\install.ps1 -Action install -Name NetBarPortal -Bin .\portal-ui.exe -Port 22000
  .\install.ps1 -Action status -Name NetBarPortal
  .\install.ps1 -Action uninstall -Name NetBarPortal
#>
param(
  [ValidateSet('install', 'uninstall', 'start', 'stop', 'restart', 'status')]
  [string]$Action = 'install',
  [Parameter(Mandatory = $true)][string]$Name,
  [string]$Bin,
  [string[]]$ProgramArgs = @(),
  [string]$Winsvc = '.\winsvc.exe',
  [int]$Port = 0,
  [switch]$SkipFirewall
)

$ErrorActionPreference = 'Stop'

function Assert-Admin {
  $id = [Security.Principal.WindowsIdentity]::GetCurrent()
  $principal = New-Object Security.Principal.WindowsPrincipal($id)
  if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw '请以管理员身份运行 PowerShell（注册/管理 Windows 服务需要管理员权限）。'
  }
}

Assert-Admin
$winsvcPath = (Resolve-Path -LiteralPath $Winsvc -ErrorAction Stop).Path

if ($Action -eq 'install') {
  if ([string]::IsNullOrWhiteSpace($Bin)) { throw '-Action install 需要指定 -Bin <程序路径>' }
  $binPath = (Resolve-Path -LiteralPath $Bin -ErrorAction Stop).Path
  & $winsvcPath install $Name $binPath @ProgramArgs
  if ($LASTEXITCODE -ne 0) { throw "注册服务失败，退出码 $LASTEXITCODE" }
  if ($Port -gt 0 -and -not $SkipFirewall) {
    $ruleName = "NetBar $Name (TCP $Port)"
    if (-not (Get-NetFirewallRule -DisplayName $ruleName -ErrorAction SilentlyContinue)) {
      New-NetFirewallRule -DisplayName $ruleName -Direction Inbound -LocalPort $Port -Protocol TCP -Action Allow | Out-Null
      Write-Host "已开放防火墙入站端口 TCP $Port"
    }
  }
  & $winsvcPath start $Name
  exit $LASTEXITCODE
}

if ($Action -eq 'restart') {
  & $winsvcPath stop $Name
  & $winsvcPath start $Name
  exit $LASTEXITCODE
}

& $winsvcPath $Action $Name
exit $LASTEXITCODE
