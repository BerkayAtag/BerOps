# Ayarlar
$GunSiniri = 30

$ErrorActionPreference = 'Stop'

$limit = (Get-Date).AddDays($GunSiniri)
$expiring = @(Get-ChildItem -Path Cert:\LocalMachine\My | Where-Object { $_.NotAfter -lt $limit } | Sort-Object NotAfter)
if ($expiring.Count -eq 0) {
    Write-Host "Uyumlu: $GunSiniri gün içinde süresi dolacak sertifika yok."
    exit 0
}
$expiring | Select-Object Subject, NotAfter, Thumbprint | Format-List | Out-String | Write-Host
Write-Host "Süresi dolan veya dolacak sertifika sayısı: $($expiring.Count)"
exit 1
