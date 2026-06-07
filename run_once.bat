@echo off
cd /d "%~dp0"
python telegram_folder_sender.py --config config.json --once
pause
