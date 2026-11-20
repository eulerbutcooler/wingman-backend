package port

import (
	"context"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/google/uuid"
)

type CourseRepository interface {
	Create(ctx context.Context, course *domain.Course) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Course, error)
	ListAll(ctx context.Context) ([]domain.Course, error)
	ListByRank(ctx context.Context, rank string) ([]domain.Course, error)
	ListByInstructor(ctx context.Context, instructorID uuid.UUID) ([]domain.Course, error)
	ListForInstructor(ctx context.Context, userID uuid.UUID) ([]domain.Course, error)
	ListMasterCourses(ctx context.Context, userID uuid.UUID) ([]domain.Course, error)
	Associate(ctx context.Context, courseID, userID uuid.UUID) error
	Disassociate(ctx context.Context, courseID, userID uuid.UUID) error
	IsAssociated(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
	Update(ctx context.Context, course *domain.Course) error
	UpdateThumbnail(ctx context.Context, id uuid.UUID, key string) error
	Publish(ctx context.Context, id uuid.UUID) error
	SetPublishPending(ctx context.Context, id uuid.UUID, pending bool) error
	PublishIfPending(ctx context.Context, id uuid.UUID) error
	Delete(ctx context.Context, id uuid.UUID) error
}
