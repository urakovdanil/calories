# Скелеты

Шаблоны для копирования. Везде `<domain>` заменяется на имя домена, `vN` - на версию
(например, `v1`), `Xxx` - на имя операции в CamelCase. Один файл на метод в каждом слое.

## entity/<domain>/<method>.go

```go
package <domain>

import (
	"time"

	"module/internal/app/entity/auth"
)

type XxxRequest struct {
	Repository string `validate:"required"`
	ObjectKey  string `validate:"required,objectkey"`
	User       string `validate:"required"`
	TokenData  auth.TokenClaims
}

type XxxResponse struct {
	ID        string
	Revision  int64
	CreatedAt time.Time
	CreatedBy string
}
```

Кросс-валидация:

```go
var (
	errEmptyRepository = fmt.Errorf("repository field is empty")
	errDuplicateKey    = fmt.Errorf("object key is duplicated in the request")
)

func (r *XxxRequest) Validate() error {
	if len(r.Repository) == 0 {
		return errEmptyRepository
	}
	seen := make(map[string]struct{}, len(r.Items))
	for _, item := range r.Items {
		if _, ok := seen[item.Key]; ok {
			return errDuplicateKey
		}
		seen[item.Key] = struct{}{}
	}
	return nil
}
```

Доменный enum:

```go
type State string

const (
	StateDraft    State = "DRAFT"
	StateApproved State = "APPROVED"
)

var transitionMap = map[State][]State{
	StateDraft: {StateApproved},
}

func (s State) IsValid() error {
	if _, ok := transitionMap[s]; ok {
		return nil
	}
	return fmt.Errorf("%w: unknown state %s", entity.ErrInvalidArgument, s)
}

func (s State) ValidateTransition(to State) error {
	if err := s.IsValid(); err != nil {
		return err
	}
	if !slices.Contains(transitionMap[s], to) {
		return fmt.Errorf("%w: %s cannot transition to %s", entity.ErrInvalidArgument, s, to)
	}
	return nil
}
```

## usecase/<domain>/vN/usecase.go

```go
package v1

import (
	"context"

	"github.com/go-playground/validator/v10"
	"module/internal/app/entity/<domain>"
	"module/internal/app/validation"
	"module/platform/tracer-go/logger"
)

type iStorage interface {
	Xxx(ctx context.Context, req *<domain>.XxxRequest) (*<domain>.XxxResponse, error)
}

type Settings struct {
	Storage iStorage `validate:"required"`
}

type UseCase struct {
	v       *validator.Validate
	storage iStorage
	logger  *logger.ComponentLogger
}

func New(_ context.Context, settings Settings) (*UseCase, error) {
	v, err := validation.New()
	if err != nil {
		return nil, err
	}
	if err := v.Struct(settings); err != nil {
		return nil, err
	}
	return &UseCase{
		v:       v,
		storage: settings.Storage,
		logger:  logger.MustComponentLogger("<domain>-v1-usecase"),
	}, nil
}
```

Метод usecase:

```go
package v1

import (
	"context"
	"fmt"

	"module/internal/app/entity"
	"module/internal/app/entity/<domain>"
)

func (uc *UseCase) Xxx(ctx context.Context, req *<domain>.XxxRequest) (*<domain>.XxxResponse, error) {
	if err := uc.v.Struct(req); err != nil {
		return nil, fmt.Errorf("%w: %v", entity.ErrInvalidArgument, err)
	}
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", entity.ErrInvalidArgument, err)
	}
	if req.StateTo == <domain>.StateReleased {
		return nil, fmt.Errorf("%w: use dedicated release handler", entity.ErrInvalidArgument)
	}

	return uc.storage.Xxx(ctx, req)
}
```

## adapter/db/<domain>/vN/storage.go

```go
package v1

import (
	"context"

	"module/internal/app/infrastructure/postgresql"
	"module/internal/app/validation"
	"module/platform/tracer-go/logger"
)

type Settings struct {
	DB postgresql.IClient `validate:"required"`
}

type Storage struct {
	pg     postgresql.IClient
	logger *logger.ComponentLogger
}

func New(_ context.Context, settings Settings) (*Storage, error) {
	v, err := validation.New()
	if err != nil {
		return nil, err
	}
	if err := v.Struct(settings); err != nil {
		return nil, err
	}
	return &Storage{
		pg:     settings.DB,
		logger: logger.MustComponentLogger("<domain>-v1-storage"),
	}, nil
}
```

Метод адаптера (запись):

```go
package v1

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"module/internal/app/adapter/db"
	"module/internal/app/entity/<domain>"
	"module/internal/app/infrastructure/postgresql"
	pgTypes "module/internal/app/infrastructure/postgresql/types"
	"module/platform/go/database-pg/v2/roles"
)

func (s *Storage) Xxx(ctx context.Context, req *<domain>.XxxRequest) (*<domain>.XxxResponse, error) {
	tx, err := s.pg.BeginTx(ctx, postgresql.ReadCommittedOpts, pgTypes.WithRole(roles.RoleWrite))
	if err != nil {
		return nil, err
	}
	defer func() {
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			s.logger.Errorf(ctx, "unable to rollback tx: %v", rbErr)
		}
	}()

	if _, err := tx.Exec(ctx, `
		UPDATE <schema>.<table> SET state = $1 WHERE id = $2`, req.State, req.ID); err != nil {
		return nil, db.ToEntityError(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &<domain>.XxxResponse{ID: req.ID}, nil
}
```

Чтение набора:

```go
type row struct {
	IdentityKey string `db:"identity_key"`
	Content     []byte `db:"content"`
}

rows, err := tx.Query(ctx, `SELECT identity_key, content FROM <schema>.<table> WHERE id = $1`, req.ID)
if err != nil {
	return nil, db.ToEntityError(err)
}
itemRows, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByName[row])
if err != nil {
	return nil, db.ToEntityError(err)
}
```

`queries.go`:

```go
const (
	selectOneQ = `
SELECT id, name FROM <schema>.<table> WHERE id = $1`
)
```

## api/<domain>/vN/service.go

```go
package <domain>service

import (
	"context"

	"module/internal/app/entity/<domain>"
	"module/internal/app/validation"
	desc "module/internal/pb/.../<domain>/vN"
	"module/platform/scratch"
)

type iUseCase interface {
	Xxx(ctx context.Context, req *<domain>.XxxRequest) (*<domain>.XxxResponse, error)
}

type iAuthUseCase interface {
	IsDeveloper(ctx context.Context, repo string) error
}

type Settings struct {
	UseCase     iUseCase     `validate:"required"`
	AuthUseCase iAuthUseCase `validate:"required"`
}

type Implementation struct {
	uc     iUseCase
	authUC iAuthUseCase

	desc.UnimplementedXxxServiceServer
}

func NewXxxService(settings *Settings) (*Implementation, error) {
	v, err := validation.New()
	if err != nil {
		return nil, err
	}
	if err := v.Struct(settings); err != nil {
		return nil, err
	}
	return &Implementation{uc: settings.UseCase, authUC: settings.AuthUseCase}, nil
}

func (i *Implementation) GetDescription() scratch.ServiceDesc {
	return desc.NewXxxServiceServiceDesc(i)
}
```

## api/<domain>/vN/<method>.go

```go
package <domain>service

import (
	"context"

	"module/internal/app/api/<domain>/vN/convert"
	desc "module/internal/pb/.../<domain>/vN"
)

func (i *Implementation) Xxx(ctx context.Context, req *desc.XxxRequest) (*desc.XxxResponse, error) {
	tokenData, err := i.authUC.TokenData(ctx)
	if err != nil {
		return nil, toGRPCStatusError(err)
	}

	entityReq := convert.XxxRequestToEntity(req, *tokenData)

	if err := i.authUC.IsDeveloper(ctx, entityReq.Repository); err != nil {
		return nil, toGRPCStatusError(err)
	}

	resp, err := i.uc.Xxx(ctx, entityReq)
	if err != nil {
		return nil, toGRPCStatusError(err)
	}

	return convert.XxxResponseToGRPCResp(resp), nil
}
```

## api/<domain>/vN/convert/<method>.go

```go
package convert

import (
	"module/internal/app/entity/<domain>"
	desc "module/internal/pb/.../<domain>/vN"
)

func XxxRequestToEntity(req *desc.XxxRequest, tokenData auth.TokenClaims) *<domain>.XxxRequest {
	return &<domain>.XxxRequest{
		Repository: req.GetRepository(),
		User:       tokenData.Username,
		TokenData:  tokenData,
	}
}

func XxxResponseToGRPCResp(resp *<domain>.XxxResponse) *desc.XxxResponse {
	return &desc.XxxResponse{
		Id:       resp.ID,
		Revision: resp.Revision,
	}
}
```

## api/<domain>/vN/errors.go

```go
package <domain>service

import (
	"errors"

	"module/internal/app/entity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func toGRPCStatusError(err error) error {
	code := codes.Internal
	if errors.Is(err, entity.ErrNotFound) {
		code = codes.NotFound
	}
	if errors.Is(err, entity.ErrInvalidArgument) {
		code = codes.InvalidArgument
	}
	if errors.Is(err, entity.ErrPermissionDenied) {
		code = codes.PermissionDenied
	}
	if errors.Is(err, entity.ErrAlreadyExists) {
		code = codes.InvalidArgument
	}
	return status.Error(code, err.Error())
}
```

## infra/<client>/<client>.go

```go
package <client>

type IClient interface {
	Do(ctx context.Context, req Request) (Response, error)
}

type iAppProvider interface {
	Config() config.RealtimeConfigTypedClient
	Secret() config.RealtimeConfigClient
}

func New(ctx context.Context, app iAppProvider, opts ...Option) (*Client, error) {
	client, err := newClient(ctx, app.Config(), app.Secret(), opts...)
	if err != nil {
		return nil, err
	}
	closer.AddSync(client.Close)
	return client, nil
}
```

## worker/<name>/worker.go

```go
package <name>

import (
	"context"
	"sync"
	"time"

	"module/internal/app/validation"
	"module/platform/tracer-go/logger"
)

type iReader interface {
	ListKeys(ctx context.Context) ([]string, error)
}

type iStore interface {
	Apply(ctx context.Context, key string) error
}

var workerLogger = sync.OnceValue(func() *logger.ComponentLogger {
	return logger.MustComponentLogger("<name>-worker")
})

type Settings struct {
	Reader       iReader       `validate:"required"`
	Store        iStore        `validate:"required"`
	PollInterval time.Duration `validate:"gt=0"`
}

type Worker struct {
	reader       iReader
	store        iStore
	pollInterval time.Duration
	logger       *logger.ComponentLogger
}

func New(_ context.Context, settings Settings) (*Worker, error) {
	v, err := validation.New()
	if err != nil {
		return nil, err
	}
	if err := v.Struct(settings); err != nil {
		return nil, err
	}
	return &Worker{
		reader:       settings.Reader,
		store:        settings.Store,
		pollInterval: settings.PollInterval,
		logger:       workerLogger(),
	}, nil
}

func (w *Worker) Run(ctx context.Context) {
	w.poll(ctx)

	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.poll(ctx)
		}
	}
}

func (w *Worker) poll(ctx context.Context) {
	if err := w.iterate(ctx); err != nil {
		w.logger.Errorf(ctx, "<name> iteration: %v", err)
	}
}

func (w *Worker) iterate(ctx context.Context) error {
	keys, err := w.reader.ListKeys(ctx)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if ctx.Err() != nil {
			return nil
		}
		if err := w.store.Apply(ctx, key); err != nil {
			w.logger.Errorf(ctx, "<name>: apply %q: %v", key, err)
		}
	}
	return nil
}
```

## cmd/<svc>/main.go (фрагмент)

```go
func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	app, err := scratch.New(opts...)
	if err != nil {
		logger.Fatalf(ctx, "can't create app: %v", err)
	}

	pgCli, err := postgresql.New(ctx, "<cluster>", app)
	if err != nil {
		logger.Fatalf(ctx, "unable to init postgres: %v", err)
	}

	storage, err := <domain>StorageV1.New(ctx, <domain>StorageV1.Settings{DB: pgCli})
	if err != nil {
		logger.Fatalf(ctx, "unable to init storage: %v", err)
	}

	useCase, err := <domain>UseCaseV1.New(ctx, <domain>UseCaseV1.Settings{Storage: storage})
	if err != nil {
		logger.Fatalf(ctx, "unable to init usecase: %v", err)
	}

	impl, err := <domain>Service.NewXxxService(&<domain>Service.Settings{
		UseCase:     useCase,
		AuthUseCase: authUseCase,
	})
	if err != nil {
		logger.Fatalf(ctx, "unable to init service: %v", err)
	}

	if err := app.Run(impl); err != nil {
		logger.Fatalf(context.Background(), "can't run app: %v", err)
	}
}
```
