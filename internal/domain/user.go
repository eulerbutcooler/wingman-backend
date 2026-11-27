package domain

import (
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleStudent    Role = "student"
	RoleInstructor Role = "instructor"
)

type User struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	EnrollmentID string    `json:"enrollment_id"`
	Rank         string    `json:"rank"`
	Role         Role      `json:"role"`
	IsMaster     bool      `json:"is_master"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (u *User) IsAdmin() bool {
	return u.Role == RoleInstructor && (u.IsMaster || u.EnrollmentID == "1000")
}

type CourseSummary struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Published bool      `json:"published"`
	IsOwner   bool      `json:"is_owner"`
}

type AdminInstructorItem struct {
	ID                uuid.UUID       `json:"id"`
	Name              string          `json:"name"`
	EnrollmentID      string          `json:"enrollment_id"`
	Rank              string          `json:"rank"`
	IsMaster          bool            `json:"is_master"`
	OwnedCoursesCount int             `json:"owned_courses_count"`
	AssociatedCourses []CourseSummary `json:"associated_courses"`
	CreatedAt         time.Time       `json:"created_at"`
}

type AdminStudentItem struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	EnrollmentID     string    `json:"enrollment_id"`
	Rank             string    `json:"rank"`
	CoursesCompleted int       `json:"courses_completed"`
	CoursesEnrolled  int       `json:"courses_enrolled"`
	LessonsCompleted int       `json:"lessons_completed"`
	AvgScore         float64   `json:"avg_score"`
	ReadinessScore   float64   `json:"readiness_score"`
	CreatedAt        time.Time `json:"created_at"`
}

type AdminUsersDirectory struct {
	Instructors []AdminInstructorItem `json:"instructors"`
	Students    []AdminStudentItem    `json:"students"`
}
