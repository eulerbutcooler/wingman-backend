package postgres

import (
	"context"
	"errors"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/Amanyd/backend/internal/infra/postgres/gen"
	"github.com/Amanyd/backend/internal/port"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type figureRepo struct {
	q *gen.Queries
}

func NewFigureRepo(pool *pgxpool.Pool) port.FigureRepository {
	return &figureRepo{q: gen.New(pool)}
}

func toDomainFigure(row gen.Figure) domain.Figure {
	figure := domain.Figure{
		ID:        row.ID,
		CourseID:  row.CourseID,
		FileID:    row.FileID,
		ObjectKey: row.ObjectKey,
		Caption:   row.Caption.String,
	}
	if row.LessonID.Valid {
		id := uuid.UUID(row.LessonID.Bytes)
		figure.LessonID = &id
	}
	if row.PageNo.Valid {
		value := int(row.PageNo.Int32)
		figure.PageNo = &value
	}
	if row.Width.Valid {
		value := int(row.Width.Int32)
		figure.Width = &value
	}
	if row.Height.Valid {
		value := int(row.Height.Int32)
		figure.Height = &value
	}
	return figure
}

func (r *figureRepo) ListByCourse(ctx context.Context, courseID uuid.UUID) ([]domain.Figure, error) {
	rows, err := r.q.ListFiguresByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	figures := make([]domain.Figure, len(rows))
	for index, row := range rows {
		figures[index] = toDomainFigure(row)
	}
	return figures, nil
}

func (r *figureRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Figure, error) {
	row, err := r.q.GetFigureByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	figure := toDomainFigure(row)
	return &figure, nil
}
