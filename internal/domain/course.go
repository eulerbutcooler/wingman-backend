package domain

import (
	"time"

	"github.com/google/uuid"
)

type Course struct {
	ID             uuid.UUID `json:"id"`
	Title          string    `json:"title"`
	Description    string    `json:"description"`
	Rank           string    `json:"rank"`
	// Branches lists every specialization catalogue this subject appears in
	// (aeo, alo, avr_al, avr_ae, avr_aw, avr_ar). A shared subject is stored
	// once and shown in each of them.
	Branches       []string  `json:"branches"`
	InstructorID   uuid.UUID `json:"instructor_id"`
	Published      bool      `json:"published"`
	// Associated is true when the requesting instructor linked this course to
	// their profile. Only populated by instructor-scoped list queries.
	Associated     bool      `json:"associated,omitempty"`
	PublishPending bool      `json:"publish_pending,omitempty"`
	ThumbnailKey   string    `json:"thumbnail_key,omitempty"`
	// ThumbnailURL is a short-lived presigned URL derived from ThumbnailKey.
	ThumbnailURL string    `json:"thumbnail_url,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
