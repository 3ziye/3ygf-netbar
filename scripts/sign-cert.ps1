# 生成开发用自签名代码签名证书，导出到 certs/netbar-codesign.pfx（certs/ 已 gitignore）。
# 生产环境请使用正式代码签名证书：设置 NETBAR_CERT_FILE / NETBAR_CERT_PASSWORD，package.sh 会通过 CSC_LINK 传给 electron-builder。
# 用法：powershell -NoProfile -ExecutionPolicy Bypass -File scripts/sign-cert.ps1 [-Force]
param(
  [string]$Password = '',
  [string]$Subject = 'CN=NetBar Dev Code Signing',
  [switch]$Force
)
if ([string]::IsNullOrEmpty($Password)) {
  $Password = $env:NETBAR_CERT_PASSWORD
}
if ([string]::IsNullOrEmpty($Password)) {
  $Password = 'netbar-dev'
}
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$dir = Join-Path $root 'certs'
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$pfx = Join-Path $dir 'netbar-codesign.pfx'
$cer = Join-Path $dir 'netbar-codesign.cer'
if ((Test-Path -LiteralPath $pfx) -and (-not $Force.IsPresent)) {
  Write-Host "Code-signing certificate already exists: $pfx (use -Force to regenerate)"
  exit 0
}
$cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject $Subject -CertStoreLocation Cert:\CurrentUser\My -NotAfter (Get-Date).AddYears(3)
$sec = ConvertTo-SecureString -String $Password -Force -AsPlainText
Export-PfxCertificate -Cert $cert -FilePath $pfx -Password $sec | Out-Null
Export-Certificate -Cert $cert -FilePath $cer | Out-Null
Remove-Item "Cert:\CurrentUser\My\$($cert.Thumbprint)" -Force
Write-Host "Created code-signing certificate: $pfx"
Write-Host "Thumbprint: $($cert.Thumbprint)"
