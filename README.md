# Gemini Telegram Bot (Go)

Бот для Telegram на Go, использующий Gemini API. Отвечает в личке и в группах (по упоминанию или ответу). При исчерпании лимита отвечает: "сорян разраб гей нищий и лимит закончился". При добавлении в группу пишет: "бот на коленке сделан".

## Локальный запуск

```bash
export TELEGRAM_BOT_TOKEN="..."
export GEMINI_API_KEY="..."
go run .
```

На Windows (PowerShell):
```powershell
$env:TELEGRAM_BOT_TOKEN="..."
$env:GEMINI_API_KEY="..."
go run .
```

## Деплой на Fly.io (бесплатно)

1. Установи flyctl: https://fly.io/docs/hands-on/install-flyctl/
2. `fly auth signup` / `fly auth login`
3. В папке проекта: `fly launch` (использует fly.toml)
4. Задай секреты: `fly secrets set TELEGRAM_BOT_TOKEN=... GEMINI_API_KEY=...`
5. `fly deploy`

## Деплой на Railway

1. Загрузи код на GitHub.
2. Railway → New Project → Deploy from GitHub repo.
3. В Variables добавь `TELEGRAM_BOT_TOKEN` и `GEMINI_API_KEY`.
4. Railway сам соберёт Dockerfile и запустит.

## Сборка бинарника под Linux (VPS)

```bash
GOOS=linux GOARCH=amd64 go build -o tgbot .
```

## Важно

Не коммить токены в репозиторий — используй переменные окружения.