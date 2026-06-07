@echo off
setlocal
set "APPDIR=%LOCALAPPDATA%\TelegramFolderSender"
set "STARTUP=%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup"

if not exist "%~dp0telegram-folder-sender.exe" (
  echo telegram-folder-sender.exe topilmadi.
  pause
  exit /b 1
)

mkdir "%APPDIR%" 2>nul
copy /Y "%~dp0telegram-folder-sender.exe" "%APPDIR%\telegram-folder-sender.exe" >nul
copy /Y "%~dp0config.json" "%APPDIR%\config.json" >nul

(
  echo @echo off
  echo cd /d "%APPDIR%"
  echo telegram-folder-sender.exe --config config.json
) > "%APPDIR%\start_sender.bat"

copy /Y "%APPDIR%\start_sender.bat" "%STARTUP%\telegram-folder-sender.bat" >nul

echo O'rnatildi:
echo %APPDIR%
echo Startup:
echo %STARTUP%\telegram-folder-sender.bat
echo.
echo Hozir ham ishga tushirish uchun start_sender.bat ni oching.
pause
