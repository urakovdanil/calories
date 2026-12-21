package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/api/httpapi/mocks"
	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
)

const normJSON = `{"protein":"160","fat":"70","carbs":"250"}`

var sevenNormsJSON = "[" + strings.Repeat(normJSON+",", 6) + normJSON + "]"

func sevenNorms() []diary.DayNorm {
	days := make([]diary.DayNorm, diary.WeekDays)
	for i := range days {
		days[i] = diary.DayNorm{Protein: "160", Fat: "70", Carbs: "250"}
	}
	return days
}

func TestProgramsAPI(t *testing.T) {
	t.Parallel()
	listed := diary.Programs{List: []diary.Program{{StartDate: "2026-12-21", Days: sevenNorms()}}, Version: 3}
	listedJSON := `{"programs":[{"start_date":"2026-12-21","days":` + sevenNormsJSON + `}],"version":3}`
	createBody := `{"program":{"start_date":"2026-12-21","days":` + sevenNormsJSON + `},"version":2}`
	input := diary.ProgramInput{StartDate: "2026-12-21", Days: sevenNorms()}
	tests := []struct {
		name, method, path, body string
		setup                    func(d *mocks.IDiary)
		wantCode                 int
		wantBody                 string
	}{
		{
			name: "list", method: http.MethodGet, path: "/api/programs",
			setup: func(d *mocks.IDiary) {
				d.EXPECT().Programs(mock.Anything).Return(listed, nil).Once()
			},
			wantCode: http.StatusOK, wantBody: listedJSON,
		},
		{
			name: "empty list is an array", method: http.MethodGet, path: "/api/programs",
			setup: func(d *mocks.IDiary) {
				d.EXPECT().Programs(mock.Anything).Return(diary.Programs{List: []diary.Program{}}, nil).Once()
			},
			wantCode: http.StatusOK, wantBody: `{"programs":[],"version":0}`,
		},
		{
			name: "list fails", method: http.MethodGet, path: "/api/programs",
			setup: func(d *mocks.IDiary) {
				d.EXPECT().Programs(mock.Anything).Return(diary.Programs{}, io.ErrUnexpectedEOF).Once()
			},
			wantCode: http.StatusInternalServerError,
			wantBody: `{"error":"internal","message":"Не удалось выполнить запрос. Попробуйте ещё раз."}`,
		},
		{
			name: "create", method: http.MethodPost, path: "/api/programs", body: createBody,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().CreateProgram(mock.Anything, input, int64(2)).Return(listed, nil).Once()
			},
			wantCode: http.StatusOK, wantBody: listedJSON,
		},
		{
			name: "create invalid", method: http.MethodPost, path: "/api/programs", body: createBody,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().CreateProgram(mock.Anything, input, int64(2)).
					Return(diary.Programs{}, entity.Invalid("Заполните Б, Ж и У для всех семи дней.")).Once()
			},
			wantCode: http.StatusBadRequest,
			wantBody: `{"error":"invalid_input","message":"Заполните Б, Ж и У для всех семи дней."}`,
		},
		{
			name: "create conflict", method: http.MethodPost, path: "/api/programs", body: createBody,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().CreateProgram(mock.Anything, input, int64(2)).Return(diary.Programs{}, entity.ErrConflict).Once()
			},
			wantCode: http.StatusConflict, wantBody: `{"error":"conflict","message":"` + programsConflict + `"}`,
		},
		{
			name: "create on a taken start date", method: http.MethodPost, path: "/api/programs", body: createBody,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().CreateProgram(mock.Anything, input, int64(2)).Return(diary.Programs{}, entity.ErrAlreadyExists).Once()
			},
			wantCode: http.StatusConflict,
			wantBody: `{"error":"already_exists","message":"Запись с такой датой уже есть. Обновите страницу и проверьте данные."}`,
		},
		{
			name: "create without version", method: http.MethodPost, path: "/api/programs",
			body: `{"program":{"start_date":"2026-12-21","days":[]}}`, setup: func(*mocks.IDiary) {}, wantCode: http.StatusBadRequest,
			wantBody: `{"error":"bad_request","message":"Некорректный запрос. Обновите страницу и повторите."}`,
		},
		{
			name: "unknown field in a day", method: http.MethodPost, path: "/api/programs",
			body:  `{"program":{"start_date":"2026-12-21","days":[{"protein":"1","kcal":"2"}]},"version":2}`,
			setup: func(*mocks.IDiary) {}, wantCode: http.StatusBadRequest,
			wantBody: `{"error":"bad_request","message":"Некорректный запрос. Обновите страницу и повторите."}`,
		},
		{
			name: "delete", method: http.MethodDelete, path: "/api/programs/2026-12-21", body: `{"version":3}`,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().DeleteProgram(mock.Anything, "2026-12-21", int64(3)).Return(diary.Programs{List: []diary.Program{}, Version: 4}, nil).Once()
			},
			wantCode: http.StatusOK, wantBody: `{"programs":[],"version":4}`,
		},
		{
			name: "delete a missing version", method: http.MethodDelete, path: "/api/programs/2026-12-21", body: `{"version":3}`,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().DeleteProgram(mock.Anything, "2026-12-21", int64(3)).Return(diary.Programs{}, entity.ErrNotFound).Once()
			},
			wantCode: http.StatusNotFound,
			wantBody: `{"error":"not_found","message":"Запись не найдена: возможно, её уже удалили в другом окне. Обновите страницу."}`,
		},
		{
			name: "delete conflict", method: http.MethodDelete, path: "/api/programs/2026-12-21", body: `{"version":3}`,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().DeleteProgram(mock.Anything, "2026-12-21", int64(3)).Return(diary.Programs{}, entity.ErrConflict).Once()
			},
			wantCode: http.StatusConflict, wantBody: `{"error":"conflict","message":"` + programsConflict + `"}`,
		},
		{
			name: "delete a bad date", method: http.MethodDelete, path: "/api/programs/21.12.2026", body: `{"version":3}`,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().DeleteProgram(mock.Anything, "21.12.2026", int64(3)).Return(diary.Programs{}, entity.Invalid("Укажите корректную дату.")).Once()
			},
			wantCode: http.StatusBadRequest, wantBody: `{"error":"invalid_input","message":"Укажите корректную дату."}`,
		},
		{
			name: "delete without version", method: http.MethodDelete, path: "/api/programs/2026-12-21", body: `{}`,
			setup: func(*mocks.IDiary) {}, wantCode: http.StatusBadRequest,
			wantBody: `{"error":"bad_request","message":"Некорректный запрос. Обновите страницу и повторите."}`,
		},
		{
			name: "PUT is not a create", method: http.MethodPut, path: "/api/programs", body: createBody,
			setup: func(*mocks.IDiary) {}, wantCode: http.StatusNotFound,
			wantBody: `{"error":"not_found","message":"Не найдено."}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := mocks.NewIDiary(t)
			tt.setup(d)
			h := newTestHandler(t, d)
			c := login(t, h)

			rec := do(h, tt.method, tt.path, tt.body, c)

			require.Equal(t, tt.wantCode, rec.Code)
			require.JSONEq(t, tt.wantBody, rec.Body.String())
			require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		})
	}
}

func TestCrossOriginProgramWritesRefused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, method, path, origin string
	}{
		{name: "create from another site", method: http.MethodPost, path: "/api/programs", origin: "https://evil.test"},
		{name: "delete from another site", method: http.MethodDelete, path: "/api/programs/2026-12-21", origin: "https://evil.test"},
		{name: "create without an origin", method: http.MethodPost, path: "/api/programs"},
		{name: "delete without an origin", method: http.MethodDelete, path: "/api/programs/2026-12-21"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newTestHandler(t, mocks.NewIDiary(t))
			c := login(t, h)
			req := httptest.NewRequest(tt.method, "https://diary.test"+tt.path, strings.NewReader(`{"version":0}`))
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			req.AddCookie(c)
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			require.Equal(t, http.StatusForbidden, rec.Code)
		})
	}
}
