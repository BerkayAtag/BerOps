# Ayar: doluluk eşiği, yüzde
$Esik = 90

try {
    $dolu = @(Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3' -ErrorAction Stop |
        Where-Object { $_.Size -gt 0 -and (100 * ($_.Size - $_.FreeSpace) / $_.Size) -gt $Esik })
    if ($dolu.Count -eq 0) {
        Write-Output "Tamam: hiçbir disk yüzde $Esik üzerinde dolu değil."
        exit 0
    }
    foreach ($d in $dolu) {
        $yuzde = 100 * ($d.Size - $d.FreeSpace) / $d.Size
        Write-Output ("UYARI: {0} yüzde {1:N1} dolu, boş {2:N1} GB" -f $d.DeviceID, $yuzde, ($d.FreeSpace / 1GB))
    }
    exit 1
} catch {
    Write-Output ('Hata: {0}' -f $_.Exception.Message)
    exit 1
}
