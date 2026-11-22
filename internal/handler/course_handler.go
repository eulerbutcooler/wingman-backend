package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/Amanyd/backend/internal/service"
	"github.com/Amanyd/backend/pkg/apierr"
	"github.com/Amanyd/backend/pkg/validator"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type CourseHandler struct {
	svc *service.CourseService
}

type createCourseRequest struct {
	Title       string   `json:"title"       validate:"required,min=2"`
	Description string   `json:"description" validate:"required"`
	Rank        string   `json:"rank"`
	Branches    []string `json:"branches"`
}

func (h *CourseHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createCourseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid json"))
		return
	}
	if err := validator.ValidateStruct(req); err != nil {
		apierr.WriteJSON(w, err)
		return
	}

	if req.Rank == "" {
		req.Rank = "officer"
	}

	claims := GetClaims(r)
	course, err := h.svc.Create(r.Context(), req.Title, req.Description, req.Rank, claims.UserID, req.Branches)
	if err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusCreated, course)
}

func (h *CourseHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	claims := GetClaims(r)
	course, err := h.svc.GetByID(r.Context(), id, string(claims.Role), claims.UserID)
	if err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusOK, course)
}

// ThumbnailURL returns a fresh presigned URL for the course thumbnail. The
// frontend proxies the image through the app server, so the URL is never
// exposed to the browser.
func (h *CourseHandler) ThumbnailURL(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	claims := GetClaims(r)
	course, err := h.svc.GetByID(r.Context(), id, string(claims.Role), claims.UserID)
	if err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	if course.ThumbnailURL == "" {
		apierr.WriteJSON(w, apierr.NotFound("course thumbnail not found"))
		return
	}

	apierr.WriteData(w, http.StatusOK, map[string]string{"url": course.ThumbnailURL})
}

// GetContent returns lessons with their files, topics, and lesson quiz in one
// response. The course player and roadmap use this instead of fetching each
// lesson's files/topics separately.
func (h *CourseHandler) GetContent(w http.ResponseWriter, r *http.Request) {
	courseID, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	claims := GetClaims(r)
	if _, err := h.svc.GetByID(r.Context(), courseID, string(claims.Role), claims.UserID); err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}

	content, err := h.svc.GetCourseContent(r.Context(), courseID)
	if err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusOK, content)
}

// ListMaterials exposes the subject-level reference files to both students
// and instructors. The hidden lesson itself is never returned.
func (h *CourseHandler) ListMaterials(w http.ResponseWriter, r *http.Request) {
	courseID, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	claims := GetClaims(r)
	if _, err := h.svc.GetByID(r.Context(), courseID, string(claims.Role), claims.UserID); err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}

	files, err := h.svc.ListMaterialsFiles(r.Context(), courseID)
	if err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusOK, files)
}

func (h *CourseHandler) List(w http.ResponseWriter, r *http.Request) {
	claims := GetClaims(r)

	if claims.Role == "instructor" {
		courses, err := h.svc.ListForInstructor(r.Context(), claims.UserID)
		if err != nil {
			apierr.WriteJSON(w, mapDomainError(err))
			return
		}
		apierr.WriteData(w, http.StatusOK, courses)
		return
	}

	allCourses, err := h.svc.ListAll(r.Context())
	if err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}

	published := make([]domain.Course, 0, len(allCourses))
	for _, c := range allCourses {
		if c.Published {
			published = append(published, c)
		}
	}
	apierr.WriteData(w, http.StatusOK, published)
}

// MasterCatalog lists the master instructor's courses with a per-instructor
// associated flag, so an instructor can tick the subjects they want on their
// profile.
func (h *CourseHandler) MasterCatalog(w http.ResponseWriter, r *http.Request) {
	claims := GetClaims(r)
	courses, err := h.svc.ListMasterCatalog(r.Context(), claims.UserID)
	if err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusOK, courses)
}

func (h *CourseHandler) Associate(w http.ResponseWriter, r *http.Request) {
	courseID, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}
	claims := GetClaims(r)
	if err := h.svc.Associate(r.Context(), courseID, claims.UserID); err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusOK, map[string]string{"status": "associated"})
}

func (h *CourseHandler) Disassociate(w http.ResponseWriter, r *http.Request) {
	courseID, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}
	claims := GetClaims(r)
	if err := h.svc.Disassociate(r.Context(), courseID, claims.UserID); err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusOK, map[string]string{"status": "disassociated"})
}

type updateCourseRequest struct {
	Title       string   `json:"title"       validate:"required,min=2"`
	Description string   `json:"description" validate:"required"`
	Rank        string   `json:"rank"`
	Branches    []string `json:"branches"`
}

func (h *CourseHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	var req updateCourseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid json"))
		return
	}
	if err := validator.ValidateStruct(req); err != nil {
		apierr.WriteJSON(w, err)
		return
	}

	if req.Rank == "" {
		req.Rank = "officer"
	}

	claims := GetClaims(r)
	course, err := h.svc.Update(r.Context(), id, claims.UserID, req.Title, req.Description, req.Rank, req.Branches)
	if err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusOK, course)
}

const maxThumbnailBytes = 2 << 20

func (h *CourseHandler) UploadThumbnail(w http.ResponseWriter, r *http.Request) {
	courseID, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxThumbnailBytes+(1<<20))
	if err := r.ParseMultipartForm(maxThumbnailBytes); err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("thumbnail must be 2 MB or smaller"))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("thumbnail")
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("thumbnail file is required"))
		return
	}
	defer file.Close()

	if header.Size > maxThumbnailBytes {
		apierr.WriteJSON(w, apierr.BadRequest("thumbnail must be 2 MB or smaller"))
		return
	}

	buf := make([]byte, 512)
	n, err := file.Read(buf)
	if err != nil && err != io.EOF {
		apierr.WriteJSON(w, apierr.Internal("could not read thumbnail"))
		return
	}

	contentType := http.DetectContentType(buf[:n])
	if len(buf) >= 12 && string(buf[0:4]) == "RIFF" && string(buf[8:12]) == "WEBP" {
		contentType = "image/webp"
	}

	var ext string
	switch contentType {
	case "image/jpeg":
		ext = "jpg"
	case "image/png":
		ext = "png"
	case "image/webp":
		ext = "webp"
	default:
		apierr.WriteJSON(w, apierr.BadRequest("thumbnail must be PNG, JPG, or WEBP"))
		return
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		apierr.WriteJSON(w, apierr.Internal("could not read thumbnail"))
		return
	}

	claims := GetClaims(r)
	course, err := h.svc.UploadThumbnail(
		r.Context(),
		courseID,
		claims.UserID,
		file,
		header.Size,
		contentType,
		ext,
	)
	if err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}

	apierr.WriteData(w, http.StatusOK, course)
}

func (h *CourseHandler) Finalize(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	claims := GetClaims(r)
	if err := h.svc.Finalize(r.Context(), id, claims.UserID); err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusOK, map[string]string{"status": "finalized"})
}

func (h *CourseHandler) Publish(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	claims := GetClaims(r)
	if err := h.svc.Publish(r.Context(), id, claims.UserID); err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusOK, map[string]string{"status": "published"})
}

// GenerateContent creates slides, question banks and quizzes without
// publishing the subject. The instructor uploads supporting PDFs/PPTs first.
func (h *CourseHandler) GenerateContent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	claims := GetClaims(r)
	if err := h.svc.GenerateContent(r.Context(), id, claims.UserID); err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	apierr.WriteData(w, http.StatusAccepted, map[string]string{"status": "generating"})
}

func (h *CourseHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "courseId"))
	if err != nil {
		apierr.WriteJSON(w, apierr.BadRequest("invalid course id"))
		return
	}

	claims := GetClaims(r)
	if err := h.svc.Delete(r.Context(), id, claims.UserID); err != nil {
		apierr.WriteJSON(w, mapDomainError(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
