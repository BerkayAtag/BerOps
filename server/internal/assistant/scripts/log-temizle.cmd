setlocal
rem Ayarlar
set "KLASOR=C:\Loglar"
set "GUN=30"
rem SIL=1 yapılmadan dosyalar yalnız listelenir
set "SIL=0"
set "LOGDIR=%ProgramData%\BerOps-Betik"
if not exist "%LOGDIR%" mkdir "%LOGDIR%"
set "LOG=%LOGDIR%\log-temizle.log"

if not exist "%KLASOR%\" (
  echo HATA: Klasör yok: "%KLASOR%"
  exit /b 2
)
rem forfiles eşleşme yoksa 1 döndürür, bu yüzden sonuç kodu hata sayılmaz.
if "%SIL%"=="1" (
  forfiles.exe /P "%KLASOR%" /S /M *.log /D -%GUN% /C "cmd /c if @isdir==FALSE del /q @path && echo Silindi: @path" 2>nul
) else (
  forfiles.exe /P "%KLASOR%" /S /M *.log /D -%GUN% /C "cmd /c if @isdir==FALSE echo Silinecek: @path @fdate" 2>nul
)
exit /b 0
