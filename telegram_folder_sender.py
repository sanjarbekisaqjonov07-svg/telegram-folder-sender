#!/usr/bin/env python3
"""
Send newly-created files from a configured folder to your Telegram bot chat.

This is intentionally transparent: it only watches the folder named in
config.json and keeps a local state file so the same file is not sent again.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import mimetypes
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path


IMAGE_EXTENSIONS = {".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp"}


def max_file_size_bytes(config: dict) -> int:
    max_file_size_mb = float(config.get("max_file_size_mb", 49))
    return int(max_file_size_mb * 1024 * 1024)


def load_json(path: Path, default: dict) -> dict:
    if not path.exists():
        return default
    with path.open("r", encoding="utf-8") as file:
        return json.load(file)


def save_json(path: Path, data: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temp_path = path.with_suffix(path.suffix + ".tmp")
    with temp_path.open("w", encoding="utf-8") as file:
        json.dump(data, file, indent=2, sort_keys=True)
    temp_path.replace(path)


def expand_path(raw_path: str) -> Path:
    return Path(os.path.expandvars(os.path.expanduser(raw_path))).resolve()


def file_fingerprint(path: Path) -> str:
    stat = path.stat()
    digest = hashlib.sha256()
    digest.update(str(path.resolve()).encode("utf-8", errors="ignore"))
    digest.update(str(stat.st_size).encode("ascii"))
    digest.update(str(int(stat.st_mtime)).encode("ascii"))
    return digest.hexdigest()


def is_file_stable(path: Path, seconds: float) -> bool:
    try:
        first_size = path.stat().st_size
        time.sleep(seconds)
        return path.exists() and path.stat().st_size == first_size
    except OSError:
        return False


def iter_files(folder: Path, recursive: bool) -> list[Path]:
    pattern = "**/*" if recursive else "*"
    files = [path for path in folder.glob(pattern) if path.is_file()]
    return sorted(files, key=lambda path: path.stat().st_mtime)


def encode_multipart(fields: dict[str, str], file_field: str, file_path: Path) -> tuple[bytes, str]:
    boundary = f"----telegram-folder-sender-{uuid.uuid4().hex}"
    content_type = mimetypes.guess_type(file_path.name)[0] or "application/octet-stream"
    chunks: list[bytes] = []

    for name, value in fields.items():
        chunks.append(f"--{boundary}\r\n".encode("utf-8"))
        chunks.append(f'Content-Disposition: form-data; name="{name}"\r\n\r\n'.encode("utf-8"))
        chunks.append(str(value).encode("utf-8"))
        chunks.append(b"\r\n")

    chunks.append(f"--{boundary}\r\n".encode("utf-8"))
    chunks.append(
        (
            f'Content-Disposition: form-data; name="{file_field}"; '
            f'filename="{file_path.name}"\r\n'
            f"Content-Type: {content_type}\r\n\r\n"
        ).encode("utf-8")
    )
    chunks.append(file_path.read_bytes())
    chunks.append(b"\r\n")
    chunks.append(f"--{boundary}--\r\n".encode("utf-8"))

    return b"".join(chunks), f"multipart/form-data; boundary={boundary}"


def telegram_request(token: str, method: str, fields: dict[str, str], file_field: str, file_path: Path) -> None:
    body, content_type = encode_multipart(fields, file_field, file_path)
    request = urllib.request.Request(
        f"https://api.telegram.org/bot{token}/{method}",
        data=body,
        headers={"Content-Type": content_type, "User-Agent": "telegram-folder-sender/1.0"},
        method="POST",
    )

    with urllib.request.urlopen(request, timeout=120) as response:
        payload = json.loads(response.read().decode("utf-8"))
        if not payload.get("ok"):
            raise RuntimeError(payload)


def telegram_form_request(token: str, method: str, fields: dict[str, str]) -> dict:
    body = urllib.parse.urlencode(fields).encode("utf-8")
    request = urllib.request.Request(
        f"https://api.telegram.org/bot{token}/{method}",
        data=body,
        headers={"User-Agent": "telegram-folder-sender/1.0"},
        method="POST",
    )

    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return json.loads(response.read().decode("utf-8"))
    except urllib.error.HTTPError as error:
        payload = error.read().decode("utf-8", errors="replace")
        try:
            message = json.loads(payload).get("description", str(error))
        except json.JSONDecodeError:
            message = str(error)
        raise RuntimeError(message) from error


def ensure_chat_available(config: dict) -> None:
    payload = telegram_form_request(config["bot_token"], "getChat", {"chat_id": str(config["chat_id"])})
    if not payload.get("ok"):
        raise RuntimeError(payload)


def send_file(config: dict, path: Path) -> None:
    token = config["bot_token"]
    chat_id = str(config["chat_id"])
    caption = config.get("caption", "New file from laptop")
    use_photo_endpoint = config.get("send_images_as_photo", True)

    if use_photo_endpoint and path.suffix.lower() in IMAGE_EXTENSIONS:
        telegram_request(token, "sendPhoto", {"chat_id": chat_id, "caption": caption}, "photo", path)
    else:
        telegram_request(token, "sendDocument", {"chat_id": chat_id, "caption": caption}, "document", path)


def validate_config(config: dict) -> None:
    required = ["bot_token", "chat_id", "watch_folder"]
    missing = [key for key in required if not config.get(key)]
    if missing:
        joined = ", ".join(missing)
        raise ValueError(f"config.json ichida qiymat yetishmayapti: {joined}")


def run_once(config_path: Path) -> int:
    config = load_json(config_path, {})
    validate_config(config)

    watch_folder = expand_path(config["watch_folder"])
    if not watch_folder.exists():
        raise FileNotFoundError(f"Papka topilmadi: {watch_folder}")

    state_path = expand_path(config.get("state_file", str(config_path.with_name("sent_state.json"))))
    state = load_json(state_path, {"sent": {}})
    sent = state.setdefault("sent", {})
    recursive = bool(config.get("recursive", False))

    if config.get("ignore_existing_on_first_run", True) and not sent:
        count = 0
        for path in iter_files(watch_folder, recursive):
            sent[str(path)] = file_fingerprint(path)
            count += 1
        save_json(state_path, state)
        print(f"marked {count} existing file(s) on first run")
        return 0

    ensure_chat_available(config)

    stable_seconds = float(config.get("stable_seconds", 2))
    max_size = max_file_size_bytes(config)
    max_size_mb = float(config.get("max_file_size_mb", 49))
    sent_count = 0

    for path in iter_files(watch_folder, recursive):
        fingerprint = file_fingerprint(path)
        if sent.get(str(path)) == fingerprint:
            continue
        if not is_file_stable(path, stable_seconds):
            print(f"skip, file still changing: {path}")
            continue
        if path.stat().st_size > max_size:
            print(f"skip, file larger than {max_size_mb:g} MB: {path}")
            sent[str(path)] = fingerprint
            save_json(state_path, state)
            continue

        print(f"sending: {path}")
        try:
            send_file(config, path)
        except (OSError, ValueError, RuntimeError, urllib.error.URLError) as error:
            print(f"error sending {path}: {error}", file=sys.stderr)
            continue

        sent[str(path)] = fingerprint
        sent_count += 1
        save_json(state_path, state)

    return sent_count


def run_forever(config_path: Path) -> None:
    config = load_json(config_path, {})
    interval = int(config.get("scan_interval_seconds", 30))
    print(f"Watching with config: {config_path}")
    while True:
        try:
            sent_count = run_once(config_path)
            if sent_count:
                print(f"sent {sent_count} file(s)")
        except (OSError, ValueError, RuntimeError, urllib.error.URLError) as error:
            print(f"error: {error}", file=sys.stderr)
        time.sleep(interval)


def mark_existing(config_path: Path) -> int:
    config = load_json(config_path, {})
    validate_config(config)

    watch_folder = expand_path(config["watch_folder"])
    if not watch_folder.exists():
        raise FileNotFoundError(f"Papka topilmadi: {watch_folder}")

    state_path = expand_path(config.get("state_file", str(config_path.with_name("sent_state.json"))))
    state = load_json(state_path, {"sent": {}})
    sent = state.setdefault("sent", {})

    recursive = bool(config.get("recursive", False))
    count = 0
    for path in iter_files(watch_folder, recursive):
        sent[str(path)] = file_fingerprint(path)
        count += 1

    save_json(state_path, state)
    return count


def main() -> int:
    parser = argparse.ArgumentParser(description="Send new files from a folder to a Telegram bot.")
    parser.add_argument("--config", default="config.json", help="Path to config.json")
    parser.add_argument("--once", action="store_true", help="Scan once and exit")
    parser.add_argument("--mark-existing", action="store_true", help="Mark current files as already sent")
    args = parser.parse_args()

    config_path = expand_path(args.config)
    if args.mark_existing:
        count = mark_existing(config_path)
        print(f"marked {count} existing file(s)")
    elif args.once:
        sent_count = run_once(config_path)
        print(f"sent {sent_count} file(s)")
    else:
        run_forever(config_path)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
