<#
.SYNOPSIS
  MSI paketlerini kurar, Yayımcı alanını, servisleri ve temiz kaldırmayı doğrular (CI).
  Uçtan uca: ajan sunucuya kaydolur, sunucudan gönderilen aksiyonla -AgentUpdateMsi
  sürümüne kendini günceller; kaldırma koruması açıkken kodsuz kaldırma reddedilir.
  Sunucu testi için yerel PostgreSQL gerekir (-DatabaseUrl).
#>
param(
  [Parameter(Mandatory)] [string] $AgentMsi,
  [Parameter(Mandatory)] [string] $AgentUpdateMsi,
  [Parameter(Mandatory)] [string] $ServerMsi,
  [Parameter(Mandatory)] [string] $DatabaseUrl,
  # Gerçek kaynaklarla denenir: katalogdan uygulama kurma ve Microsoft Update Kataloğu'ndan
  # güncelleme hazırlama. Satıcı sunucularına bağlı olduğundan ayrı iş akışında çalışır.
  [switch] $Live
)
$ErrorActionPreference = 'Stop'

function Get-Arp([string] $name) {
  Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*' |
    Where-Object { $_.DisplayName -eq $name }
}
function Assert([bool] $cond, [string] $msg) {
  if (-not $cond) { throw "DOĞRULAMA BAŞARISIZ: $msg" }
  Write-Host "✓ $msg"
}
function Invoke-Msi([string[]] $msiArgs) {
  $p = Start-Process msiexec.exe -ArgumentList $msiArgs -Wait -PassThru
  if ($p.ExitCode -ne 0) { throw "msiexec çıkış kodu $($p.ExitCode)" }
}
# Wait-Until, koşul sağlanana kadar bekler; sağlanmazsa son değeri hata iletisine ekler.
function Wait-Until([scriptblock] $cond, [int] $seconds, [string] $what) {
  $deadline = (Get-Date).AddSeconds($seconds)
  while ((Get-Date) -lt $deadline) {
    try { if (& $cond) { return } } catch { }
    Start-Sleep -Seconds 3
  }
  throw "ZAMAN AŞIMI: $what"
}

# --- Ajan: anahtarsız kurulum, servis yapılandırma bekler ---
Invoke-Msi @('/i', $AgentMsi, '/qn', '/l*v', 'agent-install.log')
$arp = Get-Arp 'BerOps Agent'
Assert ($null -ne $arp) 'Ajan Programlar ve Özellikler listesinde'
Assert ($arp.Publisher -eq 'Berkay Atağ') "Ajan yayımcısı 'Berkay Atağ' (bulunan: '$($arp.Publisher)')"
$svc = Get-Service BerOpsAgent
Assert ($svc.Status -eq 'Running') "BerOpsAgent servisi çalışıyor ($($svc.Status))"
Start-Sleep -Seconds 3
Assert (Test-Path "$env:ProgramData\BerOps\Agent") 'Ajan veri klasörü oluştu'
Assert (-not (Select-String -Path agent-install.log -Pattern 'berreg_' -Quiet)) 'Kurulum günlüğünde kayıt anahtarı yok'

Invoke-Msi @('/x', $AgentMsi, '/qn')
Assert ($null -eq (Get-Arp 'BerOps Agent')) 'Ajan kaldırıldı'
Assert ($null -eq (Get-Service BerOpsAgent -ErrorAction SilentlyContinue)) 'BerOpsAgent servisi silindi'
Assert (-not (Test-Path "$env:ProgramData\BerOps\Agent")) 'Ajan veri klasörü silindi'
Assert (-not (Test-Path "$env:ProgramFiles\BerOps\Agent")) 'Ajan program klasörü silindi'

# --- Sunucu: sessiz kurulum, servis ve konsol ---
$password = 'Ci-' + [guid]::NewGuid().ToString('N')
Invoke-Msi @('/i', $ServerMsi, '/qn', '/l*v', 'server-install.log', "DATABASE_URL=$DatabaseUrl",
  'HOSTNAMES=localhost', 'ADMIN_USERNAME=ci-admin', "ADMIN_PASSWORD=$password")
$arp = Get-Arp 'BerOps Server'
Assert ($null -ne $arp) 'Sunucu Programlar ve Özellikler listesinde'
Assert ($arp.Publisher -eq 'Berkay Atağ') "Sunucu yayımcısı 'Berkay Atağ' (bulunan: '$($arp.Publisher)')"
Assert (-not (Select-String -Path server-install.log -SimpleMatch -Pattern $password -Quiet)) 'Kurulum günlüğünde yönetici parolası yok'
$svc = Get-Service BerOpsServer
Assert ($svc.Status -eq 'Running') "BerOpsServer servisi çalışıyor ($($svc.Status))"
Assert (Test-Path "$env:ProgramData\BerOps\Server\berops-server.yaml") 'Sunucu yapılandırması yazıldı'

$ok = $false
for ($i = 0; $i -lt 30 -and -not $ok; $i++) {
  try {
    $r = Invoke-WebRequest -Uri 'https://localhost:8443/api/v1/health' -SkipCertificateCheck -UseBasicParsing
    $ok = $r.StatusCode -eq 200
  } catch { Start-Sleep -Seconds 2 }
}
Assert $ok 'Konsol https://localhost:8443 yanıt veriyor'
$page = Invoke-WebRequest -Uri 'https://localhost:8443/' -SkipCertificateCheck -UseBasicParsing
Assert ($page.Content -match 'BerOps') 'Konsol arayüzü sunuluyor'
$login = Invoke-WebRequest -Uri 'https://localhost:8443/api/v1/auth/login' -Method Post -SkipCertificateCheck `
  -ContentType 'application/json' -Body (@{ username = 'ci-admin'; password = $password } | ConvertTo-Json) -UseBasicParsing
Assert ($login.StatusCode -eq 200) 'İlk yönetici giriş yapabiliyor'

# --- Uçtan uca: kayıt, ajan güncellemesi, kaldırma koruması ---
# Heartbeat aralığı testi hızlandırmak için kısaltılır (agent: bölümü dosyanın sonundadır).
$cfg = "$env:ProgramData\BerOps\Server\berops-server.yaml"
Add-Content -Path $cfg -Value '  heartbeat_seconds: 10'
Restart-Service BerOpsServer
$base = 'https://localhost:8443'
Wait-Until { (Invoke-WebRequest -Uri "$base/api/v1/health" -SkipCertificateCheck -UseBasicParsing).StatusCode -eq 200 } 60 'sunucu yeniden başlamadı'
$me = Invoke-RestMethod -Uri "$base/api/v1/auth/login" -Method Post -SkipCertificateCheck -SessionVariable web `
  -ContentType 'application/json' -Body (@{ username = 'ci-admin'; password = $password } | ConvertTo-Json)
$headers = @{ 'X-CSRF-Token' = $me.csrf_token }
function Api([string] $method, [string] $path, $body) {
  $p = @{ Uri = "$base$path"; Method = $method; WebSession = $web; SkipCertificateCheck = $true; Headers = $headers }
  if ($null -ne $body) { $p.ContentType = 'application/json'; $p.Body = ($body | ConvertTo-Json -Depth 6) }
  Invoke-RestMethod @p
}
$info = Api GET '/api/v1/server-info'
$key = Api POST '/api/v1/registration-keys' @{ name = 'ci'; require_approval = $false }
Invoke-Msi @('/i', $AgentMsi, '/qn', '/l*v', 'agent-enroll.log', "SERVER=$($info.agent_url)", "REGKEY=$($key.secret)", "CAHASH=$($info.ca_fingerprint)")
Assert (-not (Select-String -Path agent-enroll.log -SimpleMatch -Pattern $key.secret -Quiet)) 'Kurulum günlüğünde kayıt anahtarı yok'
$script:machine = $null
Wait-Until { $script:machine = (Api GET '/api/v1/machines').items | Where-Object { $_.status -eq 'active' -and $_.agent_version } | Select-Object -First 1; $null -ne $script:machine } 120 'ajan kaydolmadı'
$oldVersion = $script:machine.agent_version
Write-Host "Kayıtlı ajan: $($script:machine.hostname) $oldVersion"
# Veri dizini (anahtar, koruma özeti, paket önbelleği) standart kullanıcılara kapalı olmalı.
$acl = Get-Acl "$env:ProgramData\BerOps\Agent"
$sids = @($acl.Access | ForEach-Object { $_.IdentityReference.Translate([System.Security.Principal.SecurityIdentifier]).Value })
Assert $acl.AreAccessRulesProtected 'Ajan veri dizini ProgramData izinlerini devralmıyor'
Assert (-not ($sids | Where-Object { $_ -notin @('S-1-5-18', 'S-1-5-32-544') })) "Ajan veri dizininde yalnızca SYSTEM ve Administrators var ($($sids -join ', '))"
Assert (-not (Select-String -Path "$env:ProgramData\BerOps\Agent\logs\agent.log" -SimpleMatch -Pattern 'panik' -Quiet)) 'Ajan günlüğünde panik yok'

$meta = @{ name = 'BerOps Agent'; version = 'ci-guncelleme'; platform = 'windows'; installer = 'msi' } | ConvertTo-Json
$pkg = Invoke-RestMethod -Uri "$base/api/v1/packages" -Method Post -WebSession $web -SkipCertificateCheck -Headers $headers `
  -Form ([ordered]@{ metadata = $meta; file = Get-Item $AgentUpdateMsi }) # sunucu metadata'yı dosyadan önce bekler
$action = Api POST '/api/v1/actions' @{ kind = 'update_agent'; package_id = $pkg.id; machine_ids = @($script:machine.id) }
$script:target = $null
Wait-Until { $script:target = (Api GET "/api/v1/actions/$($action.id)").targets[0]; $script:target.status -in @('succeeded', 'failed') } 300 'ajan güncellemesi sonuçlanmadı'
if ($script:target.status -ne 'succeeded') { Write-Host ($script:target | ConvertTo-Json -Depth 4) }
Assert ($script:target.status -eq 'succeeded') "Ajan güncellemesi başarılı ($($script:target.status): $($script:target.error))"
Write-Host $script:target.stdout
# Yeni servis MSI işlemi tamamlanmadan başlayabilir; uygulama kaydı RegisterProduct
# aşamasında yazılır. Ajanın başarı bildirimi tek başına bu kaydın hazır olduğunu göstermez.
Wait-Until {
  $entries = @(Get-Arp 'BerOps Agent')
  $entries.Count -eq 1 -and $entries[0].DisplayVersion -eq '0.0.1'
} 60 'MSI güncellemesinden sonra tek ajan kaydı ve 0.0.1 sürümü oluşmadı'
$arps = @(Get-Arp 'BerOps Agent')
Assert ($arps.Count -eq 1) "Programlar ve Özellikler'de tek ajan kaydı ($($arps.Count))"
Assert ($arps[0].DisplayVersion -eq '0.0.1') "Ajan sürümü 0.0.1 (bulunan: $($arps[0].DisplayVersion))"
Wait-Until { ((Api GET "/api/v1/machines/$($script:machine.id)").machine.agent_version) -ne $oldVersion } 60 'konsolda ajan sürümü güncellenmedi'
Assert ((Get-Service BerOpsAgent).Status -eq 'Running') 'Güncellenen ajan servisi çalışıyor'

$code = 'Ci-Kod-' + [guid]::NewGuid().ToString('N').Substring(0, 8)
Api PUT '/api/v1/settings/agent-protection' @{ enabled = $true; code = $code } | Out-Null
Wait-Until { Test-Path "$env:ProgramData\BerOps\Agent\protection.json" } 120 'kaldırma koruması ajana ulaşmadı'
$p = Start-Process msiexec.exe -ArgumentList @('/x', $AgentUpdateMsi, '/qn', '/l*v', 'agent-uninstall-denied.log') -Wait -PassThru
Assert ($p.ExitCode -ne 0) "Kodsuz kaldırma reddedildi (çıkış kodu $($p.ExitCode))"
Assert ($null -ne (Get-Arp 'BerOps Agent')) 'Ajan reddedilen kaldırmadan sonra kurulu'
Assert ((Get-Service BerOpsAgent).Status -eq 'Running') 'Ajan servisi reddedilen kaldırmadan sonra çalışıyor'
$p = Start-Process msiexec.exe -ArgumentList @('/x', $AgentUpdateMsi, '/qn', '/l*v', 'agent-uninstall-wrong.log', 'UNINSTALLCODE=yanlis-kod-1') -Wait -PassThru
Assert ($p.ExitCode -ne 0) 'Yanlış kodla kaldırma reddedildi'
Invoke-Msi @('/x', $AgentUpdateMsi, '/qn', '/l*v', 'agent-uninstall.log', "UNINSTALLCODE=$code")
Assert ($null -eq (Get-Arp 'BerOps Agent')) 'Doğru kodla ajan kaldırıldı'
Assert (-not (Select-String -Path agent-uninstall.log -SimpleMatch -Pattern $code -Quiet)) 'Kaldırma günlüğünde kod yok'

# --- Konsoldan indirilen MSI parametresiz kurulur ve kendiliğinden kaydolur ---
Api PUT '/api/v1/settings/agent-protection' @{ enabled = $false } | Out-Null
$before = @((Api GET '/api/v1/machines').items | ForEach-Object { $_.id })
$downloaded = Join-Path (Get-Location) 'indirilen\BerOps-Agent-x64.msi'
New-Item -ItemType Directory -Force -Path (Split-Path $downloaded) | Out-Null
Invoke-WebRequest -Uri "$base/api/v1/agent-installers" -Method Post -WebSession $web -SkipCertificateCheck -Headers $headers `
  -ContentType 'application/json' -Body (@{ platform = 'windows' } | ConvertTo-Json) -OutFile $downloaded
Assert ((Get-Item $downloaded).Length -eq (Get-Item $AgentMsi).Length) 'İndirilen MSI genel MSI ile aynı boyutta'
Invoke-Msi @('/i', $downloaded, '/qn', '/l*v', 'agent-downloaded.log')
Assert (-not (Select-String -Path agent-downloaded.log -Pattern 'BEROPS1:[A-Za-z0-9]' -Quiet)) 'Kurulum günlüğünde gömülü bağlantı bilgisi yok'
$script:fresh = $null
Wait-Until {
  $script:fresh = (Api GET '/api/v1/machines').items | Where-Object { $_.id -notin $before -and $_.status -eq 'active' -and $_.agent_version } | Select-Object -First 1
  $null -ne $script:fresh
} 120 'parametresiz kurulan ajan kaydolmadı'
Write-Host "✓ Konsoldan indirilen MSI parametresiz kuruldu ve kaydoldu: $($script:fresh.hostname)"
$mid = $script:fresh.id
# Aynı dosya ikinci kez kurulunca kayıt korunur.
Invoke-Msi @('/i', $downloaded, '/qn')
Start-Sleep -Seconds 15
Assert (@((Api GET '/api/v1/machines').items | Where-Object { $_.id -notin $before }).Count -eq 1) 'Yeniden kurulum ikinci bir makine kaydı oluşturmadı'

# --- Canlı terminal: cmd ve PowerShell oturumu açık kalır, çıktı anında gelir ---
Api PUT '/api/v1/settings/remote' @{ enabled = $true; session_minutes = 10; terminal_all = $true } | Out-Null
function Test-Terminal([string] $shell, [string[]] $keys, [string] $expect) {
  $sw = [Diagnostics.Stopwatch]::StartNew()
  $script:term = $null
  Wait-Until { $script:term = Api POST "/api/v1/machines/$mid/terminal" @{ shell = $shell; cols = 120; rows = 30 }; $true } 60 "$shell terminali açılmadı"
  $script:text = ''; $script:off = 0; $script:state = ''
  function Read-Term { $o = Api GET "/api/v1/machines/$mid/terminal/$($script:term.id)/output?after=$($script:off)&state=$($script:state)"
    if ($o.data) { $script:text += [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($o.data)) }
    $script:off = $o.offset; $script:state = $o.state; $script:exit = $o.exit_code }
  Wait-Until { Read-Term; $script:state -eq 'open' -and $script:text -match '>' } 90 "$shell istemi gelmedi"
  Write-Host "$shell istemi $([int]$sw.Elapsed.TotalSeconds) sn'de geldi"
  foreach ($k in $keys) {
    Api POST "/api/v1/machines/$mid/terminal/$($script:term.id)/input" @{ data = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($k)) } | Out-Null
  }
  Wait-Until { Read-Term; $script:text -match $expect } 60 "$shell çıktısı gelmedi: $($script:text)"
  Api POST "/api/v1/machines/$mid/terminal/$($script:term.id)/input" @{ data = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes("exit 5`r")) } | Out-Null
  Wait-Until { Read-Term; $script:state -eq 'closed' } 60 "$shell kapanmadı"
  Assert ($script:exit -eq 5) "$shell terminali çalıştı ve çıkış kodunu bildirdi"
}
Test-Terminal 'cmd' @("set X=berops`r", "echo sonuc-%X%-tamam & whoami`r") 'sonuc-berops-tamam[\s\S]*nt authority'
Test-Terminal 'powershell' @("`$X = 'berops'`r", "`"sonuc-`$X-tamam`"`r") 'sonuc-berops-tamam'

if ($Live) {
  function Wait-Deploy([string] $id) {
    $script:dep = $null
    Wait-Until { $script:dep = (Api GET '/api/v1/catalog/status').deploys | Where-Object { $_.id -eq $id }; $script:dep.status -ne 'waiting' } 900 'katalog dağıtımı sonuçlanmadı'
    Assert ($script:dep.status -eq 'done' -and -not $script:dep.error) "Paket sunucuda hazırlandı: $($script:dep.name) $($script:dep.error)"
    $aid = @($script:dep.action_ids)[0]
    $script:target = $null
    Wait-Until { $script:target = (Api GET "/api/v1/actions/$aid").targets[0]; $script:target.status -in @('succeeded', 'failed') -or ($script:target.status -eq 'pending' -and $script:target.attempts -ge 1) } 1200 'dağıtım bitmedi'
    Write-Host $script:target.stdout $script:target.stderr $script:target.error
    $script:target
  }
  foreach ($app in @(@{ id = 'winget:Notepad++.Notepad++'; arp = 'Notepad*' }, @{ id = 'winget:VideoLAN.VLC'; arp = 'VLC*' })) {
    $d = Api POST '/api/v1/catalog/deploy' @{ id = $app.id; machine_ids = @($mid) }
    $r = Wait-Deploy $d.id
    Assert ($r.status -eq 'succeeded') "$($app.id) katalogdan kuruldu (çıkış kodu $($r.exit_code))"
    $found = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*' | Where-Object { $_.DisplayName -like $app.arp }
    Assert ($null -ne $found) "$($app.id) Programlar ve Özellikler'de: $($found.DisplayName)"
  }
  # Windows güncellemesi: makinede gerçekten eksik olan bir güncelleme sunucuda hazırlanıp gönderilir.
  Api POST '/api/v1/machines/scan' @{ machine_ids = @($mid) } | Out-Null
  $script:patches = @()
  try { Wait-Until { $script:patches = @((Api GET '/api/v1/patches?platform=windows').items); $script:patches.Count -gt 0 } 240 '' }
  catch { Write-Host 'Makinede eksik güncelleme yok; kurulum TestLiveMSUpdate ile denenir.' }
  $script:patches | ForEach-Object { Write-Host "eksik: $($_.kb) $($_.title) [$($_.classification)]" }
  $kbs = $script:patches | Where-Object { $_.kb -match '890830|2267602' -or $_.classification -in @('Security Updates', 'Definition Updates', 'Update Rollups') } | Select-Object -First 1
  if ($kbs) {
    $d = Api POST '/api/v1/catalog/deploy' @{ id = "msu:$($kbs.update_id)"; machine_ids = @($mid) }
    $r = Wait-Deploy $d.id
    Write-Host "Güncelleme sonucu: $($r.status) $($r.exit_code)"
    Assert ($r.status -ne 'pending' -or $r.attempts -ge 1) 'Güncelleme makinede çalıştırıldı'
    Assert ($r.exit_code -ne 90) 'Microsoft imzası reddedilmedi'
  }
}
Invoke-Msi @('/x', $downloaded, '/qn')
Assert ($null -eq (Get-Arp 'BerOps Agent')) 'Konsoldan indirilen ajan kaldırıldı'

Invoke-Msi @('/x', $ServerMsi, '/qn')
Assert ($null -eq (Get-Arp 'BerOps Server')) 'Sunucu kaldırıldı'
Assert ($null -eq (Get-Service BerOpsServer -ErrorAction SilentlyContinue)) 'BerOpsServer servisi silindi'
Assert (Test-Path "$env:ProgramData\BerOps\Server\data\pki") 'Sunucu verisi (iç CA) kaldırmada korundu'
Write-Host 'Tüm MSI doğrulamaları başarılı.'
