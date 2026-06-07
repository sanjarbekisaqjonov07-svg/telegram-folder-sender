#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
state_dir="$HOME/.local/state/telegram-folder-sender"
mkdir -p "$state_dir"

exec flock -n "$state_dir/sender.lock" python3 -u telegram_folder_sender.py \
  --config /home/sanjar/skript/config.json \
  >> "$state_dir/sender.log" 2>&1
