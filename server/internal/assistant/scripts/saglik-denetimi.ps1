# Ayarlar
$EnAzBosGB = 10
$EnCokAcikGun = 30
$Hizmetler = 'BerOpsAgent', 'wuauserv'

$ErrorActionPreference = 'Stop'

$problems = @()
$free = [math]::Round((Get-PSDrive -Name C).Free / 1GB, 1)
if ($free -lt $EnAzBosGB) { $problems += "C boş alanı düşük: $free GB" }

$days = [int]((Get-Date) - (Get-CimInstance Win32_OperatingSystem).LastBootUpTime).TotalDays
if ($days -gt $EnCokAcikGun) { $problems += "Yeniden başlatılmadan geçen gün: $days" }

$pending = @(
    'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending',
    'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired'
) | Where-Object { Test-Path -LiteralPath $_ }
if ($pending) { $problems += 'Yeniden başlatma bekliyor' }

foreach ($name in $Hizmetler) {
    $service = Get-Service -Name $name -ErrorAction SilentlyContinue
    if (-not $service) { $problems += "Hizmet yok: $name" }
    elseif ($service.StartType -eq 'Disabled') { $problems += "Hizmet devre dışı: $name" }
    elseif ($service.StartType -eq 'Automatic' -and $service.Status -ne 'Running') { $problems += "Hizmet durmuş: $name" }
}

$defender = Get-MpComputerStatus -ErrorAction SilentlyContinue
if ($defender -and $defender.AMRunningMode -eq 'Normal' -and -not $defender.RealTimeProtectionEnabled) {
    $problems += 'Defender gerçek zamanlı koruması kapalı'
}

if ($problems.Count -eq 0) {
    Write-Host "Sağlıklı: C boş $free GB, açık kalma $days gün"
    exit 0
}
$problems | ForEach-Object { Write-Host "SORUN: $_" }
exit 1
