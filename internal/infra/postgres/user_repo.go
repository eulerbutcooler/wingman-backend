package postgres

import (
	"context"
	"errors"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/Amanyd/backend/internal/infra/postgres/gen"
	"github.com/Amanyd/backend/internal/port"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Wraps sqlc's generated queries and satisfies port.UserRepository
type userRepo struct {
	q    *gen.Queries
	pool *pgxpool.Pool
}

// Constructor. Takes pgxpool and returns the interface
func NewUserRepo(pool *pgxpool.Pool) port.UserRepository {
	return &userRepo{q: gen.New(pool), pool: pool}
}

func (r *userRepo) Create(ctx context.Context, user *domain.User) error {
	row, err := r.q.CreateUser(ctx, gen.CreateUserParams{
		Name:         user.Name,
		EnrollmentID: user.EnrollmentID,
		Rank:         user.Rank,
		Role:         string(user.Role),
		PasswordHash: user.PasswordHash,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrConflict
		}
		return err
	}
	user.ID = row.ID
	user.CreatedAt = row.CreatedAt
	user.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *userRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	row, err := r.q.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return toDomainUser(row), nil
}

func (r *userRepo) GetByEnrollmentID(ctx context.Context, enrollmentID string) (*domain.User, error) {
	row, err := r.q.GetUserByEnrollmentID(ctx, enrollmentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return toDomainUser(row), nil
}

func (r *userRepo) UpdateRank(ctx context.Context, id uuid.UUID, rank string) (*domain.User, error) {
	var user domain.User
	var role string
	err := r.pool.QueryRow(ctx, `
		UPDATE users
		SET rank = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, name, enrollment_id, rank, role, is_master, password_hash, created_at, updated_at
	`, id, rank).Scan(
		&user.ID,
		&user.Name,
		&user.EnrollmentID,
		&user.Rank,
		&role,
		&user.IsMaster,
		&user.PasswordHash,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	user.Role = domain.Role(role)
	return &user, nil
}

// Converts a sqlc-generated gen.User into our domain.User
// Lives in infra layer
func toDomainUser(user gen.User) *domain.User {
	return &domain.User{
		ID:           user.ID,
		Name:         user.Name,
		EnrollmentID: user.EnrollmentID,
		Rank:         user.Rank,
		Role:         domain.Role(user.Role),
		IsMaster:     user.IsMaster,
		PasswordHash: user.PasswordHash,
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
	}
}

func (r *userRepo) ListDirectory(ctx context.Context) (*domain.AdminUsersDirectory, error) {
	dir := &domain.AdminUsersDirectory{
		Instructors: []domain.AdminInstructorItem{},
		Students:    []domain.AdminStudentItem{},
	}

	instructorIdx := make(map[uuid.UUID]int)

	instRows, err := r.pool.Query(ctx, `
		SELECT u.id, u.name, u.enrollment_id, u.rank, u.is_master,
		       (SELECT COUNT(*) FROM courses c WHERE c.instructor_id = u.id) AS owned_courses_count,
		       u.created_at
		FROM users u
		WHERE u.role = 'instructor'
		ORDER BY u.is_master DESC, u.created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer instRows.Close()

	for instRows.Next() {
		var item domain.AdminInstructorItem
		var createdAt pgtype.Timestamptz
		if err := instRows.Scan(
			&item.ID,
			&item.Name,
			&item.EnrollmentID,
			&item.Rank,
			&item.IsMaster,
			&item.OwnedCoursesCount,
			&createdAt,
		); err != nil {
			return nil, err
		}
		if createdAt.Valid {
			item.CreatedAt = createdAt.Time
		}
		item.AssociatedCourses = []domain.CourseSummary{}
		instructorIdx[item.ID] = len(dir.Instructors)
		dir.Instructors = append(dir.Instructors, item)
	}
	if err := instRows.Err(); err != nil {
		return nil, err
	}

	assocRows, err := r.pool.Query(ctx, `
		SELECT DISTINCT sub.user_id, c.id, c.title, c.published, (c.instructor_id = sub.user_id) AS is_owner
		FROM (
			SELECT ci.user_id, ci.course_id FROM course_instructors ci
			UNION
			SELECT c.instructor_id AS user_id, c.id AS course_id FROM courses c
		) sub
		JOIN courses c ON c.id = sub.course_id
		JOIN users u ON u.id = sub.user_id
		WHERE u.role = 'instructor'
		ORDER BY c.title ASC
	`)
	if err != nil {
		return nil, err
	}
	defer assocRows.Close()

	for assocRows.Next() {
		var userID uuid.UUID
		var cs domain.CourseSummary
		if err := assocRows.Scan(&userID, &cs.ID, &cs.Title, &cs.Published, &cs.IsOwner); err != nil {
			return nil, err
		}
		if idx, ok := instructorIdx[userID]; ok {
			dir.Instructors[idx].AssociatedCourses = append(dir.Instructors[idx].AssociatedCourses, cs)
		}
	}
	if err := assocRows.Err(); err != nil {
		return nil, err
	}

	stdRows, err := r.pool.Query(ctx, `
		SELECT
			u.id,
			u.name,
			u.enrollment_id,
			u.rank,
			COALESCE(ucp.completed_count, 0) AS courses_completed,
			COALESCE(ulp.completed_count, 0) AS lessons_completed,
			COALESCE(att.avg_score, 0)::float AS avg_score,
			(SELECT COUNT(*) FROM courses WHERE published = true AND (rank = u.rank OR rank = 'officer')) AS courses_enrolled,
			u.created_at
		FROM users u
		LEFT JOIN (
			SELECT user_id, COUNT(*) AS completed_count
			FROM user_course_progress
			WHERE is_completed = true
			GROUP BY user_id
		) ucp ON ucp.user_id = u.id
		LEFT JOIN (
			SELECT user_id, COUNT(*) AS completed_count
			FROM user_lesson_progress
			WHERE is_completed = true
			GROUP BY user_id
		) ulp ON ulp.user_id = u.id
		LEFT JOIN (
			SELECT user_id, AVG(score) AS avg_score
			FROM attempts
			WHERE ended_at IS NOT NULL
			GROUP BY user_id
		) att ON att.user_id = u.id
		WHERE u.role = 'student'
		ORDER BY u.created_at DESC, u.name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer stdRows.Close()

	for stdRows.Next() {
		var item domain.AdminStudentItem
		var createdAt pgtype.Timestamptz
		if err := stdRows.Scan(
			&item.ID,
			&item.Name,
			&item.EnrollmentID,
			&item.Rank,
			&item.CoursesCompleted,
			&item.LessonsCompleted,
			&item.AvgScore,
			&item.CoursesEnrolled,
			&createdAt,
		); err != nil {
			return nil, err
		}
		if createdAt.Valid {
			item.CreatedAt = createdAt.Time
		}
		compPct := 0.0
		if item.CoursesEnrolled > 0 {
			compPct = (float64(item.CoursesCompleted) / float64(item.CoursesEnrolled)) * 100.0
			if compPct > 100.0 {
				compPct = 100.0
			}
		}
		item.ReadinessScore = (item.AvgScore * 0.6) + (compPct * 0.4)
		dir.Students = append(dir.Students, item)
	}
	if err := stdRows.Err(); err != nil {
		return nil, err
	}

	return dir, nil
}
