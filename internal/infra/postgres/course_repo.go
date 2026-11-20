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

type courseRepo struct {
	q    *gen.Queries
	pool *pgxpool.Pool
}

func NewCourseRepo(pool *pgxpool.Pool) port.CourseRepository {
	return &courseRepo{q: gen.New(pool), pool: pool}
}

func (r *courseRepo) Create(ctx context.Context, course *domain.Course) error {
	row, err := r.q.CreateCourse(ctx, gen.CreateCourseParams{
		Title:        course.Title,
		Description:  course.Description,
		Rank:         course.Rank,
		InstructorID: course.InstructorID,
		Published:    course.Published,
		Branches:     normalizeBranches(course.Branches),
	})
	if err != nil {
		return err
	}
	course.ID = row.ID
	course.CreatedAt = row.CreatedAt
	course.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *courseRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Course, error) {
	row, err := r.q.GetCourseByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return toDomainCourse(row), nil
}

func (r *courseRepo) ListAll(ctx context.Context) ([]domain.Course, error) {
	rows, err := r.pool.Query(ctx, "SELECT id, title, description, rank, instructor_id, published, publish_pending, thumbnail_key, created_at, updated_at, branches FROM courses ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	courses := []domain.Course{}
	for rows.Next() {
		var c gen.Course
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.Rank, &c.InstructorID, &c.Published, &c.PublishPending, &c.ThumbnailKey, &c.CreatedAt, &c.UpdatedAt, &c.Branches); err != nil {
			return nil, err
		}
		courses = append(courses, *toDomainCourse(c))
	}
	return courses, rows.Err()
}

func (r *courseRepo) ListByRank(ctx context.Context, rank string) ([]domain.Course, error) {
	rows, err := r.q.ListCoursesByRank(ctx, rank)
	if err != nil {
		return nil, err
	}
	courses := make([]domain.Course, len(rows))
	for i, row := range rows {
		courses[i] = *toDomainCourse(row)
	}
	return courses, nil
}

func (r *courseRepo) ListByInstructor(ctx context.Context, instructorID uuid.UUID) ([]domain.Course, error) {
	rows, err := r.q.ListCoursesByInstructor(ctx, instructorID)
	if err != nil {
		return nil, err
	}
	courses := make([]domain.Course, len(rows))
	for i, row := range rows {
		courses[i] = *toDomainCourse(row)
	}
	return courses, nil
}

func (r *courseRepo) Update(ctx context.Context, course *domain.Course) error {
	row, err := r.q.UpdateCourse(ctx, gen.UpdateCourseParams{
		ID:          course.ID,
		Title:       course.Title,
		Description: course.Description,
		Rank:        course.Rank,
		Published:   course.Published,
		Branches:    normalizeBranches(course.Branches),
	})
	if err != nil {
		return err
	}
	course.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *courseRepo) UpdateThumbnail(ctx context.Context, id uuid.UUID, key string) error {
	return r.q.UpdateCourseThumbnail(ctx, gen.UpdateCourseThumbnailParams{
		ID:           id,
		ThumbnailKey: key,
	})
}

func (r *courseRepo) Publish(ctx context.Context, id uuid.UUID) error {
	return r.q.PublishCourse(ctx, id)
}

func (r *courseRepo) SetPublishPending(ctx context.Context, id uuid.UUID, pending bool) error {
	return r.q.SetCoursePublishPending(ctx, gen.SetCoursePublishPendingParams{
		ID:             id,
		PublishPending: pending,
	})
}

func (r *courseRepo) PublishIfPending(ctx context.Context, id uuid.UUID) error {
	return r.q.PublishCourseIfPending(ctx, id)
}

func (r *courseRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return r.q.DeleteCourse(ctx, id)
}

func toDomainCourse(course gen.Course) *domain.Course {
	return &domain.Course{
		ID:             course.ID,
		Title:          course.Title,
		Description:    course.Description,
		Rank:           course.Rank,
		Branches:       course.Branches,
		InstructorID:   course.InstructorID,
		Published:      course.Published,
		PublishPending: course.PublishPending,
		ThumbnailKey:   course.ThumbnailKey,
		CreatedAt:      course.CreatedAt,
		UpdatedAt:      course.UpdatedAt,
	}
}

// normalizeBranches keeps the NOT NULL text[] column valid: pgx encodes a nil
// slice as NULL, which the column rejects.
func normalizeBranches(branches []string) []string {
	if branches == nil {
		return []string{}
	}
	return branches
}

func (r *courseRepo) ListForInstructor(ctx context.Context, userID uuid.UUID) ([]domain.Course, error) {
	rows, err := r.q.ListCoursesForInstructor(ctx, userID)
	if err != nil {
		return nil, err
	}
	courses := make([]domain.Course, len(rows))
	for index, row := range rows {
		courses[index] = domain.Course{
			ID:             row.ID,
			Title:          row.Title,
			Description:    row.Description,
			Rank:           row.Rank,
			InstructorID:   row.InstructorID,
			Published:      row.Published,
			PublishPending: row.PublishPending,
			ThumbnailKey:   row.ThumbnailKey,
			CreatedAt:      row.CreatedAt,
			UpdatedAt:      row.UpdatedAt,
			Branches:       row.Branches,
			Associated:     row.Associated,
		}
	}
	return courses, nil
}

func (r *courseRepo) ListMasterCourses(ctx context.Context, userID uuid.UUID) ([]domain.Course, error) {
	rows, err := r.q.ListMasterCourses(ctx, userID)
	if err != nil {
		return nil, err
	}
	courses := make([]domain.Course, len(rows))
	for index, row := range rows {
		courses[index] = domain.Course{
			ID:             row.ID,
			Title:          row.Title,
			Description:    row.Description,
			Rank:           row.Rank,
			InstructorID:   row.InstructorID,
			Published:      row.Published,
			PublishPending: row.PublishPending,
			ThumbnailKey:   row.ThumbnailKey,
			CreatedAt:      row.CreatedAt,
			UpdatedAt:      row.UpdatedAt,
			Branches:       row.Branches,
			Associated:     row.Associated,
		}
	}
	return courses, nil
}

func (r *courseRepo) Associate(ctx context.Context, courseID, userID uuid.UUID) error {
	return r.q.AssociateCourse(ctx, gen.AssociateCourseParams{
		CourseID: courseID,
		UserID:   userID,
	})
}

func (r *courseRepo) Disassociate(ctx context.Context, courseID, userID uuid.UUID) error {
	return r.q.DisassociateCourse(ctx, gen.DisassociateCourseParams{
		CourseID: courseID,
		UserID:   userID,
	})
}

func (r *courseRepo) IsAssociated(ctx context.Context, courseID, userID uuid.UUID) (bool, error) {
	return r.q.IsCourseAssociated(ctx, gen.IsCourseAssociatedParams{
		CourseID: courseID,
		UserID:   userID,
	})
}
