---
name: clean-architecture-go
description: "Use when writing, scaffolding, or reviewing layered (clean/hexagonal) Go service code - a new RPC or method end-to-end, a usecase, a DB adapter/repository method, an entity, a background worker, or the wiring in main. Triggers: напиши метод, добавь ручку, новый RPC, слой usecase, адаптер, репозиторий, entity, чистая архитектура, скелет сервиса, разложи по слоям."
---

# Clean Architecture для Go-сервиса

Набор правил и рецептов для сервиса на Go с луковичной (clean/hexagonal) архитектурой:
транспорт -> usecase -> entity, адаптеры -> entity, склейка в `main`. Правила выведены из
рабочей кодовой базы и проверены линтером. Цель - чтобы новый метод добавлялся механически,
по одному файлу на слой, без протечек зависимостей между слоями.

Скелеты для копирования: `references/skeletons.md`.

## Когда применять

- Нужно добавить RPC/метод целиком (proto -> transport -> usecase -> storage).
- Нужен новый usecase, адаптер, entity, воркер или ручная сборка зависимостей.
- Нужно проверить, не течёт ли слой (транспорт лезет в БД, entity импортирует proto и т.п.).
- Не применять к одноразовым скриптам и утилитам без слоёв.

## Правило зависимостей

```
        +-----------+     +-----------+     +--------+
        |   api     | --> |  usecase  | --> | entity |
        +-----------+     +-----------+     +--------+
                                                     ^
        +-----------+                                |
        |  adapter  | -------------------------------+
        +-----------+
                          main/wiring --> всё
```

- `entity` не зависит ни от чего, кроме stdlib и других `entity`-пакетов. Никаких proto,
  pgx, grpc, logger в entity.
- `usecase` зависит только от `entity` и объявляет **свой** интерфейс хранилища.
- `adapter` реализует интерфейс, объявленный в `usecase`, и зависит от `entity`.
- `api` (transport) знает proto и `usecase`-интерфейс, в entity кладёт только доменные модели.
- `main` - единственное место, где слои соединяются. Конструирование идёт снизу вверх:
  infra -> adapter -> usecase -> transport -> `app.Run`.

Направление стрелок неизменно: внутренний слой не импортирует внешний.

## Карта пакетов и файлов

```
cmd/<svc>/main.go                 # wiring, без бизнес-логики
internal/app/entity/<domain>/     # модели, enum'ы, валидация, доменные алгоритмы
internal/app/usecase/<domain>/vN/ # бизнес-правила + интерфейсы хранилищ
internal/app/adapter/<...>/       # БД, внешние API, хранилища
internal/app/api/<domain>/vN/     # transport: service.go, по файлу на RPC, convert/, errors.go
internal/app/infrastructure/<..>/ # тонкие обёртки над клиентами (pg, s3, cache)
internal/app/worker/<...>/        # фоновые воркеры
internal/app/validation/          # общий validator с кастомными тегами
```

Соглашения по файлам:

- **Один файл на метод/RPC в каждом слое.** `create_version.go` есть в transport, usecase
  и adapter. Так метод целиком находится одним `grep` по имени файла.
- **Shared-файлы** называются по смыслу: `service.go` (интерфейсы, Settings, конструктор),
  `usecase.go`/`storage.go` (каркас), `queries.go` (SQL-константы), `helpers.go`
  (преобразования), `errors.go` (маппинг ошибок), `<assет>.go` (общие операции над сущностью).
- Файл пакета начинается с `package x`; комментарии к экспортируемым символам обязательны
  (`// Foo ...`), тело - без пояснительных комментариев, код самодостаточен.

## Именование и конструкторы

- Конкретные типы: `UseCase`, `Storage`, `Worker`, `Implementation`, `Reader`.
- Интерфейсы - **неэкспортируемые**, с префиксом `i`, объявляются в пакете-потребителе и
  содержат минимальный набор методов: `iConfigsStorage`, `iReader`, `iInbox`, `iAuditWriter`.
  Интерфейс живёт там, где используется, а не рядом с реализацией.
- Конструктор: `func New(ctx context.Context, settings Settings) (*T, error)`.
  `ctx` нужен для инициализации (логирование, конфиг), если не нужен - `_ context.Context`.
- Настройки - структура `Settings` с тегами `validate:"required"` и валидацией в конструкторе.
- Конструкторы возвращают конкретный тип, поля структур хранят интерфейсы.

## Слой entity

- На каждый метод - пара `XxxRequest` / `XxxResponse` (или `XxxResult`, если ответ - список).
  Поля без префиксов, доменные типы, `json.RawMessage` для сырого JSON.
- Кросс-валидация, которая не выражается тегами, - метод `Validate() error` на запросе.
  Ошибки - пакетные sentinel-переменные (`errEmptyRepository`) или `fmt.Errorf` с `%w`.
- Доменные enum'ы - строковый тип + константы + методы (`IsValid`, `CanTransition`,
  `ValidateTransition`, `IsTerminal`). Таблицы переходов - `map[State][]State`.
- Доменные алгоритмы (канонизация, конфликты, diff) - отдельные подпакеты `entity/<x>`,
  чистые функции без I/O, легко тестируемые.
- Все доменные ошибки живут в `entity/errors.go`: `ErrInvalidArgument`, `ErrNotFound`,
  `ErrPermissionDenied`, `ErrAlreadyExists`, `ErrInternal`.

## Слой usecase

- В `usecase.go`: неэкспортируемый интерфейс хранилища (минимальный набор методов),
  `Settings{Storage iXxxStorage}`, `UseCase{v, storage, logger}`, `New` с валидацией Settings.
- Метод - тонкий: валидация запроса -> доменные гарды -> делегирование в storage.

```go
func (uc *UseCase) ApplyChangeOperations(ctx context.Context, req *config.ApplyObjectOperationsRequest) (*config.ApplyObjectOperationResponse, error) {
	if err := uc.v.Struct(req); err != nil {
		return nil, fmt.Errorf("%w: %v", entity.ErrInvalidArgument, err)
	}
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", entity.ErrInvalidArgument, err)
	}

	return uc.storage.ApplyChangeOperations(ctx, req)
}
```

- Если правило требует данных - оно уходит в storage, но решение (можно/нельзя) остаётся в
  usecase: проверки переходов статусов, обязательность комментария, запрет RELEASED.
- Usecase **не знает** про proto, `pgx.Tx`, SQL. Только `entity` + интерфейс хранилища.
- Кэш (cache-aside) - в usecase, поверх storage: сначала `Get`, при промахе - storage и
  `Put` при выполнении условия размера.
- `ctx` всегда первый параметр, никогда не хранится в структуре.

## Слой adapter (БД)

- Каркас: `storage.go` с `Settings{DB postgresql.IClient}`, `Storage{pg, logger}`, `New`.
- Каждый метод - **одна транзакция**:

```go
tx, err := s.pg.BeginTx(ctx, postgresql.ReadCommittedOpts, pgTypes.WithRole(roles.RoleWrite))
if err != nil {
	return nil, err
}
defer func() {
	if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
		s.logger.Errorf(ctx, "unable to rollback tx: %v", rbErr)
	}
}()
```

- Изоляция и роль: чтения - `RepeatableReadOpts` (ReadOnly) или `ReadCommittedOpts` +
  `RoleRead`; записи - `ReadCommittedOpts` + `RoleWrite`. Роль выбирает пул (read-реплика
  или мастер).
- Для сериализации конкурентных операций над одной сущностью - `pg_advisory_xact_lock`.
- `SELECT *` запрещён, колонки перечисляются явно. `FOR UPDATE` - где нужен optimistic-контроль.
- Сканирование: `tx.QueryRow(...).Scan(...)` для одной строки; `tx.Query` +
  `pgx.CollectRows(rows, pgx.RowToStructByName[T])` для набора, теги `db:"..."`.
- Ошибки БД -> `db.ToEntityError(err)` (маппинг `pgx.ErrNoRows` -> `ErrNotFound`, коды
  `pgconn.PgError` -> доменные). Затем `fmt.Errorf("%w: ...")`.
- SQL-константы - в `queries.go` пакета, конкатенация через `fmt.Sprintf` только для
  подстановки констант (например, начального статуса).
- Преобразования (hex/hash, указатели) - в `helpers.go`.
- Аудит/побочные записи пишутся **в той же транзакции**, что и основная операция.
- Коммит в конце метода; при ошибке возвращается ошибка и `defer` откатывает.
- Никакой бизнес-логики в БД (без триггеров, FK-каскадов, stored procedures).

## Слой api (transport)

- `service.go`: интерфейс usecase (`iXxxUseCase`), интерфейс auth (`iAuthUseCase`) при
  необходимости, `Settings`, `Implementation` со встроенным `desc.UnimplementedXxxServer`,
  `NewXxxService`, `GetDescription() scratch.ServiceDesc`.
- Один файл на RPC. Порядок: аутентификация/авторизация -> convert запроса в entity ->
  вызов usecase -> convert ответа в proto -> `toGRPCStatusError` на ошибках.

```go
func (i *Implementation) CreateVersion(ctx context.Context, req *desc.CreateVersionRequest) (*desc.CreateVersionResponse, error) {
	tokenData, err := i.authUC.TokenData(ctx)
	if err != nil {
		return nil, toGRPCStatusError(err)
	}

	entityReq := convert.CreateVersionRequestToEntity(req, *tokenData)

	if err = i.authUC.IsDeveloper(ctx, entityReq.RepositoryName); err != nil {
		return nil, toGRPCStatusError(err)
	}

	resp, err := i.uc.CreateVersion(ctx, entityReq)
	if err != nil {
		return nil, toGRPCStatusError(err)
	}

	return convert.CreateVersionResponseToGRPCResp(resp), nil
}
```

- `convert/` - отдельный подпакет, чистые функции `XxxToEntity` и `XxxToGRPCResp` на файл.
  Туда же мелкие хелперы (dedup, сортировка). Transport не занимается маппингом вручную.
- `errors.go`: `toGRPCStatusError` - единственное место маппинга доменных ошибок в
  `codes.*`. `ErrNotFound` -> NotFound, `ErrInvalidArgument`/`ErrAlreadyExists` ->
  InvalidArgument, `ErrPermissionDenied` -> PermissionDenied, иначе Internal.
- Read-хендлеры не обязательно трогают `TokenData`; write-хендлеры достают actor из контекста.

## Wiring (`cmd/<svc>/main.go`)

- Никакой логики, только создание и связывание: `scratch.New` -> config -> infra-клиенты ->
  adapters -> usecases -> service implementations -> `app.Run(impl...)`.
- Ошибки инициализации - `logger.Fatalf(ctx, ...)`, fail fast.
- Всё необязательное включается по env/конфигу и регистрируется в `closer` для graceful
  shutdown, воркеры поднимаются отдельной горутиной с отменой по `context.WithCancel`.

## Фоновые воркеры

- `Settings` с валидацией (`gt=0` для интервалов/размеров), `Worker`, `New`, `Run(ctx)`.
- `Run` - цикл: один проход сразу, затем `time.NewTicker(pollInterval)`, выход по `ctx.Done()`.
- Интерфейсы внешних зависимостей (`iReader`, `iInbox`) объявляются в пакете воркера.
- Логгер - `sync.OnceValue`, чтобы не плодить экземпляры.
- Ошибки классифицируются: постоянные (невалидный вход) -> карантин; транзиентные ->
  backoff и reschedule; исчерпание попыток -> failed. Проход не роняет процесс.

## Infrastructure

- Тонкая обёртка над внешним клиентом за интерфейсом (`IClient`), конструктор возвращает
  конкретный тип, конфиг и секреты берутся через RTC/`Secret()`, закрытие - через `closer`.
- Инфраструктура не содержит доменных правил; таймауты обязательны на каждый внешний вызов.

## Сквозные правила

- **Ошибки**: `%w`, lowercase, `errors.Is/As`, без проглатывания. На границе - маппинг в
  gRPC-код один раз.
- **Валидация**: общий `validation.New()` с кастомными тегами; структурные теги на
  request-структурах, кросс-полевые проверки - метод `Validate()`.
- **Контекст**: первый параметр, не хранится в структурах, передаётся во все блокирующие
  вызовы, таймаут на внешние вызовы и запросы в БД.
- **Современный stdlib**: `slices`, `maps`, `cmp`, `min`/`max`, `for i := range n`,
  `sync.OnceValue`, capacity-хинты для известных размеров.
- **Импорты** - `goimports`; код обязан проходить `make lint` (включены `revive`, `gosec`,
  `errcheck`, `exhaustive`, `mnd`, `nestif` и др., `govet` с `shadow`).
- **Тесты**: моки генерируются mockery по `.mockery.yaml` (`with-expecter`), ассерты -
  testify. Стиль самих тестов не навязывается этим скиллом.

## Чек-лист нового метода end-to-end

1. Контракт: `api/<domain>/vN/*.proto`, `make fast-generate`, проверить символы в `internal/pb`.
2. entity: `XxxRequest`/`XxxResponse`, теги `validate`, при необходимости `Validate()`.
3. usecase: метод в интерфейсе хранилища, файл метода, при необходимости доменные гарды.
4. adapter: файл метода, транзакция с изоляцией и ролью, `ToEntityError`, shared SQL.
5. transport: файл RPC (auth -> convert -> usecase -> convert -> toGRPCStatusError).
6. convert: `XxxToEntity` и `XxxToGRPCResp` отдельным файлом.
7. wiring: если появился новый storage/usecase - добавить в `main`.
8. `go build ./...`, `go vet`, `make lint`, прогон затронутых тестов.

## Анти-паттерны

- Proto/generated типы в `usecase` или `entity`; `pgx.Tx`/SQL в `usecase`.
- Бизнес-решение (можно/нельзя) в transport или adapter вместо usecase.
- Хранилище, знающее про proto; transport, руками собирающий доменные структуры.
- Экспортированный интерфейс рядом с реализацией вместо пакета-потребителя.
- `SELECT *`, отсутствие таймаута, отсутствие роли/изоляции у транзакции.
- Логика в `main`, «универсальные» абстракции на один вызов, спекулятивные настройки.
- Размазывание одного метода по случайным файлам вместо пары `method.go` в каждом слое.
