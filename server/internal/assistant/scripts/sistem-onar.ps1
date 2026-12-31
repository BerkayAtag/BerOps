# Ayar yok. İşlem 10 ile 60 dakika sürebilir.

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'sistem-onar.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    $health = (Repair-WindowsImage -Online -ScanHealth -NoRestart).ImageHealthState
    Write-Log "Bileşen deposu durumu: $health"
    if ($health -ne 'Healthy') {
        $repair = Repair-WindowsImage -Online -RestoreHealth -NoRestart
        Write-Log "DISM sonrası durum: $($repair.ImageHealthState), yeniden başlatma gerekli: $($repair.RestartNeeded)"
        if ($repair.ImageHealthState -ne 'Healthy') { throw 'DISM onarımı tamamlayamadı. Kurulum kaynağı belirtmeyi deneyin.' }
    }
    & "$env:SystemRoot\System32\sfc.exe" /scannow | Out-Null
    $code = $LASTEXITCODE
    Write-Log "SFC çıkış kodu: $code. Ayrıntı: $env:SystemRoot\Logs\CBS\CBS.log"
    exit $code
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
