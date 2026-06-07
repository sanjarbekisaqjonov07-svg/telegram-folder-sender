# Telegram Folder Sender

Bu utilita siz ko'rsatgan bitta papkadagi yangi fayllarni Telegram bot orqali sizning chat ID'ingizga yuboradi. Yashirin ishlash uchun emas: konfiguratsiya ochiq, yuborilgan fayllar `sent_state.json` ichida qayd qilinadi.

## Tayyorlash

1. `config.example.json` faylidan nusxa olib `config.json` qiling.
2. `config.json` ichida:
   - `bot_token`: BotFather bergan token.
   - `chat_id`: yuboriladigan chat yoki user ID.
   - `watch_folder`: Telegram yuklamalari turgan papka.
3. Test qilish uchun `run_once.bat` ni ishga tushiring.
4. Doimiy kuzatish uchun `start_telegram_folder_sender.bat` ni ishga tushiring.
5. Windows kirganda avtomatik ishga tushirish uchun `install_to_startup.bat` ni ishga tushiring.

Linux uchun:

```bash
chmod +x start_telegram_folder_sender.sh install_linux_autostart.sh
./install_linux_autostart.sh
```

## Windows exe build

Windows uchun tayyor `.exe` yig'ish:

```bash
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o dist/windows/telegram-folder-sender.exe ./cmd/telegram-folder-sender
```

Repo ichida tokenli `config.json` fayllar gitga qo'shilmaydi. Windowsda `windows/config.example.json` dan `config.json` qilib nusxa oling.

## Chat ID olish

Botga biror xabar yuboring, keyin brauzerda shuni oching:

```text
https://api.telegram.org/botBOT_TOKEN/getUpdates
```

Javob ichidagi `chat.id` qiymatini `config.json` dagi `chat_id` ga qo'ying.

## Eslatma

Bot token sir hisoblanadi. `config.json` faylini boshqalarga yubormang va public GitHub'ga chiqarmang.
