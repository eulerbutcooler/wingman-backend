package service

import (
	"context"
	"fmt"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/Amanyd/backend/internal/port"
	"github.com/google/uuid"
)

type ProgressService struct {
	repo    port.ProgressRepo
	lessons port.LessonRepository
	courses port.CourseRepository
}

func NewProgressService(
	repo port.ProgressRepo,
	lessons port.LessonRepository,
	courses port.CourseRepository,
) *ProgressService {
	return &ProgressService{repo: repo, lessons: lessons, courses: courses}
}

func (s *ProgressService) GetCourseProgress(ctx context.Context, userID, courseID uuid.UUID) (*domain.UserCourseProgressData, error) {
	return s.repo.GetCourseProgress(ctx, userID, courseID)
}

func (s *ProgressService) MarkFileViewed(ctx context.Context, userID, fileID uuid.UUID) error {
	return s.repo.UpsertFileProgress(ctx, userID, fileID, true)
}

func (s *ProgressService) MarkLessonComplete(ctx context.Context, userID, lessonID uuid.UUID) error {
	lesson, err := s.lessons.GetByID(ctx, lessonID)
	if err != nil {
		return err
	}
	course, err := s.courses.GetByID(ctx, lesson.CourseID)
	if err != nil {
		return err
	}
	if !course.Published {
		return domain.ErrNotFound
	}

	lessons, err := s.lessons.ListByCourse(ctx, course.ID)
	if err != nil {
		return err
	}
	progress, err := s.repo.GetCourseProgress(ctx, userID, course.ID)
	if err != nil {
		return err
	}

	for _, previous := range lessons {
		if previous.ID == lesson.ID {
			break
		}
		entry := progress.Lessons[previous.ID]
		if entry == nil || !entry.IsCompleted {
			return fmt.Errorf("%w: complete the previous lesson first", domain.ErrConflict)
		}
	}

	return s.repo.UpsertLessonProgress(ctx, userID, lessonID, true)
}

func (s *ProgressService) MarkCourseComplete(ctx context.Context, userID, courseID uuid.UUID) error {
	course, err := s.courses.GetByID(ctx, courseID)
	if err != nil {
		return err
	}
	if !course.Published {
		return domain.ErrNotFound
	}
	lessons, err := s.lessons.ListByCourse(ctx, courseID)
	if err != nil {
		return err
	}
	progress, err := s.repo.GetCourseProgress(ctx, userID, courseID)
	if err != nil {
		return err
	}
	for _, lesson := range lessons {
		entry := progress.Lessons[lesson.ID]
		if entry == nil || !entry.IsCompleted {
			return fmt.Errorf("%w: complete all lessons first", domain.ErrConflict)
		}
	}
	return s.repo.UpsertCourseProgress(ctx, userID, courseID, true)
}
