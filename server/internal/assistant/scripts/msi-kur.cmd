setlocal
rem Ayarlar
set "MSI=C:\Temp\paket.msi"
set "LOGDIR=%ProgramData%\BerOps-Betik"
if not exist "%LOGDIR%" mkdir "%LOGDIR%"
set "LOG=%LOGDIR%\msi-kur.log"

if not exist "%MSI%" (
  echo HATA: MSI bulunamadı: "%MSI%"
  exit /b 2
)
msiexec.exe /i "%MSI%" /qn /norestart /l*v "%LOG%"
set "RC=%ERRORLEVEL%"
echo msiexec çıkış kodu: %RC%, günlük: %LOG%
rem Komut aksiyonunda yalnız 0 başarılıdır, 3010 ve 1641 başarılı kurulum demektir.
if "%RC%"=="3010" (
  echo Kurulum başarılı, yeniden başlatma gerekiyor.
  exit /b 0
)
if "%RC%"=="1641" exit /b 0
exit /b %RC%
