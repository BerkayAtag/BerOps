# Ayarlar
$GorevAdi = 'GunlukBakim'
$Betik = 'C:\Scripts\bakim.ps1'
$Saat = '03:00'

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'zamanlanmis-gorev.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    if (-not (Test-Path -LiteralPath $Betik -PathType Leaf)) { throw "Betik bulunamadı: $Betik" }
    $action = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument ('-NoProfile -NonInteractive -File "{0}"' -f $Betik)
    $trigger = New-ScheduledTaskTrigger -Daily -At $Saat
    $principal = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
    $settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -ExecutionTimeLimit (New-TimeSpan -Hours 1) -MultipleInstances IgnoreNew
    Register-ScheduledTask -TaskName $GorevAdi -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
    $next = (Get-ScheduledTaskInfo -TaskName $GorevAdi).NextRunTime
    Write-Log "Görev hazır: $GorevAdi, sonraki çalışma: $next"
    Write-Log 'Betik klasörüne yalnız yöneticilerin yazabildiğini doğrulayın, görev SYSTEM olarak çalışır.'
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
