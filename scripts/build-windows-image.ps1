# 从微软官方 Windows 10/11 x64 ISO 直接构建无盘母盘 raw 镜像（无需虚拟机安装）。
# 原理：离线创建 VHDX → GPT/MBR 分区 → DISM 应用 install.wim/esd → bcdboot 写引导 → qemu-img 转 raw。
# 生成的 raw 内是 Windows 安装镜像的泛化系统（install.wim 本身即 Sysprep 通用状态），
# 每台顾客机首次启动完成 OOBE 时各自生成唯一 SID；可用 -Unattend 注入自动应答文件跳过交互。
# 用法（必须在 64 位 Windows 上以「管理员身份」运行）：
#   powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build-windows-image.ps1 `
#     -Iso D:\iso\Windows11EnterpriseEval.iso -Name win11-x64 -Firmware UEFI
# 预检（不修改系统）：追加 -CheckOnly
# 依赖：Windows 自带 diskpart/dism/bcdboot；VHDX→raw 转换需要 qemu-img（winget install SoftwareFreedomConservancy.QEMU）。
# 详细流程与注意事项见 docs/DISKLESS-IMAGE.md。
[CmdletBinding()]
param(
  [string]$Iso = '',
  [string]$Name = 'win11-x64',
  [string]$Dest = '',
  [ValidateSet('UEFI', 'BIOS')]
  [string]$Firmware = 'UEFI',
  [int]$SizeGB = 64,
  [int]$Index = 0,
  [string]$Unattend = '',
  [string]$QemuImg = 'qemu-img',
  [switch]$Force,
  [switch]$KeepVhdx,
  [switch]$CheckOnly
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrEmpty($Dest)) {
  $Dest = Join-Path $root 'y-server\disklessd\data\images'
}

function Say([string]$msg) { Write-Host "[windows-image] $msg" }
function Fail([string]$msg) { throw "[windows-image] $msg" }

function Test-Admin {
  $id = [Security.Principal.WindowsIdentity]::GetCurrent()
  $p = New-Object Security.Principal.WindowsPrincipal($id)
  return $p.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

# DISM /Apply-Image 写入 WIM 内受保护目录（如 Windows Defender DLP\Archive）时
# 需要 SeRestorePrivilege / SeBackupPrivilege / SeTakeOwnershipPrivilege 已启用；
# 管理员令牌默认禁用这些特权，先显式启用，避免错误 5（拒绝访问）。
function Enable-ImagePrivileges {
  Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class NetbarWinPriv {
  [StructLayout(LayoutKind.Sequential)] public struct LUID { public uint LowPart; public int HighPart; }
  [StructLayout(LayoutKind.Sequential)] public struct LUID_AND_ATTRIBUTES { public LUID Luid; public uint Attributes; }
  [StructLayout(LayoutKind.Sequential)] public struct TOKEN_PRIVILEGES { public uint PrivilegeCount; public LUID_AND_ATTRIBUTES Privileges; }
  [DllImport("advapi32.dll", SetLastError = true)] public static extern bool LookupPrivilegeValue(string system, string name, out LUID luid);
  [DllImport("advapi32.dll", SetLastError = true)] public static extern bool AdjustTokenPrivileges(IntPtr token, bool disableAll, ref TOKEN_PRIVILEGES state, uint length, IntPtr prev, IntPtr retLen);
  [DllImport("advapi32.dll", SetLastError = true)] public static extern bool OpenProcessToken(IntPtr process, uint access, out IntPtr token);
  [DllImport("kernel32.dll", SetLastError = true)] public static extern IntPtr GetCurrentProcess();
  [DllImport("kernel32.dll", SetLastError = true)] public static extern bool CloseHandle(IntPtr handle);
  public static bool Enable(string name) {
    IntPtr tok;
    if (!OpenProcessToken(GetCurrentProcess(), 0x00000020 | 0x00000008, out tok)) return false;
    LUID luid;
    if (!LookupPrivilegeValue(null, name, out luid)) { CloseHandle(tok); return false; }
    var tp = new TOKEN_PRIVILEGES { PrivilegeCount = 1, Privileges = new LUID_AND_ATTRIBUTES { Luid = luid, Attributes = 0x00000002 } };
    bool ok = AdjustTokenPrivileges(tok, false, ref tp, 0, IntPtr.Zero, IntPtr.Zero);
    int err = Marshal.GetLastWin32Error();
    CloseHandle(tok);
    return ok && err == 0;
  }
}
'@
  foreach ($p in @('SeBackupPrivilege', 'SeRestorePrivilege', 'SeTakeOwnershipPrivilege', 'SeSecurityPrivilege')) {
    [void][NetbarWinPriv]::Enable($p)
  }
}

function Get-FreeDriveLetter([string[]]$exclude) {
  $mounted = Get-ItemProperty -Path 'HKLM:\SYSTEM\MountedDevices' -ErrorAction SilentlyContinue
  $reserved = @()
  if ($mounted) { $reserved = @($mounted.PSObject.Properties.Name | Where-Object { $_ -like '\DosDevices\*:' }) }
  $inUse = @()
  try {
    $inUse = @(
      (Get-CimInstance Win32_LogicalDisk -ErrorAction Stop | ForEach-Object { $_.DeviceID }) +
      (Get-Volume -ErrorAction Stop | Where-Object DriveLetter | ForEach-Object { $_.DriveLetter + ':' }) +
      (Get-PSDrive -PSProvider FileSystem -ErrorAction Stop | ForEach-Object { $_.Name + ':' })
    )
  }
  catch { }
  # 遍历 Z..A（跳过 A/B 软驱位与 C/D 系统盘），同时避开 MountedDevices 残留占位与 WMI 陈旧卷。
  foreach ($n in 90..65) {
    $c = [string][char]$n
    if (@('A', 'B', 'C', 'D') -contains $c) { continue }
    if ($exclude -contains $c) { continue }
    if ($reserved -contains ("\DosDevices\${c}:")) { continue }
    if ($inUse -contains ($c + ':')) { continue }
    if (-not (Get-PSDrive -Name $c -ErrorAction SilentlyContinue) -and -not (Test-Path -LiteralPath ($c + ':\'))) { return $c }
  }
  Fail '找不到两个可用的空闲盘符（用于临时挂载系统分区与 Windows 分区）'
}

if ($Name -notmatch '^[A-Za-z0-9_-]{1,64}$') {
  Fail "母盘名称只允许字母、数字、下划线、中划线（1..64 字符）：$Name"
}
if ($SizeGB -lt 20 -or $SizeGB -gt 2048) {
  Fail "磁盘大小 $SizeGB GB 不合理（Windows 母盘建议 64GB 起）"
}

$target = Join-Path $Dest ($Name + '.img')
$qemuCmd = Get-Command $QemuImg -ErrorAction SilentlyContinue
$qemuPath = ''
if ($qemuCmd) {
  if ($qemuCmd.Path) { $qemuPath = $qemuCmd.Path } else { $qemuPath = $qemuCmd.Source }
}
$isAdmin = Test-Admin
$dismPath = (Get-Command dism.exe -ErrorAction SilentlyContinue).Source
$bcdbootPath = (Get-Command bcdboot.exe -ErrorAction SilentlyContinue).Source
$diskpartPath = (Get-Command diskpart.exe -ErrorAction SilentlyContinue).Source
$isoOk = (-not [string]::IsNullOrEmpty($Iso)) -and (Test-Path -LiteralPath $Iso -PathType Leaf)
$unattendOk = [string]::IsNullOrEmpty($Unattend) -or (Test-Path -LiteralPath $Unattend -PathType Leaf)

if ($CheckOnly) {
  $problems = 0
  function Check-Item([string]$label, [bool]$ok, [string]$hint) {
    if ($ok) { Write-Host ("  [OK]      " + $label) }
    else { Write-Host ("  [MISSING] " + $label + " —— " + $hint); $script:problems++ }
  }
  Check-Item '管理员权限' $isAdmin '请用“以管理员身份运行”的 PowerShell/终端执行'
  Check-Item 'Windows ISO 文件' $isoOk '用 -Iso 指向微软官方 Windows 10/11 x64 ISO（评估版见 docs/DISKLESS-IMAGE.md）'
  Check-Item 'qemu-img（VHDX→raw）' ([bool]$qemuPath) '执行 winget install SoftwareFreedomConservancy.QEMU 或安装 QEMU 后重开终端'
  Check-Item 'dism.exe' ([bool]$dismPath) 'Windows 自带，检查 PATH'
  Check-Item 'bcdboot.exe' ([bool]$bcdbootPath) 'Windows 自带，检查 PATH'
  Check-Item 'diskpart.exe' ([bool]$diskpartPath) 'Windows 自带，检查 PATH'
  Check-Item 'Unattend 文件（可选）' $unattendOk "指定的文件不存在：$Unattend"
  Check-Item '目标路径不被占用' ((-not (Test-Path -LiteralPath $target)) -or $Force.IsPresent) "母盘已存在：$target（确认无会话后加 -Force）"
  Write-Host "[windows-image] 预检完成：$Firmware，$SizeGB GB，目标 $target"
  if ($problems -gt 0) { exit 2 }
  exit 0
}

if (-not $isAdmin) {
  Fail '需要管理员权限：请以管理员身份打开 PowerShell 后运行本脚本（挂载 ISO/VHDX、DISM 应用系统镜像、bcdboot 写入引导均需管理员）。'
}
if ([string]::IsNullOrEmpty($Iso)) {
  Fail '缺少 -Iso：请先获取微软官方 Windows 10/11 x64 ISO（见 docs/DISKLESS-IMAGE.md §4.1），再 -Iso <路径>。'
}
if (-not (Test-Path -LiteralPath $Iso -PathType Leaf)) { Fail "找不到 ISO 文件：$Iso" }
if (-not $qemuPath) {
  Fail '未找到 qemu-img：请先执行 winget install SoftwareFreedomConservancy.QEMU（或安装 QEMU）并重开终端，用于把 VHDX 转为 raw。'
}
foreach ($p in @($dismPath, $bcdbootPath, $diskpartPath)) {
  if (-not $p) { Fail '缺少 Windows 自带工具 dism.exe / bcdboot.exe / diskpart.exe，请检查 PATH。' }
}
if (-not $unattendOk) { Fail "指定的 Unattend 文件不存在：$Unattend" }
if ((Test-Path -LiteralPath $target) -and (-not $Force.IsPresent)) {
  Fail "母盘已存在：$target（确认无会话占用后加 -Force 覆盖，或用 -Name 换新名称）"
}
New-Item -ItemType Directory -Force -Path $Dest | Out-Null
Enable-ImagePrivileges

$stamp = [Guid]::NewGuid().ToString('N')
$tmpDir = Join-Path $env:TEMP ("netbar-winimg-" + $stamp)
New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null
$vhdx = Join-Path $tmpDir ($Name + '.vhdx')
$isoMounted = $false
$vhdAttached = $false
$sysLetter = ''
$winLetter = ''
$stageDir = ''

try {
  Say "挂载 ISO：$Iso"
  Mount-DiskImage -ImagePath $Iso -ErrorAction Stop | Out-Null
  $isoMounted = $true
  $vol = $null
  for ($i = 0; $i -lt 20 -and -not $vol; $i++) {
    $v = Get-DiskImage -ImagePath $Iso | Get-Volume -ErrorAction SilentlyContinue
    if ($v -and $v.DriveLetter) { $vol = $v } else { Start-Sleep -Milliseconds 500 }
  }
  if (-not $vol -or -not $vol.DriveLetter) { Fail 'ISO 挂载后找不到盘符' }
  $isoRoot = ([string]$vol.DriveLetter) + ':\'
  $wimFile = Join-Path $isoRoot 'sources\install.wim'
  if (-not (Test-Path -LiteralPath $wimFile)) {
    $wimFile = Join-Path $isoRoot 'sources\install.esd'
  }
  if (-not (Test-Path -LiteralPath $wimFile)) { Fail "ISO 内未找到 sources\install.wim 或 install.esd：$isoRoot" }
  Say "安装镜像：$wimFile"

  # 选择要应用的 Windows 版本索引
  $chosenIndex = $Index
  $chosenName = 'Index ' + $Index
  if ($chosenIndex -le 0) {
    Say '读取镜像版本列表，自动选择 Enterprise / Pro（非 N 版）'
    $info = & dism.exe /English /Get-WimInfo "/WimFile:$wimFile" 2>&1
    if ($LASTEXITCODE -ne 0) { Fail "dism /Get-WimInfo 失败：$($info -join ' ')" }
    $entries = @()
    $curIdx = 0
    $curName = ''
    foreach ($line in $info) {
      if ($line -match '^\s*Index\s*:\s*(\d+)') {
        if ($curIdx -gt 0 -and $curName) { $entries += New-Object psobject -Property @{ Index = $curIdx; Name = $curName } }
        $curIdx = [int]$Matches[1]
        $curName = ''
      }
      elseif ($line -match '^\s*Name\s*:\s*(.+)$') {
        $curName = $Matches[1].Trim()
      }
    }
    if ($curIdx -gt 0 -and $curName) { $entries += New-Object psobject -Property @{ Index = $curIdx; Name = $curName } }
    if ($entries.Count -eq 0) { Fail '无法解析 install 镜像的版本列表，请用 -Index 显式指定' }
    $pick = $entries | Where-Object { $_.Name -match 'Enterprise' -and $_.Name -notmatch '\bN\b' } | Select-Object -First 1
    if (-not $pick) { $pick = $entries | Where-Object { $_.Name -match '\bPro\b' -and $_.Name -notmatch '\bN\b' } | Select-Object -First 1 }
    if (-not $pick) { $pick = $entries[0] }
    $chosenIndex = $pick.Index
    $chosenName = $pick.Name
  }
  Say "应用系统版本：Index=$chosenIndex ($chosenName)"

  $sysLetter = Get-FreeDriveLetter @()
  $winLetter = Get-FreeDriveLetter @($sysLetter)
  $maxMB = $SizeGB * 1024
  $dpLines = @()
  $dpLines += ('create vdisk file="' + $vhdx + '" maximum=' + $maxMB + ' type=expandable')
  $dpLines += ('select vdisk file="' + $vhdx + '"')
  $dpLines += 'attach vdisk'
  if ($Firmware -eq 'UEFI') {
    $dpLines += 'convert gpt'
    $dpLines += 'create partition efi size=260'
    $dpLines += 'format quick fs=fat32 label="System"'
    $dpLines += ("assign letter=" + $sysLetter)
    $dpLines += 'create partition msr size=16'
    $dpLines += 'create partition primary'
    $dpLines += 'format quick fs=ntfs label="Windows"'
    $dpLines += ("assign letter=" + $winLetter)
  }
  else {
    $dpLines += 'create partition primary size=260'
    $dpLines += 'format quick fs=ntfs label="System"'
    $dpLines += ("assign letter=" + $sysLetter)
    $dpLines += 'active'
    $dpLines += 'create partition primary'
    $dpLines += 'format quick fs=ntfs label="Windows"'
    $dpLines += ("assign letter=" + $winLetter)
  }
  $dpLines += 'exit'
  $dpFile = Join-Path $tmpDir 'create-disk.txt'
  Set-Content -LiteralPath $dpFile -Value $dpLines -Encoding Ascii
  Say "创建 $SizeGB GB 虚拟磁盘（$Firmware：系统分区 ${sysLetter}:，Windows 分区 ${winLetter}:）"
  $dpOut = & diskpart.exe /s $dpFile 2>&1
  if ($LASTEXITCODE -ne 0) {
    # diskpart 可能在失败前已连接 VHDX：标记为需分离，确保 finally 清理，避免残留占用盘符。
    $vhdAttached = $true
    Fail "diskpart 创建/分区失败：$($dpOut -join ' ')"
  }
  $vhdAttached = $true
  if (-not (Test-Path -LiteralPath ($sysLetter + ':\')) -or -not (Test-Path -LiteralPath ($winLetter + ':\'))) {
    Fail "分区挂载后找不到盘符 ${sysLetter}: / ${winLetter}:（可能被其他程序占用）"
  }

  Say '应用 Windows 系统镜像（DISM，需要几分钟）'
  $dismOut = & dism.exe /Apply-Image "/ImageFile:$wimFile" "/Index:$chosenIndex" "/ApplyDir:${winLetter}:\" 2>&1
  if ($LASTEXITCODE -ne 0) { Fail "DISM 应用镜像失败：$($dismOut | Select-Object -Last 8 | Out-String)" }

  if (-not [string]::IsNullOrEmpty($Unattend)) {
    $panther = Join-Path ($winLetter + ':\Windows') 'Panther'
    New-Item -ItemType Directory -Force -Path $panther | Out-Null
    Copy-Item -LiteralPath $Unattend -Destination (Join-Path $panther 'unattend.xml') -Force
    Say "已写入自动应答文件：$panther\unattend.xml"
  }

  Say "写入引导文件（bcdboot /s ${sysLetter}: /f $Firmware）"
  $bcdArgs = @(($winLetter + ':\Windows'), '/s', ($sysLetter + ':'), '/f', $Firmware)
  if (-not (Test-Path -LiteralPath ($winLetter + ':\Windows\Boot\EFI_EX\bootmgfw_EX.efi'))) {
    # 旧版镜像（如 Win10 22H2）没有 Boot\EFI_EX\bootmgfw_EX.efi：宿主 UEFI db 含 2023 PCA 时
    # 在线 bcdboot 会强制使用 EFI_EX 并以 0xc1（尝试复制启动文件失败）退出；
    # 追加 /offline 跳过宿主固件探测，改用镜像内 Windows\Boot\EFI\ 的引导文件。
    Say '镜像无 Boot\EFI_EX（旧版 Windows），bcdboot 追加 /offline'
    $bcdArgs += '/offline'
  }
  $bcdOut = & bcdboot.exe @bcdArgs 2>&1
  if ($LASTEXITCODE -ne 0 -and ($bcdArgs -notcontains '/offline')) {
    Say "bcdboot 在线方式失败，改用 /offline 重试"
    $bcdArgs += '/offline'
    $bcdOut = & bcdboot.exe @bcdArgs 2>&1
  }
  if ($LASTEXITCODE -ne 0) { Fail "bcdboot 失败：$($bcdOut | Select-Object -First 4 | Out-String)" }

  $dpDetach = Join-Path $tmpDir 'detach-disk.txt'
  Set-Content -LiteralPath $dpDetach -Encoding Ascii -Value @(
    ('select vdisk file="' + $vhdx + '"'),
    'detach vdisk',
    'exit'
  )
  $dpDetachOut = & diskpart.exe /s $dpDetach 2>&1
  if ($dpDetachOut -match '错误|失败') { Fail "分离 VHDX 失败：$($dpDetachOut -join ' ')" }
  $vhdAttached = $false

  Say '转换为 raw 母盘（qemu-img convert -f vhdx -O raw）'
  # 先写入目标目录下的隐藏暂存目录（ListImages 忽略子目录），成功后再原子替换目标文件。
  $stageDir = Join-Path $Dest ('.building-' + $stamp)
  New-Item -ItemType Directory -Force -Path $stageDir | Out-Null
  $stageImg = Join-Path $stageDir ($Name + '.img')
  $qout = & $qemuPath convert -f vhdx -O raw $vhdx $stageImg 2>&1
  if ($LASTEXITCODE -ne 0) { Fail "qemu-img 转换失败：$($qout -join ' ')" }
  $size = (Get-Item -LiteralPath $stageImg).Length
  if (($size % 512) -ne 0 -or $size -lt 1GB) { Fail "输出镜像大小异常：$size 字节" }
  if (Test-Path -LiteralPath $target) {
    [System.IO.File]::Replace($stageImg, $target, $null)
  }
  else {
    Move-Item -LiteralPath $stageImg -Destination $target
  }
  Say ("完成：$target（$size 字节 = {0:N2} GiB）" -f ($size / 1GB))
  Say '验证：curl --noproxy "*" http://127.0.0.1:22005/api/images'
  Say '说明：该镜像为 Windows 安装镜像的通用系统，首次启动会进入 OOBE（可用 -Unattend 注入应答文件）；API 导入/分组切换见 docs/DISKLESS-IMAGE.md'
}
finally {
  if ($vhdAttached) {
    try {
      $dpDetach2 = Join-Path $tmpDir 'detach-disk.txt'
      Set-Content -LiteralPath $dpDetach2 -Encoding Ascii -Value @(
        ('select vdisk file="' + $vhdx + '"'),
        'detach vdisk',
        'exit'
      )
      for ($try = 0; $try -lt 3; $try++) {
        $out = & diskpart.exe /s $dpDetach2 2>&1
        if ($out -notmatch '错误|失败') { break }
        Start-Sleep -Seconds 1
      }
    }
    catch { }
  }
  if ($isoMounted) {
    try { Dismount-DiskImage -ImagePath $Iso -ErrorAction SilentlyContinue | Out-Null } catch { }
  }
  if (-not [string]::IsNullOrEmpty($stageDir)) {
    try { Remove-Item -LiteralPath $stageDir -Recurse -Force -ErrorAction SilentlyContinue } catch { }
  }
  if (-not $KeepVhdx.IsPresent) {
    try { Remove-Item -LiteralPath $vhdx -Force -ErrorAction SilentlyContinue } catch { }
  }
  else {
    try {
      $keepTo = Join-Path $Dest ($Name + '.vhdx')
      if (Test-Path -LiteralPath $vhdx) { Move-Item -LiteralPath $vhdx -Destination $keepTo -Force; Say "保留 VHDX：$keepTo" }
    }
    catch { }
  }
  try { Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue } catch { }
}
