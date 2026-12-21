# Скелеты тестов и моков

Шаблоны для копирования. Заменяйте `<domain>`, `<Method>`, `<Module>` под задачу. Пакет теста
совпадает с пакетом кода; моки подключаются из подпапки `mocks`.

## gRPC-хендлер

```go
package <domain>service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"<Module>/internal/app/api/<domain>/v1/mocks"
	"<Module>/internal/app/entity"
	"<Module>/internal/app/entity/auth"
	"<Module>/internal/app/entity/<domain>"
	desc "<Module>/internal/pb/.../<domain>/v1"
)

func TestImplementation_<Method>(t *testing.T) {
	t.Parallel()

	tokenData := &auth.TokenClaims{Username: "user"}
	req := &desc.<Method>Request{Repository: "repo"}
	entityReq := &<domain>.<Method>Request{
		Repository: "repo",
		User:       "user",
		TokenData:  *tokenData,
	}

	tests := []struct {
		name         string
		mockBehavior func(uc *mocks.ConfigsUseCase, authUC *mocks.AuthUseCase)
		wantCode     codes.Code
		wantResp     *desc.<Method>Response
	}{
		{
			name: "no token data",
			mockBehavior: func(_ *mocks.ConfigsUseCase, authUC *mocks.AuthUseCase) {
				authUC.EXPECT().TokenData(mock.Anything).Return(nil, entity.ErrPermissionDenied)
			},
			wantCode: codes.PermissionDenied,
		},
		{
			name: "not developer",
			mockBehavior: func(_ *mocks.ConfigsUseCase, authUC *mocks.AuthUseCase) {
				authUC.EXPECT().TokenData(mock.Anything).Return(tokenData, nil)
				authUC.EXPECT().IsDeveloper(mock.Anything, "repo").Return(entity.ErrPermissionDenied)
			},
			wantCode: codes.PermissionDenied,
		},
		{
			name: "usecase error",
			mockBehavior: func(uc *mocks.ConfigsUseCase, authUC *mocks.AuthUseCase) {
				authUC.EXPECT().TokenData(mock.Anything).Return(tokenData, nil)
				authUC.EXPECT().IsDeveloper(mock.Anything, "repo").Return(nil)
				uc.EXPECT().<Method>(mock.Anything, entityReq).Return(nil, entity.ErrNotFound)
			},
			wantCode: codes.NotFound,
		},
		{
			name: "success",
			mockBehavior: func(uc *mocks.ConfigsUseCase, authUC *mocks.AuthUseCase) {
				authUC.EXPECT().TokenData(mock.Anything).Return(tokenData, nil)
				authUC.EXPECT().IsDeveloper(mock.Anything, "repo").Return(nil)
				uc.EXPECT().<Method>(mock.Anything, entityReq).
					Return(&<domain>.<Method>Response{ID: "id"}, nil)
			},
			wantCode: codes.OK,
			wantResp: &desc.<Method>Response{Id: "id"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockUC := new(mocks.ConfigsUseCase)
			mockAuth := new(mocks.AuthUseCase)
			tt.mockBehavior(mockUC, mockAuth)

			impl := &Implementation{uc: mockUC, authUC: mockAuth}
			resp, err := impl.<Method>(context.Background(), req)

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

## service_test.go: конструктор и GetDescription

```go
package <domain>service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"<Module>/internal/app/api/<domain>/v1/mocks"
	desc "<Module>/internal/pb/.../<domain>/v1"
)

func TestNew<Service>Service(t *testing.T) {
	t.Parallel()

	mockUC := new(mocks.ConfigsUseCase)
	mockAuth := new(mocks.AuthUseCase)

	tests := []struct {
		name     string
		settings *Settings
		wantErr  bool
	}{
		{
			name:     "success",
			settings: &Settings{ConfigUseCase: mockUC, AuthUseCase: mockAuth},
		},
		{
			name:     "nil usecase",
			settings: &Settings{AuthUseCase: mockAuth},
			wantErr:  true,
		},
		{
			name:     "nil settings",
			settings: nil,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			impl, err := New<Service>Service(tt.settings)
			if tt.wantErr {
				require.Error(t, err)
				require.Nil(t, impl)
				return
			}

			require.NoError(t, err)
			require.Same(t, tt.settings.ConfigUseCase, impl.uc)
			require.Same(t, tt.settings.AuthUseCase, impl.authUC)
		})
	}
}

func TestImplementation_GetDescription(t *testing.T) {
	t.Parallel()

	impl := &Implementation{uc: new(mocks.ConfigsUseCase), authUC: new(mocks.AuthUseCase)}
	description := impl.GetDescription()

	require.NotNil(t, description)
	require.IsType(t, (*desc.ConfigServiceServiceDesc)(nil), description)
}
```

## errors_test.go: маппинг доменных ошибок в gRPC-коды

```go
package <domain>service

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"<Module>/internal/app/entity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestToGRPCStatusError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want codes.Code
	}{
		{name: "invalid argument", err: entity.ErrInvalidArgument, want: codes.InvalidArgument},
		{name: "invalid argument wrapped", err: fmt.Errorf("%w: bad request", entity.ErrInvalidArgument), want: codes.InvalidArgument},
		{name: "not found", err: entity.ErrNotFound, want: codes.NotFound},
		{name: "permission denied", err: entity.ErrPermissionDenied, want: codes.PermissionDenied},
		{name: "internal", err: entity.ErrInternal, want: codes.Internal},
		{name: "unknown", err: errors.New("unexpected"), want: codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, status.Code(toGRPCStatusError(tt.err)))
		})
	}
}
```

## convert: конверсия proto <-> entity

```go
package convert

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"<Module>/internal/app/entity/auth"
	"<Module>/internal/app/entity/<domain>"
	desc "<Module>/internal/pb/.../<domain>/v1"
)

func Test<Method>RequestToEntity(t *testing.T) {
	t.Parallel()

	tokenData := auth.TokenClaims{Username: "user"}

	tests := []struct {
		name string
		req  *desc.<Method>Request
		want *<domain>.<Method>Request
	}{
		{
			name: "without optional field",
			req:  &desc.<Method>Request{Repository: "repo"},
			want: &<domain>.<Method>Request{
				Repository: "repo",
				User:       "user",
				TokenData:  tokenData,
			},
		},
		{
			name: "with optional field",
			req:  &desc.<Method>Request{Repository: "repo", Comment: proto.String("text")},
			want: &<domain>.<Method>Request{
				Repository: "repo",
				Comment:    "text",
				User:       "user",
				TokenData:  tokenData,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, <Method>RequestToEntity(tt.req, tokenData))
		})
	}
}

func Test<Method>ResponseToGRPCResp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		resp *<domain>.<Method>Response
		want *desc.<Method>Response
	}{
		{
			name: "success",
			resp: &<domain>.<Method>Response{ID: "id", Revision: 2},
			want: &desc.<Method>Response{Id: "id", Rev: 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.EqualExportedValues(t, tt.want, <Method>ResponseToGRPCResp(tt.resp))
		})
	}
}
```

## entity: Validate()

```go
package <domain>

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test<Request>_Validate(t *testing.T) {
	t.Parallel()

	validVersionID := "00000000-0000-0000-0000-000000000001"

	tests := []struct {
		name            string
		req             <Request>
		wantErrContains string
	}{
		{
			name: "success",
			req:  <Request>{Repository: "repo", VersionID: validVersionID},
		},
		{
			name:            "empty repository",
			req:             <Request>{VersionID: validVersionID},
			wantErrContains: "repository field is empty",
		},
		{
			name:            "invalid uuid",
			req:             <Request>{Repository: "repo", VersionID: "bad"},
			wantErrContains: "VersionID must be a valid uuid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.req.Validate()
			if tt.wantErrContains != "" {
				require.ErrorContains(t, err, tt.wantErrContains)
				return
			}
			require.NoError(t, err)
		})
	}
}

func ptr[T any](v T) *T {
	return &v
}
```

## entity: чистая функция и доменный enum

```go
package <domain>

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func Test<Func>(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "success", input: "a", want: "A"},
		{name: "empty", input: "", wantErr: ErrInvalidArgument},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := <Func>(tt.input)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Empty(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestVersionState_ValidateTransition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		from    VersionState
		to      VersionState
		wantErr bool
	}{
		{name: "draft to testing", from: StateDraft, to: StateTesting},
		{name: "forbidden arc", from: StateDraft, to: StateApproved, wantErr: true},
		{name: "terminal from", from: StateReleased, to: StateDraft, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.from.ValidateTransition(tt.to)
			if tt.wantErr {
				require.ErrorIs(t, err, entity.ErrInvalidArgument)
				return
			}
			require.NoError(t, err)
		})
	}
}
```

## usecase

```go
package v1

import (
	"context"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"<Module>/internal/app/entity"
	"<Module>/internal/app/entity/<domain>"
	"<Module>/internal/app/usecase/<domain>/v1/mocks"
)

func TestUseCase_<Method>(t *testing.T) {
	t.Parallel()

	valid := &<domain>.<Method>Request{Repository: "repo"}
	wantResp := &<domain>.<Method>Response{ID: "id"}

	tests := []struct {
		name         string
		req          *<domain>.<Method>Request
		mockBehavior func(storage *mocks.IStorage)
		wantErr      bool
		wantResp     *<domain>.<Method>Response
	}{
		{
			name:         "invalid input",
			req:          &<domain>.<Method>Request{},
			mockBehavior: func(_ *mocks.IStorage) {},
			wantErr:      true,
		},
		{
			name: "storage error",
			req:  valid,
			mockBehavior: func(storage *mocks.IStorage) {
				storage.EXPECT().<Method>(mock.Anything, valid).Return(nil, entity.ErrNotFound)
			},
			wantErr: true,
		},
		{
			name: "success",
			req:  valid,
			mockBehavior: func(storage *mocks.IStorage) {
				storage.EXPECT().<Method>(mock.Anything, valid).Return(wantResp, nil)
			},
			wantResp: wantResp,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockStorage := new(mocks.IStorage)
			tt.mockBehavior(mockStorage)

			uc := &UseCase{v: validator.New(), storage: mockStorage}
			res, err := uc.<Method>(context.Background(), tt.req)

			if tt.wantErr {
				require.Error(t, err)
				require.Nil(t, res)
			} else {
				require.NoError(t, err)
				require.Equal(t, tt.wantResp, res)
			}
			mockStorage.AssertExpectations(t)
		})
	}
}
```

## adapter/db с моками pgx

Перед написанием добавьте нужные интерфейсы в `.mockery.yaml` и перегенерируйте моки.
`selectOneQ` - package-level константа запроса из `queries.go`.

```go
package v1

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"<Module>/internal/app/adapter/db/<domain>/v1/mocks"
	"<Module>/internal/app/entity"
	"<Module>/internal/app/infrastructure/postgresql"
	"<Module>/platform/go/database-pg/v2/roles"
)

func TestStorage_<Method>(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		mockBehavior func(client *mocks.IClient, tx *mocks.Tx, row *mocks.Row)
		wantErr      bool
		wantErrIs    error
	}{
		{
			name: "begin tx error",
			mockBehavior: func(client *mocks.IClient, _ *mocks.Tx, _ *mocks.Row) {
				client.EXPECT().BeginTx(mock.Anything, postgresql.ReadCommittedOpts, mock.Anything).
					Return(nil, errors.New("tx err"))
			},
			wantErr: true,
		},
		{
			name: "no rows",
			mockBehavior: func(client *mocks.IClient, tx *mocks.Tx, row *mocks.Row) {
				client.EXPECT().BeginTx(mock.Anything, postgresql.ReadCommittedOpts, mock.Anything).
					Return(tx, nil)
				tx.EXPECT().QueryRow(mock.Anything, selectOneQ, "id").Return(row)
				row.EXPECT().Scan(mock.Anything, mock.Anything).Return(pgx.ErrNoRows)
				tx.EXPECT().Rollback(mock.Anything).Return(nil)
			},
			wantErrIs: entity.ErrNotFound,
		},
		{
			name: "success",
			mockBehavior: func(client *mocks.IClient, tx *mocks.Tx, row *mocks.Row) {
				client.EXPECT().BeginTx(mock.Anything, postgresql.ReadCommittedOpts, mock.Anything).
					Return(tx, nil)
				tx.EXPECT().QueryRow(mock.Anything, selectOneQ, "id").Return(row)
				row.EXPECT().Scan(mock.Anything, mock.Anything).
					Run(func(dest ...any) {
						*(dest[0].(*string)) = "id"
					}).Return(nil)
				tx.EXPECT().Commit(mock.Anything).Return(nil)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := new(mocks.IClient)
			tx := new(mocks.Tx)
			row := new(mocks.Row)
			tt.mockBehavior(client, tx, row)

			storage := &Storage{pg: client}
			_, err := storage.<Method>(context.Background(), "id")

			if tt.wantErrIs != nil {
				require.ErrorIs(t, err, tt.wantErrIs)
			} else if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			client.AssertExpectations(t)
			tx.AssertExpectations(t)
			row.AssertExpectations(t)
		})
	}
}
```

Для списков используйте `mocks.Rows`:

```go
rows.EXPECT().Next().Return(true).Once()
rows.EXPECT().Next().Return(false).Once()
rows.EXPECT().Scan(mock.Anything).Return(nil).Once()
rows.EXPECT().Err().Return(nil).Once()
rows.EXPECT().Close().Return()
```

## .mockery.yaml: добавление интерфейса

```yaml
packages:
  <Module>/internal/app/api/<domain>/v1:
    config:
      dir: "{{.InterfaceDirRelative}}/mocks"
    interfaces:
      iUseCase:
        config:
          mockname: UseCase
      iAuthUseCase:
        config:
          mockname: AuthUseCase
  <Module>/internal/app/usecase/<domain>/v1:
    config:
      dir: "{{.InterfaceDirRelative}}/mocks"
    interfaces:
      iStorage:
        config:
          mockname: IStorage
```

Для моков pgx добавьте пакет `github.com/jackc/pgx/v5` с интерфейсами `Tx`, `Row`, `Rows`,
`BatchResults`, а `postgresql.IClient` - по пути его пакета. После правки конфига
перегенерируйте моки и закоммитьте результат.
