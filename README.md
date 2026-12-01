# LinkTracker

Telegram-бот на Go, который отслеживает новые коммиты в GitHub-репозиториях и присылает ссылку на коммит. Бот умеет добавлять и удалять подписки, показывать их список и проверять обновления по команде.

## Как это работает

- **Бот** получает команды через Telegram Bot API и вызывает REST API трекера.
- **Трекер** хранит подписки в PostgreSQL, раз в две минуты проверяет SHA последнего коммита и публикует найденные изменения в Kafka. Valkey хранит ответ GitHub 30 секунд для повторных запросов к одному репозиторию. При недоступности Valkey трекер обращается к GitHub напрямую.
- **Kafka** передаёт события из топика `linktracker-events` боту. После отправки уведомления бот просит трекер сохранить новый SHA и подтверждает обработку события в Kafka.

Бот следит за последним коммитом ветки по умолчанию. Если между проверками появится несколько коммитов, уведомление будет о последнем из них. При повторной обработке события после сбоя уведомление может прийти ещё раз.

## Локальный запуск

Понадобятся Docker с Compose, токен Telegram-бота и GitHub personal access token с доступом на чтение коммитов отслеживаемых репозиториев.

Из корня клона в PowerShell:

```powershell
cd telegram-check
Copy-Item .env.example .env
```

Заполни `GITHUB_TOKEN` и `TELEGRAM_BOT_TOKEN` в локальном файле `.env`. Затем запусти сервисы:

```powershell
docker volume create linktracker-pgdata
docker compose up -d --build
docker compose ps -a
Invoke-RestMethod http://127.0.0.1:8080/health
```

При первом запуске PostgreSQL применяет `schema.sql` к пустому тому, а сервис `kafka-init` создаёт топик и завершается с кодом 0. Ответ `ok` от `/health` показывает, что HTTP-сервер трекера отвечает. Логи бота и трекера можно посмотреть через `docker compose logs --tail 50 bot tracker`.

| Команда боту | Действие |
| --- | --- |
| `/track https://github.com/golang/go` | Добавить подписку |
| `/list` | Показать подписки чата |
| `/check` | Проверить изменения вручную |
| `/untrack https://github.com/golang/go` | Удалить подписку |

## Тесты

В каталоге `telegram-check` с Go 1.26.1 или новее:

```powershell
go test -v ./...
go test -tags=integration -count=1 -v -timeout 3m ./...
```

Первая команда проверяет разбор GitHub-ссылок и работу при недоступном Valkey. Вторая также запускает интеграционные проверки PostgreSQL и Valkey. Для неё достаточно запущенного Docker Engine. Testcontainers сам создаёт и удаляет временные контейнеры.

## Код

- [Telegram-бот](telegram-check/main.go) и [клиент Telegram API](telegram-check/telegram.go)
- [Трекер и REST API](telegram-check/cmd/tracker/main.go)
- [Запросы к PostgreSQL](telegram-check/internal/storage/storage.go)
- [Клиент GitHub](telegram-check/internal/githubrepo/github.go) и [кэш Valkey](telegram-check/internal/githubrepo/cache.go)
