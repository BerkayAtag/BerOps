setlocal
rem Ayarlar
set "KAYNAK=C:\Kaynak"
set "HEDEF=D:\Hedef"
set "LOGDIR=%ProgramData%\BerOps-Betik"
if not exist "%LOGDIR%" mkdir "%LOGDIR%"
set "LOG=%LOGDIR%\klasor-kopyala.log"

if not exist "%KAYNAK%\" (
  echo HATA: Kaynak klasör yok: "%KAYNAK%"
  exit /b 2
)
rem /E alt klasörleri kopyalar, hedefteki fazla dosyaları silmez.
robocopy.exe "%KAYNAK%" "%HEDEF%" /E /R:2 /W:5 /NP /LOG+:"%LOG%"
set "RC=%ERRORLEVEL%"
rem robocopy: 0-7 başarı, 8 ve üstü hata
if %RC% GEQ 8 (
  echo HATA: robocopy çıkış kodu %RC%, günlük: %LOG%
  exit /b %RC%
)
echo Kopyalama tamamlandı, robocopy kodu %RC%
exit /b 0
