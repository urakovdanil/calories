---
name: unit-testing-go
description: "Use when writing or updating Go unit tests and generating mocks - table-driven tests, testify require assertions, mockery + testify/mock, gRPC handler tests, usecase/adapter/entity/convert tests. Triggers: напиши тесты, покрой тестами, юнит-тесты, сгенерируй моки, mockery, table-driven, тест хендлера, тест usecase, тест адаптера, тест конвертации."
---

# Юнит-тесты и моки в Go

Правила и рецепты для юнит-тестов сервиса на Go. Стиль выведен из рабочей кодовой базы:
табличные тесты на анонимных структурах, `testify/require`, моки `testify/mock`, сгенерированные
mockery. Тесты изолированы от БД и сети, идут рядом с кодом и в том же пакете.

Скелеты для копирования: `references/skeletons.md`.

## Когда применять

- Нужно покрыть тестами новый хендлер, usecase, адаптер, entity или конвертер.
- Нужно сгенерировать или обновить моки по интерфейсу.
- Нужно привести существующий тест к принятому в проекте виду.
- Не применять к e2e-тестам и интеграционным тестам с реальной инфраструктурой.

## Стек

- Фреймворк - стандартный `testing`. Без `testify/suite`, BDD, ginkgo, gomock.
- Ассерты - только `github.com/stretchr/testify/require`. `testify/assert` не используется.
- Моки - `github.com/stretchr/testify/mock`, генерируются mockery v2 по `.mockery.yaml`
  (`with-expecter: true`, `outpkg: mocks`, `filename: {{.InterfaceName}}_mock.go`).
  В репозитории моки сгенерированы mockery v2.53.8. `gojuno/minimock`, `gomock`, `mockgen`
  не используются.
- Внешние зависимости (БД, сеть, Redis, docker) в юнит-тестах не поднимаются. Только моки,
  реальные структуры и фейки. Build-теги, `-short`, testcontainers не нужны.

## Запуск и линтер

```bash
go test ./...      # то же, что make test
```

- Тесты проходят без внешних инструментов и переменных окружения.
- `.golangci.pipeline.yaml` проверяет тесты (`run.tests: true`), включены `paralleltest`
  и `tparallel`. Параллельность обязательна, тест должен проходить `make lint`.
- При сомнениях прогонять `go test -race ./...`: подтесты идут параллельно.

## Файлы и имена

- Тесты лежат рядом с кодом, в том же пакете (white-box): `package configservice`,
  `package config`. Можно обращаться к неэкспортируемым полям, конструкторам, константам.
- Имя файла повторяет исходный файл: `create_version.go` -> `create_version_test.go`,
  `version_state.go` -> `version_state_test.go`.
- Специальные файлы пакета: `service_test.go` (конструктор, `GetDescription`, wiring),
  `errors_test.go` (маппинг ошибок).
- Моки - подпапка `mocks/` внутри тестируемого пакета, генерируются и коммитятся.
  Вручную не редактируются.
- `testdata/`, golden-файлы, `Benchmark*`, `Fuzz*`, `Example*` в проекте не используются.
- Имена тестов: `Test<Type>_<Method>` (`TestImplementation_CreateVersion`,
  `TestVersionState_IsValid`) или `Test<Func>` для свободных функций (`TestToEntityError`,
  `TestNewConfigService`).
- Имена кейсов короткие, на английском, с маленькой буквы, без `should`/`test`:
  `"no token data"`, `"usecase error"`, `"success"`, `"empty repository"`, `"no rows"`.

## Базовый паттерн: table-driven

Все тесты - слайс анонимных структур и вложенный `t.Run`. `t.Parallel()` вызывается и в
тесте, и в каждом подтесте; моки создаются внутри `t.Run`.

```go
func TestImplementation_CreateVersion(t *testing.T) {
	t.Parallel()

	tokenData := &auth.TokenClaims{Username: "user"}
	req := &desc.CreateVersionRequest{Repository: "repo", VersionName: "v1"}
	entityReq := &config.CreateVersionRequest{
		RepositoryName: "repo",
		VersionName:    "v1",
		User:           "user",
		TokenData:      *tokenData,
	}

	tests := []struct {
		name         string
		mockBehavior func(uc *mocks.ConfigsUseCase, authUC *mocks.AuthUseCase)
		wantCode     codes.Code
		wantResp     *desc.CreateVersionResponse
	}{
		{
			name: "no token data",
			mockBehavior: func(_ *mocks.ConfigsUseCase, authUC *mocks.AuthUseCase) {
				authUC.EXPECT().TokenData(mock.Anything).Return(nil, entity.ErrPermissionDenied)
			},
			wantCode: codes.PermissionDenied,
		},
		{
			name: "usecase error",
			mockBehavior: func(uc *mocks.ConfigsUseCase, authUC *mocks.AuthUseCase) {
				authUC.EXPECT().TokenData(mock.Anything).Return(tokenData, nil)
				authUC.EXPECT().IsDeveloper(mock.Anything, "repo").Return(nil)
				uc.EXPECT().CreateVersion(mock.Anything, entityReq).Return(nil, entity.ErrNotFound)
			},
			wantCode: codes.NotFound,
		},
		{
			name: "success",
			mockBehavior: func(uc *mocks.ConfigsUseCase, authUC *mocks.AuthUseCase) {
				authUC.EXPECT().TokenData(mock.Anything).Return(tokenData, nil)
				authUC.EXPECT().IsDeveloper(mock.Anything, "repo").Return(nil)
				uc.EXPECT().CreateVersion(mock.Anything, entityReq).
					Return(&config.CreateVersionResponse{VersionID: "version-id", Revision: 1}, nil)
			},
			wantCode: codes.OK,
			wantResp: &desc.CreateVersionResponse{VersionId: "version-id", Rev: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockUC := new(mocks.ConfigsUseCase)
			mockAuth := new(mocks.AuthUseCase)
			tt.mockBehavior(mockUC, mockAuth)

			impl := &Implementation{uc: mockUC, authUC: mockAuth}
			resp, err := impl.CreateVersion(context.Background(), req)

			if tt.wantCode != codes.OK {
				require.Error(t, err)
				require.Equal(t, tt.wantCode, status.Code(err))
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.EqualExportedValues(t, tt.wantResp, resp)
			}

			mockUC.AssertExpectations(t)
			mockAuth.AssertExpectations(t)
		})
	}
}
```

Поля таблицы:

- `name string` обязателен.
- Входные поля по смыслу: `req`, `input`, `id`, `repository`.
- `mockBehavior func(...)` настраивает моки; настройка внутри функции, без общего состояния.
- `wantErr bool` если важен только факт ошибки, `wantErr error` если нужен тип,
  `wantErrContains string` если ошибка оборачивается.
- `wantCode codes.Code` для gRPC-хендлеров, `want`/`wantResp` для результата.
- Если `mockBehavior` может быть `nil`, вызывайте его только при непустом значении.

## Параллельность

- `t.Parallel()` в тестовой функции и в каждом `t.Run`.
- Моки и разделяемые данные создаются внутри подтеста, не на уровне теста.
- Если тест меняет package-level состояние (например, подменяет функцию-переменную),
  помечайте `//nolint:tparallel` и восстанавливайте состояние через `defer`.
- На Go 1.22+ `tt := tt` не требуется.

## Ассерты

Только `require` (fail-fast) и эти формы:

```go
require.Equal(t, want, got)
require.EqualExportedValues(t, wantProto, gotProto)
require.NoError(t, err)
require.Error(t, err)
require.Nil(t, res)
require.NotNil(t, res)
require.Len(t, slice, n)
require.Empty(t, value)
require.NotEmpty(t, value)
require.ErrorIs(t, err, entity.ErrNotFound)
require.ErrorContains(t, err, "substring")
require.Contains(t, err.Error(), "substring")
require.JSONEq(t, wantJSON, gotJSON)
require.Same(t, dep, svc.field)
require.IsType(t, (*desc.ConfigServiceServiceDesc)(nil), description)
require.True(t, ok)
require.False(t, ok)
```

- Для proto-сообщений - `require.EqualExportedValues`, не `require.Equal` (у proto есть
  скрытые поля).
- Ошибки сравниваются через `require.ErrorIs` или `require.ErrorContains`, не через `==`
  и не только по `err != nil`, если контракт требует тип или код.
- Для gRPC проверяется код: `status.Code(err)` равен `tt.wantCode`; при ошибке результат `nil`.

## Тестирование gRPC-хендлеров

- Хендлер создаётся литералом `&Implementation{uc: mockUC, authUC: mockAuth}`, а не через
  конструктор: юнит-тест не проверяет wiring (для него отдельный `service_test.go`).
- Порядок ожиданий повторяет хендлер: `TokenData` -> проверка роли -> вызов usecase.
- Ожидаемый entity-запрос собирается литералом и передаётся в `EXPECT()`: так проверяется
  конверсия proto -> entity, а не только факт вызова.
- `context.Context` в ожиданиях - всегда `mock.Anything`. Бизнес-аргументы - точные значения,
  `mock.Anything` их не маскирует.
- Обязательный набор кейсов: нет token data (`PermissionDenied`), ошибка роли, ошибка usecase
  (каждый релевантный доменный тип), успех. Недостижимые ветки не тестируются.
- Проверяются только вход и выход хендлера и контракт вызовов; внутренности зависимостей
  не проверяются. Конверсия тестируется отдельно.
- В конце `AssertExpectations(t)` на каждый мок.

## Тестирование usecase

- Валидация - реальный `validation.New()` или `validator.New()`, без мока валидатора.
- Мок хранилища настраивается на те же аргументы, что передаёт usecase; `mock.Anything`
  только для контекста.
- Кейсы: невалидный вход, ошибка хранилища, доменный гард, успех.
- Конструктор тестируется отдельно: `TestNew<UseCase>` с `require.Same` на поля или
  `require.Error` на пустых `Settings`.

## Тестирование adapter/БД

- Для моков БД в `.mockery.yaml` добавляются интерфейсы `postgresql.IClient`, `pgx.Tx`,
  `pgx.Row`, `pgx.Rows`, `pgx.BatchResults`, затем генерируются моки. Сейчас в конфиге
  зарегистрированы только transport-интерфейсы, поэтому adapter-моки добавляются по мере
  необходимости.
- SQL-запросы - package-level константы (`createVersionQ`, `deleteWidgetQ`). Ожидание мока
  ссылается на ту же константу, а не на копию строки.
- Транзакция: проверяются `BeginTx`, `QueryRow`/`Exec`, `Commit`, `Rollback`, ошибка
  `Rollback`, `pgx.ErrNoRows`, `pgconn.PgError` с кодом.
- Списки: `Rows.Next` -> `true`/`false` с `.Once()`, `Rows.Scan`, `Rows.Err`.
- Batch: `SendBatch` с `mock.AnythingOfType("*pgx.Batch")`, проверка очереди в `.Run(...)`.
- Ошибку проверяйте по `require.ErrorIs` для доменной или `require.ErrorContains`,
  так как адаптер оборачивает ошибки.

## Тестирование entity, convert и чистых функций

- Без моков, только таблица и детерминированные фикстуры.
- Для конверсий: `require.Equal` для entity, `require.EqualExportedValues` для proto.
  Прото-поля-указатели собираются через `proto.String(...)`.
- Для валидации: пара valid/invalid или `wantErrContains` с текстом тега
  (`"failed on the 'required'"`).
- Для доменных enum'ов и алгоритмов: кейсы на все значения, все переходы, границы,
  ошибочные входы и стабильность (повторный вызов даёт тот же результат).
- Указатели на литералы - маленький generic-хелпер `ptr[T]` в тестовом файле пакета.

## Моки (mockery + testify/mock)

- Генерация: `mockery` из корня репозитория по `.mockery.yaml`. Файлы моков коммитятся,
  вручную не редактируются.
- Новый интерфейс: объявить его в пакете-потребителе, добавить в `.mockery.yaml`
  (`interfaces:` и при необходимости `mockname`), перегенерировать.
- Мок создаётся через `new(mocks.X)` внутри подтеста.
- Настройка только через `EXPECT()`-API (`with-expecter: true`); строковый
  `mock.On("Method", ...)` в новом коде не используется.
- `context.Context` - `mock.Anything`; опции и нетипизированные аргументы -
  `mock.Anything` или `mock.AnythingOfType(...)`.
- Побочные эффекты (заполнение out-параметров) задаются через `.Run(func(...) {...})`.
- В конце подтеста - `AssertExpectations(t)` на каждый использованный мок.
- Ошибки зависимостей - обычные `errors.New("repo err")` или доменные sentinel-ошибки.

## Данные и детерминизм

- Время - фиксированные значения: `time.Date(..., time.UTC)`, `timestamppb.New(...)`.
  `time.Now()` допустим только для непроверяемых полей.
- Повторяющиеся валидные идентификаторы можно держать package-level константой
  (`validVersionID`), остальные литералы пишутся по месту.
- Не использовать случайные значения там, где проверяется равенство.
- `time.Sleep`, реальные HTTP/gRPC-вызовы, обращения к БД и сети запрещены.
- Переменные окружения - через `t.Setenv` (восстанавливается автоматически).
- `t.Helper()` допустим в общих хелперах, но не обязателен.

## Чек-лист нового теста

1. Файл рядом с исходным, имя `*_test.go`, пакет совпадает с тестируемым.
2. Имя `Test<Type>_<Method>` или `Test<Func>`; таблица анонимных структур; `t.Run(tt.name)`.
3. `t.Parallel()` на тесте и каждом подтесте; моки создаются внутри подтеста.
4. Есть кейсы: невалидный вход, ошибка зависимости, успех; для хендлера ещё `PermissionDenied`.
5. Ассерты только `require`; proto - `EqualExportedValues`; ошибки - `ErrorIs`/`ErrorContains`.
6. Моки через `EXPECT()`, точные аргументы, `mock.Anything` только для `ctx`/опций,
   в конце `AssertExpectations(t)`.
7. Для БД проверены ветки транзакции и совпадение SQL с package-level константой.
8. Новый интерфейс добавлен в `.mockery.yaml`, моки перегенерированы и закоммичены.
9. `go test ./...` и `make lint` проходят без внешних сервисов.

## Анти-паттерны

- `testify/assert` вместо `require`, `gomock`/`minimock`, `testify/suite`.
- Тест без `t.Parallel()`, моки или общие данные на уровне теста вместо подтеста.
- `mock.On("Method", ...)` вместо `EXPECT()`, `mock.Anything` для бизнес-аргументов.
- Проверка ошибки по тексту там, где нужен тип или gRPC-код; `require.Equal` для proto.
- Хендлер, собранный через конструктор, вместо литерала; тест, лезущий во внутренности мока.
- Реальная БД/сеть/`time.Sleep`, случайные значения в проверках равенства.
- Ручная правка сгенерированных моков или забытый `.mockery.yaml` при новом интерфейсе.
- Один файл на каждый кейс вместо одного табличного теста на метод.
