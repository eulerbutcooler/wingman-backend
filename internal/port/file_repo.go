package port

import (
	"context"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/google/uuid"
)

type FileRepository interface {
	Create(ctx context.Context, file *domain.FileAsset) error
	CreateLinked(ctx context.Context, file *domain.FileAsset, sourceFileID uuid.UUID) error
	ListLinkableFiles(ctx context.Context, targetCourseID uuid.UUID) ([]domain.LinkableFile, error)
	ListBySource(ctx context.Context, courseID, sourceFileID uuid.UUID) ([]domain.FileAsset, error)
	CountByMinioKey(ctx context.Context, key string, excludeID uuid.UUID) (int64, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.FileAsset, error)
	ListByLesson(ctx context.Context, lessonID uuid.UUID) ([]domain.FileAsset, error)
	ListByCourse(ctx context.Context, courseID uuid.UUID) ([]domain.FileAsset, error)
	UpdateIngestStatus(ctx context.Context, fileID uuid.UUID, status domain.IngestStatus) error
	AllReadyForCourse(ctx context.Context, courseID uuid.UUID) (bool, error)
	Delete(ctx context.Context, id uuid.UUID) error
}
