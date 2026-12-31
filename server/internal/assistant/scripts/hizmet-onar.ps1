# Ayarlar
$HizmetAdi = 'Spooler'
$BeklemeSaniye = 60

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'hizmet-onar.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    $service = Get-Service -Name $HizmetAdi
    if ($service.StartType -ne 'Automatic') {
        Write-Log "Başlangıç türü $($service.StartType) yerine Automatic yapılıyor."
        Set-Service -Name $HizmetAdi -StartupType Automatic
    }
    if ($service.Status -eq 'Running') {
        Write-Log "$HizmetAdi zaten çalışıyor."
        exit 0
    }
    Write-Log "$HizmetAdi durumu: $($service.Status). Başlatılıyor."
    Start-Service -Name $HizmetAdi
    $service.WaitForStatus('Running', [TimeSpan]::FromSeconds($BeklemeSaniye))
    # Hemen çöken hizmeti yakalamak için kısa süre sonra yeniden bakılır.
    Start-Sleep -Seconds 5
    $service.Refresh()
    if ($service.Status -ne 'Running') { throw "$HizmetAdi başladı ama çalışır kalmadı." }
    Write-Log "$HizmetAdi çalışıyor."
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
