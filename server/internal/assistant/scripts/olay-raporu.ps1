# Ayarlar
$Gun = 1
$Rapor = Join-Path $env:ProgramData "BerOps-Betik\olaylar-$env:COMPUTERNAME.csv"

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'olay-raporu.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    $filter = @{ LogName = 'System', 'Application'; Level = 1, 2; StartTime = (Get-Date).AddDays(-$Gun) }
    # Eşleşen olay yoksa Get-WinEvent hata verir, bu durum başarı sayılır.
    $events = @(Get-WinEvent -FilterHashtable $filter -ErrorAction SilentlyContinue)
    $events | Select-Object TimeCreated, LogName, Id, ProviderName, Message |
        Export-Csv -LiteralPath $Rapor -NoTypeInformation -Encoding UTF8
    $events | Group-Object ProviderName, Id | Sort-Object Count -Descending |
        Select-Object -First 15 Count, Name | Format-Table -AutoSize | Out-String | Write-Host
    Write-Log "Son $Gun günde $($events.Count) hata bulundu, rapor: $Rapor"
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
