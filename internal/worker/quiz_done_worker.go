package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/Amanyd/backend/internal/infra/nats"
	"github.com/Amanyd/backend/internal/port"
	"github.com/google/uuid"
	"github.com/nats-io/nats.go/jetstream"
	"go.uber.org/zap"
)

type QuizDoneWorkerDeps struct {
	Quizzes port.QuizRepository
	Lessons port.LessonRepository
	Courses port.CourseRepository
	Queue   port.MessageQueue
	Cache   port.Cache
}

func StartQuizDoneWorker(ctx context.Context, js jetstream.JetStream, deps QuizDoneWorkerDeps, log *zap.Logger) error {
	cons, err := nats.CreateOrUpdateConsumer(ctx, js, nats.StreamQuizDone, nats.DurableQuizDone, nats.SubjectQuizDone)
	if err != nil {
		return err
	}

	log.Info("quiz_done_worker started")

	return nats.ConsumeLoop(ctx, cons, func(msg jetstream.Msg) {
		// If the parent context is already cancelled (shutdown), ack the message
		// so it doesn't get redelivered in an infinite error loop.
		select {
		case <-ctx.Done():
			msg.Ack()
			return
		default:
		}

		if err := handleQuizDone(context.Background(), msg, deps, log); err != nil {
			log.Error("quiz_done_worker handle failed", zap.Error(err))
			msg.Nak()
			return
		}
		msg.Ack()
	})
}

type rawTopic struct {
	Title  string              `json:"title"`
	Slides []domain.TopicSlide `json:"slides"`
}

type quizDonePayload struct {
	Type       string        `json:"type"`
	Status     string        `json:"status"`
	CourseID   string        `json:"course_id"`
	LessonID   string        `json:"lesson_id,omitempty"`
	QuizID     string        `json:"quiz_id,omitempty"`
	Difficulty string        `json:"difficulty"`
	Keywords   []string      `json:"keywords,omitempty"`
	Questions  []rawQuestion `json:"questions"`
	Topics     []rawTopic    `json:"topics,omitempty"`
}

type rawQuestion struct {
	Type        string          `json:"type"`
	Question    string          `json:"question"`
	Choices     json.RawMessage `json:"choices"`
	Answer      string          `json:"answer"`
	Explanation string          `json:"explanation,omitempty"`
	Difficulty  string          `json:"difficulty,omitempty"`
	TopicPhrase string          `json:"topic_phrase,omitempty"`
}

func handleQuizDone(ctx context.Context, msg jetstream.Msg, deps QuizDoneWorkerDeps, log *zap.Logger) error {
	var payload quizDonePayload
	if err := json.Unmarshal(msg.Data(), &payload); err != nil {
		log.Warn("quiz_done bad json, dropping", zap.Error(err))
		msg.Ack()
		return nil
	}

	courseID, err := uuid.Parse(payload.CourseID)
	if err != nil {
		log.Warn("quiz_done bad course_id, dropping", zap.String("course_id", payload.CourseID))
		msg.Ack()
		return nil
	}
	if payload.QuizID == "" {
		log.Warn("quiz_done missing quiz_id, dropping", zap.String("course_id", payload.CourseID))
		msg.Ack()
		return nil
	}

	quizID, err := uuid.Parse(payload.QuizID)
	if err != nil {
		log.Warn("quiz_done bad quiz_id, dropping", zap.String("quiz_id", payload.QuizID))
		msg.Ack()
		return nil
	}

	quiz, err := deps.Quizzes.GetQuizByID(ctx, quizID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			log.Warn("quiz_done quiz not found, dropping", zap.String("quiz_id", payload.QuizID))
			msg.Ack()
			return nil
		}
		return fmt.Errorf("get quiz: %w", err)
	}
	if quiz.CourseID != courseID {
		log.Warn("quiz_done course mismatch, dropping",
			zap.String("quiz_id", payload.QuizID),
			zap.String("payload_course_id", payload.CourseID),
			zap.String("quiz_course_id", quiz.CourseID.String()),
		)
		msg.Ack()
		return nil
	}
	if !quiz.IsCurrent {
		log.Info("quiz_done old generation ignored", zap.String("quiz_id", payload.QuizID))
		msg.Ack()
		return nil
	}

	if payload.Type == "lesson" {
		lessonID, err := uuid.Parse(payload.LessonID)
		if err != nil {
			log.Warn("quiz_done bad lesson_id, dropping", zap.String("lesson_id", payload.LessonID))
			msg.Ack()
			return nil
		}
		if quiz.LessonID == nil || *quiz.LessonID != lessonID {
			log.Warn("quiz_done lesson mismatch, dropping", zap.String("quiz_id", payload.QuizID))
			msg.Ack()
			return nil
		}
	} else if quiz.LessonID != nil {
		log.Warn("quiz_done course quiz has lesson_id, dropping", zap.String("quiz_id", payload.QuizID))
		msg.Ack()
		return nil
	}

	if quiz.Status == domain.QuizReady {
		log.Info("quiz_done already ready, ensuring course saga", zap.String("quiz_id", payload.QuizID))
		return ensureCourseQuizzesAndPublish(ctx, courseID, payload.Type, deps, log)
	}

	if payload.Status != "success" {
		log.Info("quiz_done failed", zap.String("course_id", payload.CourseID), zap.String("type", payload.Type))
		clearQuizCaches(ctx, deps, courseID, quiz.ID)
		return deps.Quizzes.UpdateQuizStatus(ctx, quiz.ID, domain.QuizFailed)
	}

	questions := make([]domain.Question, len(payload.Questions))
	for i, rq := range payload.Questions {
		var choices []domain.Choice
		if len(rq.Choices) > 0 && string(rq.Choices) != "null" {
			if err := json.Unmarshal(rq.Choices, &choices); err != nil {
				return fmt.Errorf("unmarshal choices for question %d: %w", i, err)
			}
		}

		questions[i] = domain.Question{
			QuizID:      quiz.ID,
			Type:        domain.QuestionType(rq.Type),
			Question:    rq.Question,
			Choices:     choices,
			Answer:      rq.Answer,
			OrderIdx:    i,
			Explanation: rq.Explanation,
			Difficulty:  rq.Difficulty,
			TopicPhrase: rq.TopicPhrase,
		}
	}

	// Replace questions atomically. A crash cannot leave a ready quiz with a
	// half-inserted question bank.
	if err := deps.Quizzes.ReplaceQuestions(ctx, quiz.ID, questions); err != nil {
		return fmt.Errorf("replace questions: %w", err)
	}

	if payload.Type == "lesson" && len(payload.Keywords) > 0 {
		b, err := json.Marshal(payload.Keywords)
		if err != nil {
			return fmt.Errorf("marshal keywords: %w", err)
		}
		if err := deps.Lessons.UpdateKeywords(ctx, *quiz.LessonID, b); err != nil {
			return fmt.Errorf("save keywords: %w", err)
		}
	}

	if payload.Type == "lesson" && len(payload.Topics) > 0 {
		lessonTopics := make([]domain.LessonTopic, len(payload.Topics))
		for i, rt := range payload.Topics {
			lessonTopics[i] = domain.LessonTopic{
				LessonID:   *quiz.LessonID,
				Title:      rt.Title,
				OrderIndex: i,
				Slides:     rt.Slides,
			}
		}
		if err := deps.Lessons.CreateTopics(ctx, *quiz.LessonID, lessonTopics); err != nil {
			return fmt.Errorf("save lesson topics: %w", err)
		}
	}

	if err := deps.Quizzes.UpdateQuizStatus(ctx, quiz.ID, domain.QuizReady); err != nil {
		return fmt.Errorf("update quiz status: %w", err)
	}

	clearQuizCaches(ctx, deps, courseID, quiz.ID)
	log.Info("quiz_done success",
		zap.String("course_id", payload.CourseID),
		zap.String("type", payload.Type),
		zap.Int("questions", len(questions)),
	)

	return ensureCourseQuizzesAndPublish(ctx, courseID, payload.Type, deps, log)
}

func clearQuizCaches(ctx context.Context, deps QuizDoneWorkerDeps, courseID, quizID uuid.UUID) {
	if deps.Cache == nil {
		return
	}
	_ = deps.Cache.Delete(ctx, "quizzes:course:"+courseID.String())
	_ = deps.Cache.Delete(ctx, "quiz:"+quizID.String())
}

func ensureCourseQuizzesAndPublish(
	ctx context.Context,
	courseID uuid.UUID,
	quizType string,
	deps QuizDoneWorkerDeps,
	log *zap.Logger,
) error {
	if quizType != "lesson" {
		return nil
	}

	allQuizzes, err := deps.Quizzes.ListQuizzesByCourse(ctx, courseID)
	if err != nil {
		return fmt.Errorf("list quizzes to check saga: %w", err)
	}

	allReady := true
	hasLessons := false
	hasMediumCourseQuiz := false
	hasHardCourseQuiz := false
	for _, q := range allQuizzes {
		if q.LessonID != nil {
			hasLessons = true
			if q.Status != domain.QuizReady {
				allReady = false
			}
			continue
		}
		if q.Difficulty == domain.DifficultyMedium {
			hasMediumCourseQuiz = true
		}
		if q.Difficulty == domain.DifficultyHard {
			hasHardCourseQuiz = true
		}
	}
	if !hasLessons || !allReady {
		return nil
	}

	if !hasMediumCourseQuiz {
		q := &domain.Quiz{
			CourseID:   courseID,
			Difficulty: domain.DifficultyMedium,
			Status:     domain.QuizReady,
			IsCurrent:  true,
		}
		if err := deps.Quizzes.CreateQuiz(ctx, q); err != nil {
			return fmt.Errorf("create medium course quiz: %w", err)
		}
	}
	if !hasHardCourseQuiz {
		q := &domain.Quiz{
			CourseID:   courseID,
			Difficulty: domain.DifficultyHard,
			Status:     domain.QuizReady,
			IsCurrent:  true,
		}
		if err := deps.Quizzes.CreateQuiz(ctx, q); err != nil {
			return fmt.Errorf("create hard course quiz: %w", err)
		}
	}

	if err := deps.Courses.PublishIfPending(ctx, courseID); err != nil {
		return fmt.Errorf("publish pending course: %w", err)
	}

	if deps.Cache != nil {
		course, err := deps.Courses.GetByID(ctx, courseID)
		if err == nil {
			_ = deps.Cache.Delete(ctx, "course:"+courseID.String())
			_ = deps.Cache.Delete(ctx, "courses:all")
			_ = deps.Cache.Delete(ctx, "courses:rank:"+course.Rank)
		}
	}
	log.Info("course saga complete", zap.String("course_id", courseID.String()))
	return nil
}
