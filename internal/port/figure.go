package port

import (
	"context"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/google/uuid"
)

type FigureRepository interface {
	ListByCourse(ctx context.Context, courseID uuid.UUID) ([]domain.Figure, error)
	ListByFile(ctx context.Context, fileID uuid.UUID) ([]domain.Figure, error)
	Create(ctx context.Context, figure *domain.Figure) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Figure, error)
}
