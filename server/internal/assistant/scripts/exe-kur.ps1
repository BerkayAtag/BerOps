# Ayarlar
$Kurucu = 'C:\Temp\kurulum.exe'
$Parametreler = '/S'
$UygulamaAdi = 'Ornek Uygulama'
$EnAzSurum = [version]'1.0.0'

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'exe-kur.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    function Get-InstalledVersion {
        $keys = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
                'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*'
        Get-ItemProperty -Path $keys -ErrorAction SilentlyContinue |
            Where-Object { $_.DisplayName -like "$UygulamaAdi*" } |
            ForEach-Object { $_.DisplayVersion -as [version] } |
            Sort-Object -Descending | Select-Object -First 1
    }
    $current = Get-InstalledVersion
    if ($current -and $current -ge $EnAzSurum) {
        Write-Log "Zaten güncel: $current"
        exit 0
    }
    if (-not (Test-Path -LiteralPath $Kurucu -PathType Leaf)) { throw "Kurucu bulunamadı: $Kurucu" }
    $signature = Get-AuthenticodeSignature -LiteralPath $Kurucu
    if ($signature.Status -ne 'Valid') { throw "Dosya imzası geçerli değil: $($signature.Status)" }
    Write-Log "Kuruluyor: $Kurucu"
    $code = (Start-Process -FilePath $Kurucu -ArgumentList $Parametreler -Wait -PassThru).ExitCode
    Write-Log "Kurucu çıkış kodu: $code"
    if ($code -notin 0, 1641, 3010) { exit $code }
    $current = Get-InstalledVersion
    if (-not $current -or $current -lt $EnAzSurum) { throw "Kurulum doğrulanamadı, bulunan sürüm: $current" }
    Write-Log "Doğrulandı: $current"
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
