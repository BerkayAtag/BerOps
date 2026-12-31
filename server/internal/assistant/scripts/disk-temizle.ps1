# Ayarlar
$GunSiniri = 7
$Klasorler = @("$env:SystemRoot\Temp")
$SadeceListele = $true

$ErrorActionPreference = 'Stop'
$LogDir = Join-Path $env:ProgramData 'BerOps-Betik'
$LogFile = Join-Path $LogDir 'disk-temizle.log'
New-Item -ItemType Directory -Path $LogDir -Force | Out-Null

function Write-Log([string]$Message) {
    $line = '{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $Message
    Write-Host $line
    Add-Content -LiteralPath $LogFile -Value $line -Encoding UTF8
}

try {
    $limit = (Get-Date).AddDays(-$GunSiniri)
    $before = (Get-PSDrive -Name C).Free
    $total = 0
    $skipped = 0
    foreach ($folder in $Klasorler) {
        $files = Get-ChildItem -LiteralPath $folder -File -Recurse -Force -ErrorAction SilentlyContinue |
            Where-Object { $_.LastWriteTime -lt $limit }
        foreach ($file in $files) {
            if ($SadeceListele) { $total += $file.Length; continue }
            try {
                Remove-Item -LiteralPath $file.FullName -Force
                $total += $file.Length
            } catch { $skipped++ }
        }
    }
    $mb = [math]::Round($total / 1MB, 1)
    if ($SadeceListele) {
        Write-Log "Deneme: $mb MB silinebilir. Silmek için SadeceListele değerini false yapın."
        exit 0
    }
    $gain = [math]::Round(((Get-PSDrive -Name C).Free - $before) / 1MB, 1)
    Write-Log "Silinen: $mb MB, kullanımda olduğu için atlanan: $skipped dosya, C boş alan farkı: $gain MB"
    exit 0
} catch {
    Write-Log ('HATA: ' + $_.Exception.Message)
    exit 1
}
