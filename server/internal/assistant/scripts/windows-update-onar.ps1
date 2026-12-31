# Ayar yok. Güncelleme geçmişi listesi sıfırlanır, kurulu güncellemeler kaldırılmaz.

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'windows-update-onar.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    $services = 'wuauserv', 'BITS', 'CryptSvc'
    $stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
    try {
        foreach ($name in $services) {
            Write-Log "Durduruluyor: $name"
            Stop-Service -Name $name -Force
        }
        foreach ($folder in "$env:SystemRoot\SoftwareDistribution", "$env:SystemRoot\System32\catroot2") {
            if (Test-Path -LiteralPath $folder) {
                Rename-Item -LiteralPath $folder -NewName ((Split-Path -Path $folder -Leaf) + '.' + $stamp)
                Write-Log "Yeniden adlandırıldı: $folder"
            }
        }
    } finally {
        # Hata olsa da hizmetler geri açılır.
        foreach ($name in $services) { Start-Service -Name $name -ErrorAction Continue }
    }
    $result = (New-Object -ComObject Microsoft.Update.Session).CreateUpdateSearcher().Search('IsInstalled=0 and IsHidden=0')
    Write-Log "Arama çalıştı, bekleyen güncelleme sayısı: $($result.Updates.Count)"
    Write-Log "Sorun çözüldüyse .$stamp uzantılı eski klasörleri daha sonra silebilirsiniz."
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
