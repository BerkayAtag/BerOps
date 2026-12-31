# Ayarlar
$Rapor = Join-Path $env:ProgramData "BerOps-Betik\envanter-$env:COMPUTERNAME.csv"

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'envanter-raporu.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    $os = Get-CimInstance Win32_OperatingSystem
    $system = Get-CimInstance Win32_ComputerSystem
    $bios = Get-CimInstance Win32_BIOS
    $disk = Get-CimInstance Win32_LogicalDisk -Filter 'DeviceID="C:"'
    $row = [pscustomobject]@{
        Bilgisayar = $env:COMPUTERNAME
        Uretici    = $system.Manufacturer
        Model      = $system.Model
        SeriNo     = $bios.SerialNumber
        Isletim    = $os.Caption
        Yapi       = $os.BuildNumber
        RamGB      = [math]::Round($system.TotalPhysicalMemory / 1GB)
        CBosGB     = [math]::Round($disk.FreeSpace / 1GB, 1)
        SonAcilis  = $os.LastBootUpTime.ToString('s')
    }
    $row | Export-Csv -LiteralPath $Rapor -NoTypeInformation -Encoding UTF8
    # Sonuç iş çıktısında da görünür.
    $row | Format-List | Out-String | Write-Host
    Write-Log "Rapor yazıldı: $Rapor"
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
