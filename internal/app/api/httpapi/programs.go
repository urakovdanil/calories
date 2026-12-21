package httpapi

import (
	"errors"
	"net/http"

	"calorie_tracker/internal/app/entity/diary"
)

type programsResponse struct {
	Programs []diary.Program `json:"programs"`
	Version  int64           `json:"version"`
}

func writePrograms(w http.ResponseWriter, ps diary.Programs) {
	writeJSON(w, programsResponse{Programs: ps.List, Version: ps.Version})
}

func (a *diaryAPI) programs(w http.ResponseWriter, r *http.Request) {
	ps, err := a.uc.Programs(r.Context())
	if err != nil {
		a.fail(w, r, err, "")
		return
	}
	writePrograms(w, ps)
}

type createProgramRequest struct {
	Program diary.ProgramInput `json:"program"`
	Version *int64             `json:"version"`
}

const programsConflict = "Программа тренера изменилась в другом окне. Нажмите «Загрузить заново», проверьте версии и повторите."

func (a *diaryAPI) createProgram(w http.ResponseWriter, r *http.Request) {
	var req createProgramRequest
	if err := decode(w, r, &req); err != nil || req.Version == nil {
		a.fail(w, r, errors.Join(errBadRequest, err), "")
		return
	}
	ps, err := a.uc.CreateProgram(r.Context(), req.Program, *req.Version)
	if err != nil {
		a.fail(w, r, err, programsConflict)
		return
	}
	writePrograms(w, ps)
}

type deleteProgramRequest struct {
	Version *int64 `json:"version"`
}

// deleteProgram removes the version whose start date is in the path.
func (a *diaryAPI) deleteProgram(w http.ResponseWriter, r *http.Request) {
	var req deleteProgramRequest
	if err := decode(w, r, &req); err != nil || req.Version == nil {
		a.fail(w, r, errors.Join(errBadRequest, err), "")
		return
	}
	ps, err := a.uc.DeleteProgram(r.Context(), r.PathValue("start_date"), *req.Version)
	if err != nil {
		a.fail(w, r, err, programsConflict)
		return
	}
	writePrograms(w, ps)
}
