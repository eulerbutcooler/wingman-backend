package domain

import (
	"time"

	"github.com/google/uuid"
)

type IngestStatus string

const (
	IngestPending    IngestStatus = "pending"
	IngestProcessing IngestStatus = "processing"
	IngestReady      IngestStatus = "ready"
	IngestFailed     IngestStatus = "failed"
)

type FileType string

const (
	FileTypePDF   FileType = "pdf"
	FileTypePPT   FileType = "ppt"
	FileTypeDOCX  FileType = "docx"
	FileTypeVideo FileType = "video"
)

type FileAsset struct {
	ID           uuid.UUID    `json:"id"`
	LessonID     uuid.UUID    `json:"lesson_id"`
	FileName     string       `json:"file_name"`
	FileType     FileType     `json:"file_type"`
	MinioKey     string       `json:"minio_key"`
	IngestStatus IngestStatus `json:"ingest_status"`
	// SourceFileID is set when this file was linked from another subject.
	SourceFileID *uuid.UUID  `json:"source_file_id,omitempty"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

type LinkableFile struct {
	ID           uuid.UUID    `json:"file_id"`
	FileName     string       `json:"file_name"`
	FileType     FileType     `json:"file_type"`
	IngestStatus IngestStatus `json:"ingest_status"`
	CourseID     uuid.UUID    `json:"course_id"`
	CourseTitle  string       `json:"course_title"`
}
