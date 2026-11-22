package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Amanyd/backend/internal/domain"
	natsinfra "github.com/Amanyd/backend/internal/infra/nats"
	"github.com/Amanyd/backend/internal/port"
	"github.com/google/uuid"
)

const viewURLExpiry = 1 * time.Hour

type FileService struct {
	files     port.FileRepository
	lessons   port.LessonRepository
	courses   port.CourseRepository
	figures   port.FigureRepository
	users     port.UserRepository
	queue     port.MessageQueue
	storage   port.ObjectStorage
	ragClient port.RagClient
	bucket    string
}

func NewFileService(
	files port.FileRepository,
	lessons port.LessonRepository,
	courses port.CourseRepository,
	figures port.FigureRepository,
	users port.UserRepository,
	queue port.MessageQueue,
	storage port.ObjectStorage,
	ragClient port.RagClient,
	bucket string,
) *FileService {
	return &FileService{
		files:     files,
		lessons:   lessons,
		courses:   courses,
		figures:   figures,
		users:     users,
		queue:     queue,
		storage:   storage,
		ragClient: ragClient,
		bucket:    bucket,
	}
}

// GetIngestStatus is intentionally uncached. The frontend polls this while a
// file is being ingested, and a TTL cache here makes completed files look
// "processing" long after the worker has finished.
func (s *FileService) GetIngestStatus(ctx context.Context, fileID uuid.UUID) (domain.IngestStatus, error) {
	file, err := s.files.GetByID(ctx, fileID)
	if err != nil {
		return "", err
	}
	return file.IngestStatus, nil
}

func (s *FileService) GetViewURL(ctx context.Context, fileID uuid.UUID) (string, error) {
	file, err := s.files.GetByID(ctx, fileID)
	if err != nil {
		return "", err
	}
	return s.storage.PresignView(ctx, file.MinioKey, file.FileName, viewURLExpiry)
}

// ListByLesson is intentionally uncached. It is the endpoint the upload UI
// polls for ingest progress; caching it for two minutes hid newly uploaded
// files and kept finished files stuck on "processing".
func (s *FileService) ListByLesson(ctx context.Context, lessonID uuid.UUID) ([]domain.FileAsset, error) {
	return s.files.ListByLesson(ctx, lessonID)
}

// Delete removes a file's vectors, stored object, and database row. Vectors go
// first: if Qdrant is unavailable we keep the row so the instructor can retry
// instead of leaving chat able to cite a file that no longer exists.
func (s *FileService) Delete(ctx context.Context, fileID, instructorID uuid.UUID) error {
	file, err := s.files.GetByID(ctx, fileID)
	if err != nil {
		return err
	}

	lesson, err := s.lessons.GetByID(ctx, file.LessonID)
	if err != nil {
		return err
	}

	course, err := s.courses.GetByID(ctx, lesson.CourseID)
	if err != nil {
		return err
	}
	if course.InstructorID != instructorID {
		return domain.ErrForbidden
	}

	// Videos are stored as reference material and are not indexed in Qdrant.
	if file.FileType != domain.FileTypeVideo {
		if err := s.ragClient.DeleteFileVectors(ctx, fileID.String()); err != nil {
			return fmt.Errorf("delete file vectors: %w", err)
		}
	}

	// Linked copies share one stored object. Only remove it when no other
	// file row still references the same key.
	refs, err := s.files.CountByMinioKey(ctx, file.MinioKey, fileID)
	if err != nil {
		return fmt.Errorf("count file references: %w", err)
	}
	if refs == 0 {
		if err := s.storage.Delete(ctx, file.MinioKey); err != nil {
			return fmt.Errorf("delete stored object: %w", err)
		}
	}

	return s.files.Delete(ctx, fileID)
}

// ListLinkableFiles returns ready files from other subjects that can be
// linked into this course's reference material.
func (s *FileService) ListLinkableFiles(ctx context.Context, targetCourseID, instructorID uuid.UUID) ([]domain.LinkableFile, error) {
	course, err := s.courses.GetByID(ctx, targetCourseID)
	if err != nil {
		return nil, err
	}
	if course.InstructorID != instructorID {
		return nil, domain.ErrForbidden
	}
	return s.files.ListLinkableFiles(ctx, targetCourseID)
}

// LinkFile copies an existing file's vectors into another subject without
// re-uploading or re-embedding it. The stored object is shared; the vectors
// are copied with the target course_id so retrieval works unchanged.
func (s *FileService) LinkFile(ctx context.Context, targetCourseID, sourceFileID, instructorID uuid.UUID) (*domain.FileAsset, error) {
	source, err := s.files.GetByID(ctx, sourceFileID)
	if err != nil {
		return nil, err
	}
	if source.IngestStatus != domain.IngestReady {
		return nil, fmt.Errorf("%w: source file is not ready", domain.ErrBadInput)
	}

	sourceLesson, err := s.lessons.GetByID(ctx, source.LessonID)
	if err != nil {
		return nil, err
	}
	sourceCourse, err := s.courses.GetByID(ctx, sourceLesson.CourseID)
	if err != nil {
		return nil, err
	}

	targetCourse, err := s.courses.GetByID(ctx, targetCourseID)
	if err != nil {
		return nil, err
	}
	if targetCourse.InstructorID != instructorID {
		return nil, domain.ErrForbidden
	}
	if sourceCourse.ID == targetCourse.ID {
		return nil, fmt.Errorf("%w: file already belongs to this subject", domain.ErrBadInput)
	}

	existing, err := s.files.ListBySource(ctx, targetCourseID, sourceFileID)
	if err != nil {
		return nil, err
	}
	if len(existing) > 0 {
		return nil, fmt.Errorf("%w: file is already linked to this subject", domain.ErrConflict)
	}

	materials, err := s.lessons.GetMaterialsLesson(ctx, targetCourseID)
	if errors.Is(err, domain.ErrNotFound) {
		materials = &domain.Lesson{
			CourseID: targetCourseID,
			Title:    "Subject Reference Material",
			OrderIdx: -1,
		}
		if err := s.lessons.Create(ctx, materials); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}

	linked := &domain.FileAsset{
		LessonID:     materials.ID,
		FileName:     source.FileName,
		FileType:     source.FileType,
		MinioKey:     source.MinioKey,
		IngestStatus: domain.IngestReady,
	}
	if err := s.files.CreateLinked(ctx, linked, source.ID); err != nil {
		return nil, err
	}

	rollback := func() {
		backCtx := context.Background()
		_ = s.ragClient.DeleteFileVectors(backCtx, linked.ID.String())
		_ = s.files.Delete(backCtx, linked.ID)
	}

	figureIDMap := make(map[string]string)
	sourceFigures, err := s.figures.ListByFile(ctx, source.ID)
	if err != nil {
		rollback()
		return nil, err
	}
	for _, figure := range sourceFigures {
		copyFigure := figure
		copyFigure.ID = uuid.Nil
		copyFigure.CourseID = targetCourseID
		copyFigure.LessonID = &materials.ID
		copyFigure.FileID = linked.ID
		if err := s.figures.Create(ctx, &copyFigure); err != nil {
			rollback()
			return nil, err
		}
		figureIDMap[figure.ID.String()] = copyFigure.ID.String()
	}

	if _, err := s.ragClient.LinkFile(ctx, port.LinkFileRequest{
		SourceFileID:   source.ID.String(),
		TargetFileID:   linked.ID.String(),
		TargetCourseID: targetCourseID.String(),
		FigureIDMap:    figureIDMap,
	}); err != nil {
		rollback()
		return nil, fmt.Errorf("link file vectors: %w", err)
	}

	return linked, nil
}

// RetryIngest re-queues a failed file without re-uploading it. The duplicate
// upload guard would otherwise block uploading the same document again.
func (s *FileService) RetryIngest(ctx context.Context, fileID, instructorID uuid.UUID) error {
	file, err := s.files.GetByID(ctx, fileID)
	if err != nil {
		return err
	}
	if file.FileType == domain.FileTypeVideo {
		return fmt.Errorf("%w: videos are not ingested", domain.ErrBadInput)
	}

	lesson, err := s.lessons.GetByID(ctx, file.LessonID)
	if err != nil {
		return err
	}
	course, err := s.courses.GetByID(ctx, lesson.CourseID)
	if err != nil {
		return err
	}
	if course.InstructorID != instructorID {
		return domain.ErrForbidden
	}

	instructor, err := s.users.GetByID(ctx, instructorID)
	if err != nil {
		return err
	}

	if err := s.files.UpdateIngestStatus(ctx, fileID, domain.IngestPending); err != nil {
		return err
	}

	payload, err := json.Marshal(map[string]string{
		"bucket":       s.bucket,
		"key":          file.MinioKey,
		"course_id":    course.ID.String(),
		"course_name":  course.Title,
		"file_id":      file.ID.String(),
		"file_name":    file.FileName,
		"teacher_id":   instructorID.String(),
		"teacher_name": instructor.Name,
	})
	if err != nil {
		return fmt.Errorf("marshal ingest retry: %w", err)
	}
	if err := s.queue.Publish(ctx, natsinfra.SubjectIngestRequest, payload); err != nil {
		_ = s.files.UpdateIngestStatus(ctx, fileID, domain.IngestFailed)
		return fmt.Errorf("publish ingest retry: %w", err)
	}
	return nil
}
