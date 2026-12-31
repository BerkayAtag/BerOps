# Ayarlar
$Msi = 'C:\Temp\paket.msi'
$Ozellikler = ''
# Komut aksiyonunda yalnız 0 başarılı sayılır. 3010 kodunu olduğu gibi döndürmek için $false yapın.
$YenidenBaslatmayiBasariSay = $true

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'msi-kur.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    if (-not (Test-Path -LiteralPath $Msi -PathType Leaf)) { throw "MSI bulunamadı: $Msi" }
    $msiLog = Join-Path $LogDir ('msi-{0:yyyyMMdd-HHmmss}.log' -f (Get-Date))
    $arguments = ('/i "{0}" /qn /norestart /l*v "{1}" {2}' -f $Msi, $msiLog, $Ozellikler).Trim()
    $code = 1618
    # 1618: başka bir kurulum sürüyor. En çok 10 kez, 30 saniye arayla denenir.
    for ($i = 1; $i -le 10 -and $code -eq 1618; $i++) {
        if ($i -gt 1) { Start-Sleep -Seconds 30 }
        Write-Log "Kurulum başlatılıyor, deneme $i"
        $code = (Start-Process -FilePath 'msiexec.exe' -ArgumentList $arguments -Wait -PassThru).ExitCode
    }
    Write-Log "msiexec çıkış kodu: $code, ayrıntılı günlük: $msiLog"
    if ($code -in 3010, 1641) {
        Write-Log 'Kurulum başarılı, yeniden başlatma gerekiyor.'
        if ($YenidenBaslatmayiBasariSay) { exit 0 }
    }
    exit $code
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
