package domain

import "github.com/google/uuid"

// Figure is an image extracted from a source PDF/PPT with a vision-generated
// caption. The object itself lives in SeaweedFS; URL is a short-lived
// presigned link filled in by the service layer.
type Figure struct {
	ID           uuid.UUID  `json:"id"`
	CourseID     uuid.UUID  `json:"course_id"`
	LessonID     *uuid.UUID `json:"lesson_id,omitempty"`
	FileID       uuid.UUID  `json:"file_id"`
	PageNo       *int       `json:"page_no,omitempty"`
	Width        *int       `json:"width,omitempty"`
	Height       *int       `json:"height,omitempty"`
	Caption      string     `json:"caption"`
	CaptionModel string     `json:"-"`
	Bbox         []byte     `json:"-"`
	ObjectKey    string     `json:"-"`
	Sha256       string     `json:"-"`
	URL          string     `json:"url,omitempty"`
}
