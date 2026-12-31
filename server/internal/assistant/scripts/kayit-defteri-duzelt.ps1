# Ayarlar
$Anahtar = 'HKLM:\SOFTWARE\Ornek'
$Ad = 'Deger'
$Beklenen = 1
$Tur = 'DWord'

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'kayit-defteri-duzelt.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    $current = $null
    if (Test-Path -LiteralPath $Anahtar) {
        $current = (Get-ItemProperty -LiteralPath $Anahtar).$Ad
    }
    if ($null -ne $current -and $current -eq $Beklenen) {
        Write-Log "Uyumlu: $Ad = $current"
        exit 0
    }
    Write-Log "Uyumsuz, eski değer: $current. Düzeltiliyor."
    if (-not (Test-Path -LiteralPath $Anahtar)) { New-Item -Path $Anahtar -Force | Out-Null }
    New-ItemProperty -LiteralPath $Anahtar -Name $Ad -PropertyType $Tur -Value $Beklenen -Force | Out-Null
    $current = (Get-ItemProperty -LiteralPath $Anahtar).$Ad
    if ($current -ne $Beklenen) { throw "Değer yazılamadı, okunan: $current" }
    Write-Log "Düzeltildi: $Ad = $current"
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
