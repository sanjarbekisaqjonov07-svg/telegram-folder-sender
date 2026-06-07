#!/usr/bin/env bash
set -euo pipefail

mkdir -p "$HOME/.config/autostart"
chmod 755 /home/sanjar/skript/start_telegram_folder_sender.sh
install -m 644 /home/sanjar/skript/telegram-folder-sender.desktop "$HOME/.config/autostart/telegram-folder-sender.desktop"

echo "Linux startup qo'shildi: $HOME/.config/autostart/telegram-folder-sender.desktop"
