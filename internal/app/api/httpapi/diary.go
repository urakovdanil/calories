package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
)

type iDiary interface {
	List(ctx context.Context) (diary.Snapshot, error)
	Save(ctx context.Context, in diary.EntryInput, version int64) (diary.Snapshot, bool, error)
	Preferences(ctx context.Context) (diary.Preferences, error)
	SavePreferences(ctx context.Context, order []string, version int64) (diary.Preferences, error)
	Programs(ctx context.Context) (diary.Programs, error)
	CreateProgram(ctx context.Context, in diary.ProgramInput, version int64) (diary.Programs, error)
	DeleteProgram(ctx context.Context, startDate string, version int64) (diary.Programs, error)
}

type diaryAPI struct {
	uc  iDiary
	log *slog.Logger
}

// maxBody bounds every JSON request: one entry, one tile order or one
// program.
const maxBody = 8 << 10

type entriesResponse struct {
	Entries []diary.Entry `json:"entries"`
	Version int64         `json:"version"`
	Updated *bool         `json:"updated,omitempty"` // only after a save
}

func (a *diaryAPI) list(w http.ResponseWriter, r *http.Request) {
	snap, err := a.uc.List(r.Context())
	if err != nil {
		a.fail(w, r, err, "")
		return
	}
	writeJSON(w, entriesResponse{Entries: snap.Entries, Version: snap.Version})
}

type saveEntryRequest struct {
	Entry   diary.EntryInput `json:"entry"`
	Version *int64           `json:"version"`
}

const entriesConflict = "История изменилась в другом окне. Нажмите «Обновить историю», проверьте данные и сохраните ещё раз."

// save writes the entry of the date in the path; a date in the body is ignored.
func (a *diaryAPI) save(w http.ResponseWriter, r *http.Request) {
	var req saveEntryRequest
	if err := decode(w, r, &req); err != nil || req.Version == nil {
		a.fail(w, r, errors.Join(errBadRequest, err), "")
		return
	}
	req.Entry.Date = r.PathValue("date")
	snap, updated, err := a.uc.Save(r.Context(), req.Entry, *req.Version)
	if err != nil {
		a.fail(w, r, err, entriesConflict)
		return
	}
	writeJSON(w, entriesResponse{Entries: snap.Entries, Version: snap.Version, Updated: &updated})
}

type preferencesBody struct {
	MetricOrder []string `json:"metric_order"`
	Version     *int64   `json:"version"`
}

func (a *diaryAPI) preferences(w http.ResponseWriter, r *http.Request) {
	p, err := a.uc.Preferences(r.Context())
	if err != nil {
		a.fail(w, r, err, "")
		return
	}
	writeJSON(w, preferencesBody{MetricOrder: p.MetricOrder, Version: &p.Version})
}

const preferencesConflict = "Порядок изменился в другом окне. Загрузите сохранённый порядок и повторите перестановку."

func (a *diaryAPI) savePreferences(w http.ResponseWriter, r *http.Request) {
	var req preferencesBody
	if err := decode(w, r, &req); err != nil || req.Version == nil {
		a.fail(w, r, errors.Join(errBadRequest, err), "")
		return
	}
	p, err := a.uc.SavePreferences(r.Context(), req.MetricOrder, *req.Version)
	if err != nil {
		a.fail(w, r, err, preferencesConflict)
		return
	}
	writeJSON(w, preferencesBody{MetricOrder: p.MetricOrder, Version: &p.Version})
}

var errBadRequest = errors.New("bad request")

// decode reads one JSON object of at most maxBody bytes into v.
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data")
	}
	return nil
}

// fail answers err as {"error": code, "message": text for the user}.
// conflict is the message of entity.ErrConflict. Anything unexpected is
// logged and answered 500 without detail.
func (a *diaryAPI) fail(w http.ResponseWriter, r *http.Request, err error, conflict string) {
	var tooBig *http.MaxBytesError
	var invalid *entity.ValidationError
	switch {
	case errors.As(err, &tooBig):
		jsonError(w, http.StatusRequestEntityTooLarge, "too_large", "Слишком большой запрос.")
	case errors.Is(err, errBadRequest):
		jsonError(w, http.StatusBadRequest, "bad_request", "Некорректный запрос. Обновите страницу и повторите.")
	case errors.As(err, &invalid):
		jsonError(w, http.StatusBadRequest, "invalid_input", invalid.Msg)
	case errors.Is(err, entity.ErrConflict) && conflict != "":
		jsonError(w, http.StatusConflict, "conflict", conflict)
	case errors.Is(err, entity.ErrAlreadyExists):
		jsonError(w, http.StatusConflict, "already_exists", "Запись с такой датой уже есть. Обновите страницу и проверьте данные.")
	case errors.Is(err, entity.ErrNotFound):
		jsonError(w, http.StatusNotFound, "not_found", "Запись не найдена: возможно, её уже удалили в другом окне. Обновите страницу.")
	default:
		a.log.Error("request failed", "path", r.URL.Path, "err", err)
		jsonError(w, http.StatusInternalServerError, "internal", "Не удалось выполнить запрос. Попробуйте ещё раз.")
	}
}

// writeJSON answers 200 with v, which is never cached.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, code int, errCode, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": errCode, "message": message})
}
