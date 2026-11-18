package handler

import (
	"net/http"

	"github.com/Amanyd/backend/internal/service"
	"github.com/Amanyd/backend/pkg/apierr"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type FigureHandler struct {
	svc     *service.FigureService
	courses *service.CourseService
}

func NewFigureHandler(svc *service.FigureService, courses *service.CourseService) *FigureHandler {
	return &FigureHandler{svc: svc, courses: courses}
}

// ListByCourse returns every figure for a course with a presigned image URL
// and its caption. Slides and questions reference figures by id.
func (h *FigureHandler) ListByCourse(w http.ResponseWriter, r *http.Request) {
	courseID, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	claims := GetClaims(r)
	if _, err := h.courses.GetByID(r.Context(), courseID, string(claims.Role), claims.UserID); err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}

	figures, err := h.svc.ListByCourse(r.Context(), courseID)
	if err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusOK, figures)
}
