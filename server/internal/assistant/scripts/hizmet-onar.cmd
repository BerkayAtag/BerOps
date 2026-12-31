setlocal
rem Ayarlar
set "HIZMET=Spooler"
set "LOGDIR=%ProgramData%\BerOps-Betik"
if not exist "%LOGDIR%" mkdir "%LOGDIR%"
set "LOG=%LOGDIR%\hizmet-onar.log"

sc.exe query "%HIZMET%" >nul 2>&1
if errorlevel 1 (
  echo HATA: Hizmet bulunamadı: %HIZMET%
  exit /b 2
)
sc.exe config "%HIZMET%" start= auto >>"%LOG%" 2>&1
sc.exe query "%HIZMET%" | findstr /C:"RUNNING" >nul
if not errorlevel 1 (
  echo %HIZMET% zaten çalışıyor.
  exit /b 0
)
net.exe start "%HIZMET%" >>"%LOG%" 2>&1
ping.exe -n 6 127.0.0.1 >nul
sc.exe query "%HIZMET%" | findstr /C:"RUNNING" >nul
if errorlevel 1 (
  echo HATA: %HIZMET% başlatılamadı, günlük: %LOG%
  exit /b 1
)
echo %HIZMET% başlatıldı.
exit /b 0
