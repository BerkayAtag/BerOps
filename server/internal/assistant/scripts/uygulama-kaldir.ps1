# Ayarlar: ad, Programlar ve Özellikler listesindeki adla birebir aynı olmalı
$UygulamaAdi = 'Ornek Uygulama'

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'uygulama-kaldir.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    $keys = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
            'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*'
    $found = @(Get-ItemProperty -Path $keys -ErrorAction SilentlyContinue |
        Where-Object { $_.DisplayName -eq $UygulamaAdi -and $_.PSChildName -match '^\{[0-9A-F-]{36}\}$' })
    if ($found.Count -eq 0) {
        Write-Log "MSI kaydı yok, yapılacak iş kalmadı: $UygulamaAdi"
        exit 0
    }
    $failed = 0
    foreach ($app in $found) {
        Write-Log ('Kaldırılıyor: {0} {1} {2}' -f $app.DisplayName, $app.DisplayVersion, $app.PSChildName)
        $arguments = '/x {0} /qn /norestart' -f $app.PSChildName
        $code = (Start-Process -FilePath 'msiexec.exe' -ArgumentList $arguments -Wait -PassThru).ExitCode
        Write-Log "msiexec çıkış kodu: $code"
        # 1605: ürün zaten kurulu değil
        if ($code -notin 0, 1605, 1641, 3010) { $failed = $code }
    }
    exit $failed
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
