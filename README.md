# TripGo: лабораторная работа 4

Сервис поездок с HTTP и gRPC. Читает команды создания поездок из Kafka, отправляет необрабатываемые команды в DLQ и публикует события о завершении поездок. Для опроса устаревших поездок вызывает Push Service по gRPC.

## Требования

- Go 1.27.1 или новее (см. [go.mod](go.mod))
- `tripgoctl`, Docker и `make` для локального запуска
- `protoc` для кодогенерации; `grpcurl` для ручной проверки gRPC

## Запуск

### 1. Поднять окружение

```sh
tripgoctl cluster start          # один раз на машине
tripgoctl environment start      # PostgreSQL, телеметрия, Push Service и Redpanda
tripgoctl connect                # адреса сервисов и ссылки на веб-интерфейсы
```

Окружение ЛР4 описано в [environment.toml](environment.toml). `tripgoctl` создаёт `.env` с адресами зависимостей. `make` читает `.env`, а настройки из `.env.local`, если он есть, их переопределяют. Список переменных и примеры значений — в [.env.example](.env.example).

### 2. Накатить миграции
```sh
make migrate
```

### 3. Запустить сервис
```sh
make run
```

### Другие команды `make`

- `make generate`: пересоздать OpenAPI-код, protobuf/gRPC-код Trip и Push и моки.
- `make migrate-down`: откатить последнюю миграцию.
- `make migrate-status`: посмотреть статус миграций.
- `make test`: запустить тесты без интеграционного тега с `-race` и выводом покрытия.
- `make test-integration`: запустить тесты репозитория и consumer с тегом `integration` и `-race`. Нужны PostgreSQL с миграциями и работающий Redpanda; без `BROKER_BROKERS` сценарии с брокером пропускаются.
- `make lint`: запустить `golangci-lint`.

Перед `make generate` установите `protoc` и соберите плагины и `mockgen` из корня репозитория (версии берутся из `go.mod`):

```sh
go install google.golang.org/protobuf/cmd/protoc-gen-go \
  google.golang.org/grpc/cmd/protoc-gen-go-grpc go.uber.org/mock/mockgen
make generate
```

`make generate` не устанавливает инструменты: ищет их в `GOBIN` или `GOPATH/bin`, а `protoc` — в `PATH`.

## Переменные окружения

| Переменная | Описание |
|---|---|
| `HTTP_ADDR` | адрес HTTP-сервера, например `:8080` |
| `GRPC_ADDR` | адрес gRPC-сервера, например `:9091` |
| `DATABASE_URL` | строка подключения к PostgreSQL |
| `DATABASE_MAX_CONNS` | максимальный размер пула |
| `DATABASE_MIN_CONNS` | минимальный размер пула |
| `DATABASE_MAX_CONN_LIFETIME` | время жизни соединения |
| `DATABASE_CONNECT_TIMEOUT` | таймаут установки соединения |
| `DATABASE_QUERY_TIMEOUT` | таймаут обращения к БД, в том числе `/ready`, открытия, коммита и отката транзакции |
| `SHUTDOWN_TIMEOUT` | общий бюджет остановки HTTP, gRPC, фоновых компонентов, клиентов, пула БД и телеметрии |

Опциональные:

| Переменная | По умолчанию | Описание |
|---|---|---|
| `LOG_LEVEL` | `info` | уровень логирования |
| `HTTP_READ_TIMEOUT` | `10s` | таймаут чтения запроса |
| `HTTP_READ_HEADER_TIMEOUT` | `5s` | таймаут чтения заголовков |
| `HTTP_WRITE_TIMEOUT` | `15s` | таймаут записи ответа |
| `HTTP_IDLE_TIMEOUT` | `60s` | таймаут простоя соединения |

Телеметрия:

| Переменная | Описание |
|---|---|
| `OTEL_SERVICE_NAME` | имя сервиса в телеметрии (атрибут `service.name`) |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | адрес OTel Collector для экспорта по OTLP |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | в локальном окружении установлен `http/protobuf`, который использует сервис |
| `OTEL_TRACES_SAMPLER` | стратегия сэмплирования трейсов |
| `OTEL_RESOURCE_ATTRIBUTES` | дополнительные атрибуты ресурса |

Фоновые компоненты:

| Переменная | Описание |
|---|---|
| `POSITION_CHECK_INTERVAL` | период тикера сканера |
| `POSITION_STALE_AFTER` | через какое время, проведенное без координат, поездка считается устаревшей |
| `POSITION_WORKERS` | количество воркеров |
| `POSITION_QUEUE_SIZE` | ёмкость очереди задач |
| `PUSH_GRPC_ADDR` | адрес gRPC-сервера Push Service из окружения |
| `PUSH_REQUEST_TIMEOUT` | таймаут gRPC-вызова Push Service |

Брокер:

| Переменная | Описание |
|---|---|
| `BROKER_BROKERS` | адреса брокеров через запятую, выдаёт `tripgoctl` |
| `TRIP_EVENTS_TOPIC` | топик событий, `trip.events.v1` |
| `TRIP_COMMANDS_TOPIC` | топик команд, `trip.commands.v1` |
| `TRIP_COMMANDS_DLQ_TOPIC` | топик необработанных команд, `trip.commands.v1.dlq` |
| `CONSUMER_GROUP` | группа консьюмера, `trip-service` |
| `BROKER_REQUEST_TIMEOUT` | опционально, по умолчанию `2s`: таймаут обращения к брокеру и пауза перед повторной отправкой в DLQ |

## API

### HTTP

| Метод | Путь | Назначение |
|---|---|---|
| `POST` | `/api/v1/trips` | создать поездку |
| `GET` | `/api/v1/trips/{tripId}` | получить поездку |
| `POST` | `/api/v1/trips/{tripId}/finish` | завершить поездку |
| `GET` | `/health` | проверить работоспособность сервера |
| `GET` | `/ready` | проверить подключение к БД |
| `POST` | `/api/v1/trips/{tripId}/positions` | сохранить координату |
| `GET` | `/api/v1/trips/{tripId}/positions` | получить маршрут |

### gRPC

Сервис `tripgo.trip.v1.TripService` слушает `GRPC_ADDR` параллельно с HTTP. Контракт — [trip_service.proto](contracts/proto/trip/v1/trip_service.proto). Включены `grpc.health.v1.Health` и reflection.

| RPC | Запрос → ответ | Назначение |
|---|---|---|
| `CreateTrip` | `CreateTripRequest` → `Trip` | создать поездку |
| `GetTrip` | `GetTripRequest` → `Trip` | получить поездку |
| `FinishTrip` | `FinishTripRequest` → `Trip` | завершить поездку |
| `AddPosition` | `AddPositionRequest` → `Position` | сохранить координату |
| `ListPositions` | `ListPositionsRequest` → `ListPositionsResponse` | получить маршрут |

Пример для `GRPC_ADDR=:9091`, где `TRIP_ID` — UUID существующей поездки:

```sh
grpcurl -plaintext localhost:9091 list
grpcurl -plaintext -d '{"trip_id":"'"$TRIP_ID"'"}' localhost:9091 tripgo.trip.v1.TripService/GetTrip
```

### Маппинг ошибок

| Доменная ошибка | Код gRPC | Статус и `code` HTTP |
|---|---|---|
| `ValidationError` | `INVALID_ARGUMENT` | `400 invalid_request` |
| `ErrTripNotFound` | `NOT_FOUND` | `404 trip_not_found` |
| `ErrTripCompleted` | `FAILED_PRECONDITION` | `409 trip_completed` |
| `ErrDriverBusy` | `ALREADY_EXISTS` | `409 driver_busy` |
| Неожиданная ошибка | `INTERNAL` | `500 internal_error` |

Преобразование централизовано в [`internal/grpc/domainerror`](internal/grpc/domainerror) и [`internal/http/domainerror`](internal/http/domainerror). Внутренние детали клиенту не отдаются.

## Kafka: события, команды и DLQ

Топики создаёт окружение, а не сервис. Формат команд и событий — JSON; схемы и примеры — в [контрактах событий](contracts/events/README.md).

| Топик | Кто пишет / читает | Ключ | Заголовки |
|---|---|---|---|
| `trip.events.v1` | Сервис публикует `TripCompletedEvent`; читают внешние потребители | `trip_id` | `event_type: trip.completed`, `event_id` (тот же UUID, что и в теле), `content-type: application/json` |
| `trip.commands.v1` | Команду `CreateTripCommand` можно отправить из Redpanda Console; читает группа `trip-service` | `driver_id` | `content-type: application/json`; для идемпотентности используется `command_id` **из тела**, а не ключ Kafka |
| `trip.commands.v1.dlq` | Consumer отправляет необработанную запись; разбирает оператор | Исходный ключ | Исходные заголовки плюс `dlq.reason`, `dlq.error`, `dlq.original_topic`, `dlq.original_partition`, `dlq.original_offset`, `dlq.occurred_at` |

В DLQ тело сохраняется без изменений. `dlq.reason` — `processing_failed`, `dlq.error` — причина ошибки (при декодировании — без сырых значений полей), `dlq.occurred_at` — время в UTC. Контекст трассировки, если он есть, передаётся через `traceparent` и при необходимости `tracestate`.

### Обработка команд и ошибок

```mermaid
flowchart TD
    Read["Запись из партиции"] --> Handle["Разбор, валидация и вызов usecase"]
    Handle -->|"Поездка создана или command_id уже обработан"| Commit["Коммит offset + 1"]
    Handle -->|"Ошибка"| DLQ["Публикация исходной записи в DLQ"]
    DLQ -->|"Брокер подтвердил запись"| Commit
    DLQ -->|"Ошибка записи"| Wait["Не коммитим; пауза BROKER_REQUEST_TIMEOUT"]
    Wait -->|"Партиция всё ещё назначена"| DLQ
    Wait -->|"Остановка или ребалансировка"| Stop["Выход без коммита"]
    Commit -->|"Успех"| Read
    Commit -->|"Ошибка коммита"| Rejoin["Новое назначение; чтение с позиции группы"]
```

Бизнес-обработка ошибочной команды не повторяется. При недоступном DLQ повторяется только отправка уже подготовленного сообщения; другие партиции продолжают работать. Первая ошибка отправки логируется как `Warn`, подтверждённая отправка в DLQ — как `Error`. Если процесс остановился до коммита или брокер записал сообщение, но подтверждение потерялось, запись в DLQ может продублироваться. Такие дубли можно сопоставить по исходному топику, партиции и оффсету.

Для ручной проверки откройте Redpanda Console по ссылке из `tripgoctl connect`: отправьте валидную команду с ключом `driver_id`, затем повтор с тем же `command_id`, затем битую запись. Должна появиться одна поездка, а ошибочная запись — в DLQ. Завершите поездку через `FinishTrip` или HTTP `POST /api/v1/trips/{tripId}/finish`: в `trip.events.v1` должно появиться событие `trip.completed`. Команды `rpk` для чтения топиков и просмотра лага группы печатает `tripgoctl connect`.

## Архитектура и слои

- `internal/domain`: доменные модели (`Trip`), бизнес-правила для доменных моделей (переход статусов, валидация) и доменные ошибки (`ErrTripNotFound`, `ErrDriverBusy` и т.д.).

   *Зависимости:* не зависит от транспорта и БД; использует стандартную библиотеку и UUID-тип.

- `internal/usecase`: бизнес-логика. Принимает сырые данные, вызывает методы домена, оборачивает операции записи в транзакции.

   *Зависимости:* зависит от интерфейсов репозиториев и менеджера транзакций (объявлены в `contract.go` рядом с юзкейсом). Не зависит от транспортного слоя и не импортирует БД напрямую.

- `internal/http`: транспортный слой. Содержит хендлеры, middleware и маппер ошибок (`domainerror`). Преобразует HTTP-запросы в вызовы юзкейсов и обратно.

   *Зависимости:* зависит от `internal/usecase` и `internal/generated` (типы из OpenAPI). Не импортирует `internal/repository` и `internal/infra` напрямую.

- `internal/repository`: реализация доступа к PostgreSQL через `pgx` и `squirrel`.

   *Зависимости:* зависит от `internal/domain` (чтобы возвращать доменные ошибки) и `internal/infra/postgres/transaction` (для работы с `DBTX`). Не содержит бизнес-логики.

- `internal/grpc`: gRPC-сервер, интерцепторы, конвертация protobuf и маппинг ошибок. Вызывает те же usecase, что и HTTP.

- `internal/consumer/tripcommands`: разбирает и валидирует JSON-команду, преобразует её в запрос usecase; не управляет брокером и оффсетами.

- `internal/infra`: пул PostgreSQL, менеджер транзакций, логгер и OpenTelemetry. В `internal/infra/kafka` — producer, consumer-группа, DLQ и сбор лага.

- `internal/container`: связывает пул, репозитории, usecase, оба транспорта и фоновые компоненты; `cmd/service` запускает серверы и управляет остановкой.

- `internal/gateway/push`: gRPC-клиент Push Service. Интерфейс объявлен у потребителя (`worker/positions`).

- `internal/worker/positions`: сканер, `pendingSet`, worker pool. Зависит от интерфейсов репозитория, gateway и метрик.

- `internal/model`: общие структуры между слоями (`StaleTrip`).

### Где объявлены интерфейсы и почему

Интерфейсы зависимостей объявлены у потребителей, а не рядом с реализациями. Например, `finish` объявляет интерфейс публикации события, воркер — интерфейс Push-гейтвея, а HTTP и gRPC — интерфейсы вызываемых usecase.

1. **Интерфейсы в `usecase`**: в файлах `contract.go` рядом с юзкейсами (например, `internal/usecase/trip/create/contract.go`) объявлены узкие интерфейсы `tripRepository` и `txManager`.

   *Почему там:* юзкейс как потребитель формулирует, что именно ему нужно от базы данных (например, только метод `Save`). Это делает код гибким, упрощает мокирование в тестах и позволяет менять реализацию БД без изменения бизнес-логики.

2. **Интерфейс `DBTX`**: объявлен в `internal/infra/postgres/transaction`.

   *Почему там:* он является инфраструктурной абстракцией над пулом и транзакцией. Репозиторий использует его, чтобы не знать, работает ли он в транзакции или напрямую с пулом.

Правильность направления зависимостей проверяется линтером `depguard` (правила описаны в `.golangci.yml`).

## Опрос устаревших поездок

```mermaid
flowchart TD
    subgraph Trigger ["Триггер (Сканер)"]
        Ticker(["Таймер POSITION_CHECK_INTERVAL"])
        Scanner["Сканер (1 горутина)"]
        Ticker -- "Каждый тик" --> Scanner
    end

    subgraph Database ["PostgreSQL"]
        DB_Trips[("trips")]
        DB_Positions[("trip_positions")]
    end

    subgraph Deduplication ["Очередь и Дедупликация"]
        PendingSet{"pendingSet <br/>(map + mutex)"}
        Queue[["Очередь (канал) <br/> POSITION_QUEUE_SIZE"]]
    end

    subgraph WorkerPool ["Worker Pool (POSITION_WORKERS)"]
        W1["Воркер 1"]
        W2["Воркер N"]
    end

    subgraph External ["Внешний сервис"]
        Push["Push Service"]
    end

    Scanner -- "1. SQL: SELECT stale trips" --> DB_Trips
    Scanner -- "2. TryAdd (дедупликация)" --> PendingSet
    Scanner -- "3. Неблокирующая постановка" --> Queue

    Scanner -. "Если очередь полна (default)" .-> Drop["tripgo.stale_checks{result='dropped'} <br/> + Warn лог <br/> (снятие резерва)"]
    
    Queue -- "4. Забирают задачи" --> W1
    Queue -- "4. Забирают задачи" --> W2
    W1 -- "5. Захват задачи" --> PendingSet
    W2 -- "5. Захват задачи" --> PendingSet
    W1 -- "6. gRPC SendPush (REQUEST_POSITION)" --> Push
    W2 -- "6. gRPC SendPush (REQUEST_POSITION)" --> Push
    W1 -- "7. Снятие резерва после запроса" --> PendingSet
    W2 -- "7. Снятие резерва после запроса" --> PendingSet

    Coord(["HTTP POST /positions или gRPC AddPosition"]) -- "Пришла координата <br/> (Cancel)" --> PendingSet
    W1 -. "Если задача отменена" .-> Cancelled["tripgo.position_requests{result='cancelled'}"]
    
    classDef db fill:#f9f,stroke:#333,stroke-width:2px;
    classDef external fill:#bbf,stroke:#333,stroke-width:2px;
    classDef worker fill:#dfd,stroke:#333,stroke-width:2px;
    classDef warn fill:#fdd,stroke:#333,stroke-width:1px,stroke-dasharray: 5 5;
    
    class DB_Trips,DB_Positions db;
    class Push external;
    class W1,W2 worker;
    class Drop,Cancelled warn;
```

- Сканер — одна фоновая горутина. На каждом тике (`POSITION_CHECK_INTERVAL`) выполняет один SQL-запрос: выбирает active-поездки, у которых `COALESCE(last_position_at, started_at)` старше `POSITION_STALE_AFTER`. Сортировка - от самых давно молчащих.

- Дедупликация - перед постановкой в очередь сканер проверяет `pendingSet` (map под mutex). Если поездка уже там - `tripgo.stale_checks{result="duplicate"}`, повторно не ставим.

- Очередь - буферизованный канал на `POSITION_QUEUE_SIZE` задач.

- Воркеры — `POSITION_WORKERS` горутин. Воркер захватывает задачу под мьютексом, вызывает Push Service с таймаутом `PUSH_REQUEST_TIMEOUT` и только после обработки снимает резерв.

- При успешном сохранении координаты через HTTP или gRPC usecase вызывает `pendingSet.Cancel(trip_id)`. Ещё не начатая задача помечается отменённой: воркер отбросит её с `result="cancelled"`. Уже начатый вызов Push не отменяется и продолжает блокировать повторную постановку.

Что произойдёт при исчерпании очереди:

Если канал полон, сканер не блокируется: поездка не ставится в очередь, из `pendingSet` удаляется, инкрементится `tripgo.stale_checks{result="dropped"}`, пишется Warn-лог. Поездка не теряется: она остаётся устаревшей в БД и попадёт в выборку на следующем тике.

## Принятые в этой работе решения

### Два транспорта над одними usecase

HTTP и gRPC используют одни и те же экземпляры usecase. Protobuf-типы остаются в gRPC-слое, бизнес-валидация и работа с БД не дублируются. Интерцепторы gRPC стоят в порядке `Recover → Tracing → Logging → Metrics`. Для времён различаются отсутствие и явно заданное значение: `nil` не сериализуется, а `0001-01-01T00:00:00Z` возвращается как `Timestamp`, если время было задано.

### Push Service — только gRPC

Старый HTTP-гейтвей удалён, переключателя транспорта нет: окружение ЛР4 предоставляет gRPC. Интерфейс `RequestPosition` и поведение пула воркеров не изменились. Один `grpc.ClientConn` создаётся при старте и переиспользуется; каждый `SendPush` ограничен `PUSH_REQUEST_TIMEOUT`. Коды `UNAVAILABLE`, `DEADLINE_EXCEEDED` и `RESOURCE_EXHAUSTED` различимы в логах и в `rpc.client.duration`.

### Партиции, оффсеты и идемпотентность

- Используются `kafka-go` и один последовательный цикл на каждую назначенную партицию. Ключ `driver_id` направляет команды одного водителя в одну партицию; ключ `trip_id` группирует события одной поездки.
- Коммит делается вручную после обработки или подтверждённой отправки в DLQ. Kafka может доставить запись повторно, если БД уже закоммитила транзакцию, а оффсет ещё не закоммичен.
- `command_id` резервируется в `processed_commands` через `INSERT ... ON CONFLICT DO NOTHING` в одной транзакции с записью поездки и истории. Отложенный внешний ключ позволяет зарезервировать команду до вставки поездки: повтор не доходит до проверки уникальности активной поездки. При откате транзакции резерв тоже откатывается.
- При сбое DLQ ждёт только воркер этой партиции: повторяется запись в DLQ, но не создание поездки. Повторы прекращаются при остановке чтения или смене назначения партиции.

### Публикация после коммита: где может потеряться событие

Сначала `FinishTrip` фиксирует завершение поездки в PostgreSQL, затем делает одну синхронную попытку публикации с `acks=all` и ограниченным таймаутом. Ошибка публикации не откатывает поездку и не ломает успешный ответ (`200` по HTTP, `OK` по gRPC); она логируется и учитывается в `tripgo.events.published{result="error"}`.

**Окно потери — после коммита БД, до записи события в Kafka.** Если в этот момент процесс упал или брокер не принял событие, поездка останется завершённой, а событие может не появиться в топике. Если потерялось только подтверждение, запись могла уже попасть в топик: ошибка публикации не доказывает, что события там нет.

### Остановка и телеметрия

- По `SIGINT` или `SIGTERM` HTTP и gRPC прекращают принимать новые запросы и завершают текущие (`Shutdown` и `GracefulStop`). Затем останавливаются фоновые компоненты, закрываются клиенты, завершается экспорт телеметрии и закрывается пул БД. Все этапы используют общий `SHUTDOWN_TIMEOUT`; по истечении бюджета остановка принудительная.
- W3C TraceContext передаётся через метаданные gRPC и заголовки Kafka. Метрики `rpc.server.duration`, `rpc.client.duration` и `messaging.publish.duration` показывают задержки; `tripgo.events.published` и `tripgo.commands.consumed` — результаты. `tripgo.consumer.lag` считается по закоммиченным оффсетам группы и границам партиций, а не по размеру очереди в процессе.

## Принятые решения (ЛР 3)

### Индекс под stale-выборку

```sql
CREATE INDEX CONCURRENTLY IF NOT EXISTS trips_stale_check_idx
   ON trips (COALESCE(last_position_at, started_at))
   WHERE status = 'active';
```

### Сканер и очередь

- Сканер - одна горутина с time.Ticker, тики не накладываются: scan вызывается синхронно в select, следующий тик ждёт завершения предыдущего.

- Таймер подменяем через интерфейс Ticker и TickerFactory, в тестах - MockTicker.

- Очередь - буферизованный канал, постановка неблокирующая (select с default). При переполнении - `dropped` + Warn, резерв снимается.

- Дедупликация — `pendingSet` (map + sync.Mutex), доступен сканеру, воркерам и usecase сохранения координаты.

### Сохранение координаты

- `INSERT` в `trip_positions` + `UPDATE trips.last_position_at` в одной транзакции через TxManager.

- `last_position_at` обновляется через `GREATEST(COALESCE(last_position_at, $1), $1)` - старая координата не состарит поездку, сравнение в SQL, не в Go.

- Перед вставкой блокируем строку поездки (`SELECT ... FOR UPDATE`) в той же транзакции, чтобы её нельзя было завершить между проверкой и записью. Для отсутствующей поездки возвращаем `404 trip_not_found`, для завершённой — `409 trip_completed`. В ответах с поездкой `last_position_at` передаётся, если была сохранена точка.

### Worker pool и остановка

- `POSITION_WORKERS` воркеров, фиксированное число, запускаются при старте.

- `workers.active` считает только воркеров, которые обрабатывают задачу; в простое значение равно нулю. Паника при обработке задачи логируется, воркер продолжает работу.

- При остановке сканер закрывает очередь, а воркеры дочитывают её в пределах общего `SHUTDOWN_TIMEOUT`. При исчерпании бюджета незавершённые пуши отменяются.

- `goleak.VerifyTestMain` в `worker/positions`.

## Принятые решения (ЛР 2)

### Архитектура и изоляция слоёв

- Все зависимости направлены внутрь.

- Интерфейсы объявлены на стороне потребителя (в пакетах `usecase`), что позволяет легко мокать их в тестах и отвязывает бизнес-логику от реализации.

- Ошибки маппятся в application/problem+json в одном месте (`internal/http/domainerror`).

### Телеметрия

- Имя сервиса читается из `OTEL_SERVICE_NAME` в конфиге, остальные настройки OTel SDK читает из переменных окружения, которые экспортирует `make`.

- Для добавления `trace_id` в логи используется кастомный `traceHandler`, который переопределяет `WithAttrs`.

- Для входящего HTTP используется свой middleware трассировки: он пишет шаблон маршрута и отмечает ошибки по статусу ответа, который получает через `statusRecorder`. В ЛР3 `otelhttp` использовался для исходящих запросов Push; после перехода на gRPC он больше не нужен.

- Если коллектор недоступен, сервис продолжает работать, а ошибки экспорта логируются в JSON.
- `http.route` в метриках — шаблон chi, для неизвестных путей используется `unknown`. `tripgo.trips.active` читается из БД при сборе метрик.

## Принятые решения (ЛР 1)

### Уровень изоляции

`Read Committed`. 

Причины выбора:

- создание поездки защищено от гонки частичным уникальным индексом;
- завершение поездки защищено от гонки условием `WHERE status = 'active'` в `UPDATE`;
- более строгая изоляция избыточна, при этом нужно будет учитывать возможность ошибки сериализации.

### Менеджер транзакций

`Manager` реализует интерфейс `TxManager` c методом `Do`. `Do(ctx, fn)` открывает транзакцию и кладёт её в контекст.
Репозиторий выбирает исполнителя запроса через `db.GetExecutor(ctx, r.pool)`; этот метод возвращает объект интерфейса `DBTX` (транзакцию, если она лежит в контексте, иначе пул соединений).
Таким образом репозиторий не знает, через что выполняет запросы.

Создание поездки пишет в `trips` и `trip_status_history` в одной транзакции (начиная с ЛР2 ею управляет usecase). Если второй `INSERT` падает, первый откатывается.

### Запрет двух активных поездок у водителя

Частичный уникальный индекс:

```sql
CREATE UNIQUE INDEX trips_one_active_for_driver_idx ON trips (driver_id)
   WHERE status = 'active';
```

Это ограничение на уровне БД, при котором из двух параллельных `INSERT` поездки для одного и того же `driver_id` успешно выполнится только один запрос, а второй получит `23505 (unique_violation)`.