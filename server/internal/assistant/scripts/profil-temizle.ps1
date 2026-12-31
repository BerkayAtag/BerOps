# Ayarlar
$GunSiniri = 90
$Korunanlar = @('Public', 'Default', 'Administrator')
$SadeceListele = $true

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'profil-temizle.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    $limit = (Get-Date).AddDays(-$GunSiniri)
    $profiles = @(Get-CimInstance Win32_UserProfile -Filter 'Special=False' | Where-Object {
        -not $_.Loaded -and $_.LastUseTime -and $_.LastUseTime -lt $limit -and
        $_.LocalPath -like "$env:SystemDrive\Users\*" -and
        (Split-Path -Path $_.LocalPath -Leaf) -notin $Korunanlar
    })
    Write-Log "$GunSiniri günden eski profil sayısı: $($profiles.Count)"
    $failed = 0
    foreach ($item in $profiles) {
        if ($SadeceListele) {
            Write-Log "Silinecek: $($item.LocalPath), son kullanım: $($item.LastUseTime)"
            continue
        }
        try {
            $item | Remove-CimInstance
            Write-Log "Silindi: $($item.LocalPath)"
        } catch {
            $failed++
            Write-Log "Silinemedi: $($item.LocalPath), neden: $($_.Exception.Message)"
        }
    }
    if ($failed) { exit 1 }
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
