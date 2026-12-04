# TripGo: лабораторная работа 3

HTTP-cервис поездок.

## Требования

- Go 1.24+
- tripgoctl
- Docker
- make

## Запуск

### 1. Поднять окружение
```sh
tripgoctl cluster start
tripgoctl environment start
tripgoctl connect
```

### 2. Накатить миграции
```sh
make migrate
```

### 3. Запустить сервис
```sh
make run
```

### Другие команды `make`

- `make generate`: кодогенерация из OpenAPI (в `internal/generated/api.gen.go`) и обновление моков через `go generate`
- `make migrate-down`: откатить последнюю миграцию
- `make migrate-status`: статус миграций
- `make test`: запустить unit-тесты с -race и выводом покрытия
- `make test-integration`: запустить интеграционные тесты (требуется поднятая БД)
- `make lint`: запустить golangci-lint (линтер)

## Переменные окружения (см. `.env.example`)

| Переменная | Описание |
|---|---|
| `HTTP_ADDR` | адрес HTTP-сервера, например `:8080` |
| `DATABASE_URL` | строка подключения к PostgreSQL |
| `DATABASE_MAX_CONNS` | максимальный размер пула |
| `DATABASE_MIN_CONNS` | минимальный размер пула |
| `DATABASE_MAX_CONN_LIFETIME` | время жизни соединения |
| `DATABASE_CONNECT_TIMEOUT` | таймаут установки соединения |
| `DATABASE_QUERY_TIMEOUT` | таймаут обращения к БД, в том числе `/ready`, открытия, коммита и отката транзакции |
| `SHUTDOWN_TIMEOUT` | общий бюджет HTTP-остановки, завершения телеметрии и закрытия пула БД |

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
| `PUSH_HTTP_URL` | адрес Push Service |
| `PUSH_REQUEST_TIMEOUT` | таймаут запроса в Push Service |

## API

| Метод | Путь | Назначение |
|---|---|---|
| `POST` | `/api/v1/trips` | создать поездку |
| `GET` | `/api/v1/trips/{tripId}` | получить поездку |
| `POST` | `/api/v1/trips/{tripId}/finish` | завершить поездку |
| `GET` | `/health` | проверить работоспособность сервера |
| `GET` | `/ready` | проверить подключение к БД |
| `POST` | `/api/v1/trips/{tripId}/positions` | сохранить координату |
| `GET` | `/api/v1/trips/{tripId}/positions` | получить маршрут |

## Архитектура и слои

- `internal/domain`: доменные модели (`Trip`), бизнес-правила для доменных моделей (переход статусов, валидация) и доменные ошибки (`ErrTripNotFound`, `ErrDriverBusy` и т.д.).

   *Зависимости:* не зависит от транспортного слоя, БД и других компонент, импортирует только стандартную библиотеку.

- `internal/usecase`: бизнес-логика. Принимает сырые данные, вызывает методы домена, оборачивает операции записи в транзакции.

   *Зависимости:* зависит от интерфейсов репозиториев и менеджера транзакций (объявлены в `contract.go` рядом с юзкейсом). Не зависит от транспортного слоя и не импортирует БД напрямую.

- `internal/http`: транспортный слой. Содержит хендлеры, middleware и маппер ошибок (`domainerror`). Преобразует HTTP-запросы в вызовы юзкейсов и обратно.

   *Зависимости:* зависит от `internal/usecase` и `internal/generated` (типы из OpenAPI). Не импортирует `internal/repository` и `internal/infra` напрямую.

- `internal/repository`: реализация доступа к PostgreSQL через `pgx` и `squirrel`.

   *Зависимости:* зависит от `internal/domain` (чтобы возвращать доменные ошибки) и `internal/infra/postgres/transaction` (для работы с `DBTX`). Не содержит бизнес-логики.

- `internal/infra`: инфраструктурные компоненты (пул pgxpool, менеджер транзакций, инициализация OpenTelemetry, настройка логгера).

   *Зависимости:* зависит от `internal/config` и внешних библиотек.

- `internal/container`: composition root. Создает и связывает все зависимости (пул, репозитории, юзкейсы, хендлеры, роутер) и передает их в main.

   *Зависимости:* зависит от всех остальных пакетов. Здесь создаются конкретные реализации (например, `pgxpool.New` и репозитории).

- `internal/gateway/push`: HTTP-клиент для Push Service. Интерфейс объявлен у потребителя (`worker/positions`).

- `internal/worker/positions`: сканер, `pendingSet`, worker pool. Зависит от интерфейсов репозитория, gateway и метрик.

- `internal/model`: общие структуры между слоями (`StaleTrip`).

### Где объявлены интерфейсы и почему

Интерфейсы зависимостей объявлены там, где они используются (в пакетах `usecase`), а не там, где реализуются (в `repository` или `infra`).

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

    Scanner -- "1. SQL: SELECT stale trips <br/> (COALESCE(last_position_at, started_at) < stale_after)" --> DB_Trips
    Scanner -- "2. TryAdd (дедупликация)" --> PendingSet
    Scanner -- "3. Неблокирующая постановка" --> Queue

    Scanner -. "Если очередь полна (default)" .-> Drop["tripgo.stale_checks{result='dropped'} <br/> + Warn лог <br/> (снятие резерва)"]
    
    Queue -- "4. Забирают задачи" --> W1
    Queue -- "4. Забирают задачи" --> W2
    W1 -- "5. Захват задачи" --> PendingSet
    W2 -- "5. Захват задачи" --> PendingSet
    W1 -- "6. HTTP POST (REQUEST_POSITION)" --> Push
    W2 -- "6. HTTP POST (REQUEST_POSITION)" --> Push
    W1 -- "7. Снятие резерва после запроса" --> PendingSet
    W2 -- "7. Снятие резерва после запроса" --> PendingSet

    Coord(["POST /positions (Хендлер)"]) -- "Пришла координата <br/> (Cancel)" --> PendingSet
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

- При успешном `POST /positions` usecase вызывает `pendingSet.Cancel(trip_id)`. Ещё не начатая задача помечается отменённой: воркер отбросит её с `result="cancelled"`. Уже начатый HTTP-запрос не отменяется и продолжает блокировать повторную постановку.

Что произойдёт при исчерпании очереди:

Если канал полон, сканер не блокируется: поездка не ставится в очередь, из `pendingSet` удаляется, инкрементится `tripgo.stale_checks{result="dropped"}`, пишется Warn-лог. Поездка не теряется: она остаётся устаревшей в БД и попадёт в выборку на следующем тике.

## Принятые в этой работе решения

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

- Дедупликация - `pendingSet` (map + sync.Mutex), доступен сканеру, воркерам и хендлеру координаты.

### Сохранение координаты

- `INSERT` в `trip_positions` + `UPDATE trips.last_position_at` в одной транзакции через TxManager.

- `last_position_at` обновляется через `GREATEST(COALESCE(last_position_at, $1), $1)` - старая координата не состарит поездку, сравнение в SQL, не в Go.

- Перед вставкой блокируем строку поездки (`SELECT ... FOR UPDATE`) в той же транзакции, чтобы её нельзя было завершить между проверкой и записью. Для отсутствующей поездки возвращаем `404 trip_not_found`, для завершённой — `409 trip_completed`. В ответах с поездкой `last_position_at` передаётся, если была сохранена точка.

### Worker pool и остановка

- `POSITION_WORKERS` воркеров, фиксированное число, запускаются при старте.

- `workers.active` считает только воркеров, которые обрабатывают задачу; в простое значение равно нулю. Паника при обработке задачи логируется, воркер продолжает работу.

- При остановке HTTP-сервер дожидается текущих запросов, сканер останавливается и закрывает очередь, воркеры дочитывают её, затем закрываются клиенты и пул БД. `SHUTDOWN_TIMEOUT` общий для всех этапов; если его не хватило, отменяются и незавершённые пуши, а процесс выходит принудительно.

- `goleak.VerifyTestMain` в `worker/positions`.

## Принятые решения (ЛР 2)

### Архитектура и изоляция слоёв

- Все зависимости направлены внутрь.

- Интерфейсы объявлены на стороне потребителя (в пакетах `usecase`), что позволяет легко мокать их в тестах и отвязывает бизнес-логику от реализации.

- Ошибки маппятся в application/problem+json в одном месте (`internal/http/domainerror`).

### Телеметрия

- Имя сервиса читается из `OTEL_SERVICE_NAME` в конфиге, остальные переменные OTel SDK читает сам из .env.

- Для добавления `trace_id` в логи используется кастомный `traceHandler`, который переопределяет `WithAttrs`.

- Для входящего `Tracing` я отказалась от использования `otelhttp` (он используется для исходящих запросов в Push Service), т.к. его неудобно применять, если требуются шаблонные маршруты и кастомное отображение ошибок в спанах (бизнес-ошибки я также отмечаю в корневом спане). Используется `statusRecorder` с начальным статусом 0 (чтобы перехватывать 4xx и 5xx ошибки).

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

Создание поездки пишет в `trips` и `trip_status_history` в одном методе репозитория, который handler оборачивает в транзакцию.
Если второй `INSERT` падает, первый откатывается.

### Запрет двух активных поездок у водителя

Частичный уникальный индекс:

```sql
CREATE UNIQUE INDEX trips_one_active_for_driver_idx ON trips (driver_id)
   WHERE status = 'active';
```

Это ограничение на уровне БД, при котором из двух параллельных `INSERT` поездки для одного и того же `driver_id` успешно выполнится только один запрос, а второй получит `23505 (unique_violation)`.