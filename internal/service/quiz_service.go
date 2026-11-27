package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/Amanyd/backend/internal/infra/nats"
	"github.com/Amanyd/backend/internal/port"
	"github.com/google/uuid"
)

// lessonExamQuestionCount is the minimum number of questions served for a
// lesson examination. One question per topic is always included for coverage;
// the rest are filled with medium/hard questions.
var lessonExamQuestionCount = func() int {
	raw := strings.TrimSpace(os.Getenv("LESSON_EXAM_QUESTION_COUNT"))
	if raw == "" {
		return 5
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 5
	}
	return value
}()

type QuizService struct {
	quizzes port.QuizRepository
	courses port.CourseRepository
	lessons port.LessonRepository
	queue   port.MessageQueue
	cache   port.Cache
	rag     port.RagClient
}

func NewQuizService(
	quizzes port.QuizRepository,
	courses port.CourseRepository,
	lessons port.LessonRepository,
	queue port.MessageQueue,
	cache port.Cache,
	rag port.RagClient,
) *QuizService {
	return &QuizService{
		quizzes: quizzes,
		courses: courses,
		lessons: lessons,
		queue:   queue,
		cache:   cache,
		rag:     rag,
	}
}

func (s *QuizService) ListByCourse(ctx context.Context, courseID uuid.UUID) ([]domain.Quiz, error) {
	key := "quizzes:course:" + courseID.String()

	if cached, err := s.cache.Get(ctx, key); err == nil {
		var quizzes []domain.Quiz
		if json.Unmarshal([]byte(cached), &quizzes) == nil {
			if quizzes == nil {
				quizzes = make([]domain.Quiz, 0)
			}
			return quizzes, nil
		}
	}

	quizzes, err := s.quizzes.ListQuizzesByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}

	if data, err := json.Marshal(quizzes); err == nil {
		s.cache.Set(ctx, key, string(data), 5*time.Minute)
	}
	return quizzes, nil
}

func (s *QuizService) ListQuestionBank(
	ctx context.Context,
	courseID uuid.UUID,
) ([]domain.Question, error) {
	return s.quizzes.ListQuestionsByCourse(ctx, courseID)
}

func (s *QuizService) ListByCourseWithUser(ctx context.Context, courseID uuid.UUID, userID uuid.UUID) ([]domain.Quiz, error) {
	if userID == uuid.Nil {
		return s.ListByCourse(ctx, courseID)
	}
	return s.quizzes.ListQuizzesByCourseWithAttempts(ctx, courseID, userID)
}

type QuizWithQuestions struct {
	Quiz      domain.Quiz       `json:"quiz"`
	Questions []domain.Question `json:"questions,omitempty"`
}

func (s *QuizService) GetQuiz(
	ctx context.Context,
	quizID uuid.UUID,
	includeAnswers bool,
	userID uuid.UUID,
) (*QuizWithQuestions, error) {
	quiz, err := s.quizzes.GetQuizByID(ctx, quizID)
	if err != nil {
		return nil, err
	}

	var questions []domain.Question
	// Once an attempt has started, always return the exact question set stored
	// on that attempt. Sampling again here would show a different exam and make
	// unanswered questions impossible to score correctly.
	if !includeAnswers && userID != uuid.Nil {
		if active, activeErr := s.quizzes.GetActiveAttemptByQuizAndUser(ctx, quizID, userID); activeErr == nil && len(active.QuestionIDs) > 0 {
			questions, err = s.quizzes.ListQuestionsByIDs(ctx, active.QuestionIDs)
			if err == nil {
				questions = orderQuestions(questions, active.QuestionIDs)
			}
		}
	}

	if len(questions) == 0 {
		if quiz.LessonID != nil {
			// Lesson quiz: 1 easy question per topic from the question bank
			questions, err = s.quizzes.SampleQuestionsByQuiz(ctx, quizID, lessonExamQuestionCount)
		} else {
			// Course exam: sample a bounded set matching difficulty (medium for basic, hard for advanced)
			questions, err = s.quizzes.SampleQuestionsByCourse(ctx, quiz.CourseID, quiz.Difficulty, courseExamQuestionCount)
		}
	}
	if err != nil || len(questions) == 0 {
		questions, err = s.quizzes.ListQuestionsByQuiz(ctx, quizID)
		if err != nil {
			return nil, err
		}
	}

	if !includeAnswers {
		for i := range questions {
			// Strip answers and explanations for students so they can't inspect
			// the correct response before or during an attempt.
			questions[i].Answer = ""
			questions[i].Explanation = ""
		}
	}

	quiz.QuestionCount = len(questions)
	return &QuizWithQuestions{Quiz: *quiz, Questions: questions}, nil
}

const (
	maxAttemptsPerQuiz      = 3
	courseExamQuestionCount = 20
)

func orderQuestions(questions []domain.Question, ids []uuid.UUID) []domain.Question {
	byID := make(map[uuid.UUID]domain.Question, len(questions))
	for _, q := range questions {
		byID[q.ID] = q
	}
	ordered := make([]domain.Question, 0, len(ids))
	for _, id := range ids {
		if q, ok := byID[id]; ok {
			ordered = append(ordered, q)
		}
	}
	return ordered
}

func (s *QuizService) StartAttempt(ctx context.Context, quizID, userID uuid.UUID) (*domain.Attempt, error) {
	quiz, err := s.quizzes.GetQuizByID(ctx, quizID)
	if err != nil {
		return nil, err
	}
	if quiz.Status != domain.QuizReady {
		return nil, fmt.Errorf("%w: quiz is not ready", domain.ErrConflict)
	}
	if !quiz.IsCurrent {
		return nil, fmt.Errorf("%w: quiz is no longer current", domain.ErrConflict)
	}

	// Resume an in-flight attempt instead of burning another attempt on a reload.
	active, err := s.quizzes.GetActiveAttemptByQuizAndUser(ctx, quizID, userID)
	if err == nil {
		return active, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	completed, err := s.quizzes.CountCompletedAttemptsByQuizAndUser(ctx, quizID, userID)
	if err != nil {
		return nil, err
	}
	if completed >= maxAttemptsPerQuiz {
		return nil, fmt.Errorf("%w: maximum attempts reached", domain.ErrConflict)
	}

	var sampled []domain.Question
	if quiz.LessonID != nil {
		sampled, err = s.quizzes.SampleQuestionsByQuiz(ctx, quizID, lessonExamQuestionCount)
	} else {
		sampled, err = s.quizzes.SampleQuestionsByCourse(ctx, quiz.CourseID, quiz.Difficulty, courseExamQuestionCount)
	}
	if err != nil {
		return nil, err
	}
	if len(sampled) == 0 {
		return nil, fmt.Errorf("%w: this quiz has no questions", domain.ErrConflict)
	}
	questionIDs := make([]uuid.UUID, len(sampled))
	for i, q := range sampled {
		questionIDs[i] = q.ID
	}

	attempt := &domain.Attempt{
		QuizID:      quizID,
		UserID:      userID,
		QuestionIDs: questionIDs,
	}
	if err := s.quizzes.CreateAttempt(ctx, attempt); err != nil {
		return nil, err
	}
	return attempt, nil
}

func (s *QuizService) SubmitAnswer(ctx context.Context, attemptID, questionID, userID uuid.UUID, userAnswer string) (*domain.Answer, error) {
	attempt, err := s.quizzes.GetAttemptByID(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	if attempt.UserID != userID {
		return nil, domain.ErrForbidden
	}
	if attempt.EndedAt != nil {
		return nil, fmt.Errorf("%w: attempt already finished", domain.ErrConflict)
	}

	question, err := s.quizzes.GetQuestionByID(ctx, questionID)
	if err != nil {
		return nil, err
	}
	if question.QuizID != attempt.QuizID {
		return nil, domain.ErrForbidden
	}
	if len(attempt.QuestionIDs) > 0 {
		found := false
		for _, id := range attempt.QuestionIDs {
			if id == questionID {
				found = true
				break
			}
		}
		if !found {
			return nil, domain.ErrForbidden
		}
	}

	var isCorrect bool
	if question.Type == domain.QuestionOpenEnded {
		grade, gradeErr := s.rag.GradeAnswer(ctx, port.GradeRequest{
			Question:        question.Question,
			ReferenceAnswer: question.Answer,
			UserAnswer:      userAnswer,
		})
		if gradeErr != nil {
			isCorrect = false
		} else {
			isCorrect = grade.IsCorrect
		}
	} else {
		// Identify correct choice text from database
		var correctAnswerText string
		for _, c := range question.Choices {
			if c.Label == question.Answer {
				correctAnswerText = c.Text
				break
			}
		}
		cleanUserAnswer := strings.TrimSpace(userAnswer)
		isCorrect = (cleanUserAnswer == question.Answer) ||
			(correctAnswerText != "" && strings.EqualFold(cleanUserAnswer, strings.TrimSpace(correctAnswerText)))
	}

	answer := &domain.Answer{
		AttemptID:  attemptID,
		QuestionID: questionID,
		UserAnswer: userAnswer,
		IsCorrect:  isCorrect,
	}
	if err := s.quizzes.CreateAnswer(ctx, answer); err != nil {
		return nil, err
	}
	return answer, nil
}

func (s *QuizService) FinishAttempt(ctx context.Context, attemptID, userID uuid.UUID) (*domain.Attempt, error) {
	attempt, err := s.quizzes.GetAttemptByID(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	if attempt.UserID != userID {
		return nil, domain.ErrForbidden
	}

	answers, err := s.quizzes.ListAnswersByAttempt(ctx, attemptID)
	if err != nil {
		return nil, err
	}

	// Unanswered questions are wrong. Use the stored attempt question set as
	// the denominator; fall back to submitted answers for legacy attempts.
	correctByQuestion := make(map[uuid.UUID]bool, len(answers))
	for _, a := range answers {
		correctByQuestion[a.QuestionID] = a.IsCorrect
	}
	var correct int
	total := len(attempt.QuestionIDs)
	if total > 0 {
		for _, id := range attempt.QuestionIDs {
			if correctByQuestion[id] {
				correct++
			}
		}
	} else {
		total = len(answers)
		for _, a := range answers {
			if a.IsCorrect {
				correct++
			}
		}
	}
	var score float64
	if total > 0 {
		score = float64(correct) / float64(total) * 100
	}

	now := time.Now()
	attempt.Score = score
	attempt.Total = total
	attempt.EndedAt = &now

	if err := s.quizzes.UpdateAttempt(ctx, attempt); err != nil {
		return nil, err
	}
	return attempt, nil
}

type AttemptResults struct {
	Attempt   domain.Attempt    `json:"attempt"`
	Answers   []domain.Answer   `json:"answers,omitempty"`
	Questions []domain.Question `json:"questions,omitempty"`
}

func (s *QuizService) GetResults(ctx context.Context, attemptID, userID uuid.UUID) (*AttemptResults, error) {
	attempt, err := s.quizzes.GetAttemptByID(ctx, attemptID)
	if err != nil {
		return nil, err
	}
	if attempt.UserID != userID {
		return nil, domain.ErrForbidden
	}

	answers, err := s.quizzes.ListAnswersByAttempt(ctx, attemptID)
	if err != nil {
		return nil, err
	}

	questions := make([]domain.Question, 0, len(answers))
	for _, a := range answers {
		q, err := s.quizzes.GetQuestionByID(ctx, a.QuestionID)
		if err == nil && q != nil {
			questions = append(questions, *q)
		}
	}

	return &AttemptResults{
		Attempt:   *attempt,
		Answers:   answers,
		Questions: questions,
	}, nil
}

func (s *QuizService) ResetQuiz(ctx context.Context, quizID, instructorID uuid.UUID) error {
	quiz, err := s.quizzes.GetQuizByID(ctx, quizID)
	if err != nil {
		return err
	}

	course, err := s.courses.GetByID(ctx, quiz.CourseID)
	if err != nil {
		return err
	}
	if course.InstructorID != instructorID {
		return domain.ErrForbidden
	}

	s.cache.Delete(ctx, "quiz:"+quizID.String())
	s.cache.Delete(ctx, "quizzes:course:"+course.ID.String())

	if quiz.LessonID == nil {
		// Course exams sample dynamically from the lesson question banks, so
		// there is nothing to regenerate.
		return s.quizzes.UpdateQuizStatus(ctx, quizID, domain.QuizReady)
	}

	keywords := []string{}
	if lesson, err := s.lessons.GetByID(ctx, *quiz.LessonID); err == nil && len(lesson.Keywords) > 0 {
		_ = json.Unmarshal(lesson.Keywords, &keywords)
	}
	if len(keywords) == 0 {
		// Fall back to the stored lesson topics so a reset still has a topic
		// source when the lesson keywords were never persisted.
		if topics, err := s.lessons.ListTopicsByLesson(ctx, *quiz.LessonID); err == nil {
			for _, topic := range topics {
				keywords = append(keywords, topic.Title)
			}
		}
	}

	// Keep the old quiz, questions, and attempts intact. Create a new current
	// row so an in-flight old generation cannot overwrite the reset quiz.
	if err := s.quizzes.ArchiveQuiz(ctx, quiz.ID); err != nil {
		return err
	}
	newQuiz := &domain.Quiz{
		CourseID:   quiz.CourseID,
		LessonID:   quiz.LessonID,
		Difficulty: quiz.Difficulty,
		Status:     domain.QuizGenerating,
		IsCurrent:  true,
	}
	if err := s.quizzes.CreateQuiz(ctx, newQuiz); err != nil {
		_ = s.quizzes.SetQuizCurrent(ctx, quiz.ID, true)
		return err
	}

	payload, err := json.Marshal(map[string]any{
		"type":         "lesson",
		"request_id":   uuid.NewString(),
		"quiz_id":      newQuiz.ID.String(),
		"course_id":    course.ID.String(),
		"lesson_id":    quiz.LessonID.String(),
		"keywords":     keywords,
		"difficulty":   string(quiz.Difficulty),
		"limit_chunks": 20,
	})
	if err != nil {
		_ = s.quizzes.ArchiveQuiz(ctx, newQuiz.ID)
		_ = s.quizzes.SetQuizCurrent(ctx, quiz.ID, true)
		return fmt.Errorf("marshal quiz request: %w", err)
	}

	if err := s.queue.Publish(ctx, nats.SubjectQuizRequest, payload); err != nil {
		_ = s.quizzes.ArchiveQuiz(ctx, newQuiz.ID)
		_ = s.quizzes.SetQuizCurrent(ctx, quiz.ID, true)
		return err
	}
	return nil
}
