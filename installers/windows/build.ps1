<#
.SYNOPSIS
  BerOps Windows MSI paketlerini (ajan ve sunucu) WiX Toolset v5 ile üretir.

.EXAMPLE
  ./installers/windows/build.ps1 -Version 1.0.0 -AgentExe dist/berops-agent.exe `
      -ServerExe dist/berops-server.exe -ConsoleDir console/dist -OutDir dist
#>
param(
  [Parameter(Mandatory)] [string] $Version,
  [Parameter(Mandatory)] [string] $AgentExe,
  [Parameter(Mandatory)] [string] $ServerExe,
  [Parameter(Mandatory)] [string] $ConsoleDir,
  [Parameter(Mandatory)] [string] $OutDir,
  # Sunucu MSI'ına eklenecek macOS ajan paketi (isteğe bağlı; Windows ajanı her zaman eklenir).
  [string] $MacAgentPkg = ''
)
$ErrorActionPreference = 'Stop'
$here = $PSScriptRoot
$wixVersion = '5.0.2'

if (-not (Get-Command wix -ErrorAction SilentlyContinue)) {
  dotnet tool install --global wix --version $wixVersion
  $env:PATH += ";$env:USERPROFILE\.dotnet\tools"
}
foreach ($ext in 'WixToolset.Util.wixext', 'WixToolset.UI.wixext', 'WixToolset.Firewall.wixext') {
  wix extension add -g "$ext/$wixVersion"
}

# MSI sürümü yalnızca rakam ve nokta içerebilir (1.2.3-rc.1 → 1.2.3).
$msiVersion = ($Version -replace '^v', '') -replace '[-+].*$', ''
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$OutDir = (Resolve-Path $OutDir).Path

# Sihirbazdaki lisans metni için LICENSE dosyasından basit bir RTF üretilir.
$license = Get-Content (Join-Path $here '..\..\LICENSE') -Raw
$escaped = $license.Replace('\', '\\').Replace('{', '\{').Replace('}', '\}') -replace "`r?`n", "\par`r`n"
$rtf = Join-Path $OutDir 'License.rtf'
Set-Content -Path $rtf -Encoding ascii -Value "{\rtf1\ansi\deff0{\fonttbl{\f0 Consolas;}}\f0\fs16 $escaped}"

# Konsolun indirme anında doldurduğu yer tutucu: shared/bundle ile aynı uzunlukta (1024) olmalı.
$placeholder = 'BEROPS1:' + ('.' * 1016)
$promptExe = Join-Path $OutDir 'BerOps-Prompt.exe'
$tokens = Get-Content (Join-Path $here '..\..\design\tokens.css') -Raw
if ($tokens -notmatch '--ber-primary:\s*(#[0-9a-fA-F]{6});') { throw 'Renk bulunamadı' }
$promptSource = Join-Path $OutDir 'Prompt.g.cs'
(Get-Content (Join-Path $here 'agent\Prompt.cs') -Raw -Encoding UTF8).Replace('BER_PRIMARY',$Matches[1]) | Set-Content $promptSource -Encoding UTF8
& "$env:WINDIR\Microsoft.NET\Framework64\v4.0.30319\csc.exe" /nologo /target:winexe /codepage:65001 "/win32icon:$here\BerOps.ico" "/out:$promptExe" $promptSource
if ($LASTEXITCODE -ne 0) { throw 'Bildirim derlenemedi' }
Remove-Item $promptSource

wix build -arch x64 -culture tr-TR `
  -ext WixToolset.Util.wixext `
  -d BundlePlaceholder=$placeholder `
  -d PromptExe=$promptExe `
  -d ProductIcon=$(Join-Path $here 'BerOps.ico') `
  -d Version=$msiVersion -d AgentExe=$((Resolve-Path $AgentExe).Path) `
  -o (Join-Path $OutDir "BerOps-Agent-x64.msi") `
  (Join-Path $here 'agent\BerAgent.wxs')
if ($LASTEXITCODE -ne 0) { throw "ajan MSI derlenemedi" }

# Konsoldan indirilecek ajan paketleri sunucuyla birlikte gelir; internete çıkmayan sunucu da
# ajan kurulum dosyası üretebilir.
$agents = Join-Path $OutDir 'agents'
New-Item -ItemType Directory -Force -Path $agents | Out-Null
Copy-Item (Join-Path $OutDir 'BerOps-Agent-x64.msi') $agents
if ($MacAgentPkg) { Copy-Item $MacAgentPkg (Join-Path $agents 'BerOps-Agent.pkg') }

wix build -arch x64 -culture tr-TR `
  -ext WixToolset.Util.wixext -ext WixToolset.UI.wixext -ext WixToolset.Firewall.wixext `
  -d ProductIcon=$(Join-Path $here 'BerOps.ico') `
  -d Version=$msiVersion -d ServerExe=$((Resolve-Path $ServerExe).Path) `
  -d AssistantScript=$(Join-Path $here 'server\BerAI.cmd') `
  -d ConsoleDir=$((Resolve-Path $ConsoleDir).Path) -d LicenseRtf=$rtf -d AgentsDir=$agents `
  -o (Join-Path $OutDir "BerOps-Server-x64.msi") `
  (Join-Path $here 'server\BerServer.wxs') (Join-Path $here 'server\Firewall.tr-TR.wxl')
if ($LASTEXITCODE -ne 0) { throw "sunucu MSI derlenemedi" }

Remove-Item $rtf
Remove-Item $agents -Recurse
# WiX hata ayıklama dosyaları (.wixpdb) kurulum için gerekmez; yayına girmesin.
Remove-Item (Join-Path $OutDir '*.wixpdb') -ErrorAction SilentlyContinue
Get-ChildItem $OutDir -Filter *.msi | Format-Table Name, Length
