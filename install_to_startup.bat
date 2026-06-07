@echo off
setlocal
set "SOURCE=%~dp0start_telegram_folder_sender.bat"
set "STARTUP=%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup"

if not exist "%SOURCE%" (
  echo start_telegram_folder_sender.bat topilmadi.
  pause
  exit /b 1
)

if not exist "%STARTUP%" (
  echo Windows Startup papkasi topilmadi: %STARTUP%
  pause
  exit /b 1
)

copy /Y "%SOURCE%" "%STARTUP%\start_telegram_folder_sender.bat" >nul
echo Startupga qo'shildi:
echo %STARTUP%\start_telegram_folder_sender.bat
pause
