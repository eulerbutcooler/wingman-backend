package port

import (
	"context"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/google/uuid"
)

type QuizRepository interface {
	CreateQuiz(ctx context.Context, quiz *domain.Quiz) error
	GetQuizByID(ctx context.Context, id uuid.UUID) (*domain.Quiz, error)
	GetQuizByCourseAndDifficulty(ctx context.Context, courseID uuid.UUID, difficulty domain.Difficulty) (*domain.Quiz, error)
	GetQuizByLessonAndDifficulty(ctx context.Context, lessonID uuid.UUID, difficulty domain.Difficulty) (*domain.Quiz, error)
	ListQuizzesByCourse(ctx context.Context, courseID uuid.UUID) ([]domain.Quiz, error)
	ListQuizzesByCourseWithAttempts(ctx context.Context, courseID uuid.UUID, userID uuid.UUID) ([]domain.Quiz, error)
	UpdateQuizStatus(ctx context.Context, id uuid.UUID, status domain.QuizStatus) error
	ArchiveQuiz(ctx context.Context, id uuid.UUID) error
	SetQuizCurrent(ctx context.Context, id uuid.UUID, current bool) error
	ArchiveCourseQuizzes(ctx context.Context, courseID uuid.UUID) error
	DeleteQuizzesByCourse(ctx context.Context, courseID uuid.UUID) error

	CreateQuestions(ctx context.Context, questions []domain.Question) error
	ListQuestionsByQuiz(ctx context.Context, quizID uuid.UUID) ([]domain.Question, error)
	ListQuestionsByCourse(ctx context.Context, courseID uuid.UUID) ([]domain.Question, error)
	SampleQuestionsByQuiz(ctx context.Context, quizID uuid.UUID, limit int) ([]domain.Question, error)
	SampleQuestionsByCourse(ctx context.Context, courseID uuid.UUID, difficulty domain.Difficulty, limit int) ([]domain.Question, error)
	GetQuestionByID(ctx context.Context, id uuid.UUID) (*domain.Question, error)
	ListQuestionsByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.Question, error)
	DeleteQuestionsByQuiz(ctx context.Context, quizID uuid.UUID) error
	ReplaceQuestions(ctx context.Context, quizID uuid.UUID, questions []domain.Question) error

	CreateAttempt(ctx context.Context, attempt *domain.Attempt) error
	GetAttemptByID(ctx context.Context, id uuid.UUID) (*domain.Attempt, error)
	GetActiveAttemptByQuizAndUser(ctx context.Context, quizID, userID uuid.UUID) (*domain.Attempt, error)
	CountCompletedAttemptsByQuizAndUser(ctx context.Context, quizID, userID uuid.UUID) (int, error)
	UpdateAttempt(ctx context.Context, attempt *domain.Attempt) error

	CreateAnswer(ctx context.Context, answer *domain.Answer) error
	ListAnswersByAttempt(ctx context.Context, attemptID uuid.UUID) ([]domain.Answer, error)
}
