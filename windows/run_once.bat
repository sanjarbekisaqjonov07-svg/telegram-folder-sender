@echo off
cd /d "%~dp0"
telegram-folder-sender.exe --config config.json --once
pause
