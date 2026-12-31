# Ayarlar: izinli hesapları kendi adlarınızla doldurun
$Izinliler = @('ETKIALANI\Domain Admins', 'ETKIALANI\Destek')
$SadeceListele = $true

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'yerel-yonetici-denetle.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    $extra = @(Get-LocalGroupMember -SID 'S-1-5-32-544' | Where-Object {
        # RID 500, yerleşik Administrator hesabıdır ve hiç çıkarılmaz.
        $_.SID.Value -notlike 'S-1-5-21-*-500' -and $_.Name -notin $Izinliler
    })
    if ($extra.Count -eq 0) {
        Write-Log 'Uyumlu: izin listesi dışında yerel yönetici yok.'
        exit 0
    }
    foreach ($member in $extra) {
        if ($SadeceListele) {
            Write-Log "İzin listesi dışında: $($member.Name)"
        } else {
            Remove-LocalGroupMember -SID 'S-1-5-32-544' -Member $member.SID
            Write-Log "Çıkarıldı: $($member.Name)"
        }
    }
    if ($SadeceListele) { exit 1 }
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
