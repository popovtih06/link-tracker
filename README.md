# LinkTracker

Telegram-бот на Go для отслеживания новых коммитов в репозиториях GitHub и новых ответов на вопросы Stack Overflow. Трекер проверяет подписки каждые две минуты и передаёт найденные обновления боту через Kafka.

## Команды

| Команда | Действие |
| --- | --- |
| `/track <ссылка>` | Добавить подписку на репозиторий или вопрос |
| `/untrack <ссылка>` | Удалить подписку |
| `/list` | Показать подписки текущего чата |
| `/check` | Сразу проверить все подписки текущего чата |

Подписки привязаны к чату. Ссылки на один вопрос Stack Overflow с заголовком и без него приводятся к одному виду. При добавлении подписки трекер сохраняет текущее состояние источника.

## Архитектура

```mermaid
flowchart LR
    TG["Telegram"] <-->|"Telegram Bot API"| Bot["Бот на Go"]
    Bot -->|"REST API"| Tracker["Трекер на Go"]
    Tracker <-->|"Подписки и последнее сохранённое обновление"| DB[("PostgreSQL")]
    Tracker <-->|"Кэш ID и SHA на 30 секунд"| Cache[("Valkey")]
    Tracker -->|"Последний коммит"| GH["GitHub API"]
    Tracker -->|"Последний ответ"| SO["Stack Exchange API"]
    Tracker -->|"Публикация событий"| Kafka["Kafka"]
    Kafka -->|"Чтение событий"| Bot
```

1. Бот принимает команды в Telegram и вызывает REST API трекера.
2. Во время фоновой проверки трекер получает текущий SHA коммита или ID ответа и сравнивает его с сохранённым значением. Valkey позволяет в течение 30 секунд повторно использовать результат запроса к API для нескольких подписок на один источник. Ручная команда `/check` обращается к API напрямую.
3. Трекер публикует найденные изменения в топик `linktracker-events`. Бот отправляет уведомление, просит трекер сохранить новое значение и затем подтверждает позицию чтения в Kafka.

Если между проверками появится несколько коммитов или ответов, уведомление покажет самое свежее обновление.

## Запуск через Docker Compose

Понадобятся Docker с Compose, токен Telegram-бота от BotFather и токен GitHub. Команды рассчитаны на PowerShell. Выполняйте их в каталоге `telegram-check` с `go.mod` и `compose.yaml`. Dockerfile для бота и трекера лежат в родительском каталоге.

### 1. Задать токены

Ввод скрыт. Переменные будут доступны в текущем окне PowerShell.

```powershell
$env:TELEGRAM_BOT_TOKEN = [System.Net.NetworkCredential]::new('', (Read-Host 'Telegram bot token' -AsSecureString)).Password
$env:GITHUB_TOKEN = [System.Net.NetworkCredential]::new('', (Read-Host 'GitHub token' -AsSecureString)).Password
```

### 2. Подготовить инфраструктуру

```powershell
docker volume create linktracker-pgdata
docker compose up -d --wait db kafka valkey
```

Примените схему при первом запуске с пустой базой:

```powershell
Get-Content -Raw .\schema.sql | docker compose exec -T db psql -U postgres -d linktracker -v ON_ERROR_STOP=1
```

Создайте топик для обновлений:

```powershell
docker compose exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:9092 --create --if-not-exists --topic linktracker-events --partitions 1 --replication-factor 1
```

### 3. Собрать и запустить приложение

```powershell
docker compose up -d --build
docker compose ps
Invoke-RestMethod 'http://127.0.0.1:8080/health'
```

Проверка здоровья возвращает `ok`. В чате с ботом отправьте `/track https://github.com/golang/go`, затем `/list` и `/check`.

Чтобы посмотреть журналы, выполните `docker compose logs -f bot tracker`. Для остановки используйте `docker compose stop`. Данные PostgreSQL сохраняются во внешнем томе `linktracker-pgdata`.

## Тесты

Понадобится Go 1.26.1 или новее. Из каталога `telegram-check` выполните:

```powershell
go test ./...
```

Интеграционные тесты требуют запущенного Docker. Testcontainers поднимает отдельный PostgreSQL и применяет `schema.sql`.

```powershell
go test -tags=integration ./...
```

Тесты покрывают разбор ссылок Stack Overflow, операции с подписками в PostgreSQL, обработку неверных HTTP-запросов, повторное добавление подписки и сохранение подписки на вопрос Stack Overflow.

## Структура кода

| Путь | Назначение |
| --- | --- |
| `main.go`, `telegram.go` | Команды бота, клиент Telegram и получение событий Kafka |
| `cmd/tracker/` | REST API и фоновая проверка подписок |
| `internal/storage/` | Работа с PostgreSQL |
| `internal/githubrepo/` | Получение последнего коммита |
| `internal/stackoverflow/` | Получение последнего ответа |
| `compose.yaml`, `schema.sql` | Локальный запуск и схема базы |
