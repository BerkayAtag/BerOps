# Ayarlar
$YaziciAdi = 'Kat1-Yazici'
$IpAdresi = '192.0.2.20'
# Sürücü önceden kurulu olmalı. Kurulu adlar Get-PrinterDriver ile görülür.
$Surucu = 'Microsoft IPP Class Driver'

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'yazici-kur.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    if (-not (Get-PrinterDriver -Name $Surucu -ErrorAction SilentlyContinue)) { throw "Yazıcı sürücüsü kurulu değil: $Surucu" }
    $port = "IP_$IpAdresi"
    if (-not (Get-PrinterPort -Name $port -ErrorAction SilentlyContinue)) {
        Add-PrinterPort -Name $port -PrinterHostAddress $IpAdresi
        Write-Log "Port eklendi: $port"
    }
    if (Get-Printer -Name $YaziciAdi -ErrorAction SilentlyContinue) {
        Set-Printer -Name $YaziciAdi -DriverName $Surucu -PortName $port
        Write-Log "Var olan yazıcı güncellendi: $YaziciAdi"
    } else {
        Add-Printer -Name $YaziciAdi -DriverName $Surucu -PortName $port
        Write-Log "Yazıcı eklendi: $YaziciAdi"
    }
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
