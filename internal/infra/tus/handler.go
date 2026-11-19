package tus

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Amanyd/backend/internal/config"
	"github.com/Amanyd/backend/internal/domain"
	natsinfra "github.com/Amanyd/backend/internal/infra/nats"
	"github.com/Amanyd/backend/internal/port"
	"github.com/Amanyd/backend/pkg/jwt"
	"github.com/aws/aws-sdk-go-v2/aws"
	awscreds "github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/tus/tusd/v2/pkg/handler"
	"github.com/tus/tusd/v2/pkg/s3store"
	"go.uber.org/zap"
)

const maxUploadBytes int64 = 2 << 30 // 2 GiB

var uploadFileTypes = map[string]domain.FileType{
	".pdf":  domain.FileTypePDF,
	".ppt":  domain.FileTypePPT,
	".pptx": domain.FileTypePPT,
	".ppsx": domain.FileTypePPT,
	".docx": domain.FileTypeDOCX,
	".mp4":  domain.FileTypeVideo,
	".mov":  domain.FileTypeVideo,
	".webm": domain.FileTypeVideo,
	".mkv":  domain.FileTypeVideo,
}

type TUSDeps struct {
	Files           port.FileRepository
	Lessons         port.LessonRepository
	Courses         port.CourseRepository
	Users           port.UserRepository
	Queue           port.MessageQueue
	Bucket          string
	JWTAccessSecret string
}

func NewTUSHandler(cfg config.MinIOConfig, deps TUSDeps, logger *zap.Logger) (*handler.Handler, error) {
	scheme := "http"
	if cfg.MinIOUseSSL {
		scheme = "https"
	}
	fullEndpoint := fmt.Sprintf("%s://%s", scheme, cfg.MinIOEndpoint)

	s3Client := s3.New(s3.Options{
		BaseEndpoint: aws.String(fullEndpoint),
		Region:       "us-east-1",
		Credentials:  awscreds.NewStaticCredentialsProvider(cfg.MinIOAccessKey, cfg.MinIOSecretKey, ""),
		UsePathStyle: true,
	})

	store := s3store.New(cfg.MinIOBucket, s3Client)

	composer := handler.NewStoreComposer()
	store.UseIn(composer)

	h, err := handler.NewHandler(handler.Config{
		BasePath:              "/api/v1/files/tus/",
		StoreComposer:         composer,
		MaxSize:               maxUploadBytes,
		NotifyCompleteUploads: true,
		NotifyCreatedUploads:  true,
		Cors:                  &handler.CorsConfig{Disable: true},
		PreUploadCreateCallback: func(hook handler.HookEvent) (handler.HTTPResponse, handler.FileInfoChanges, error) {
			claims, err := jwt.ValidateToken(
				strings.TrimPrefix(hook.HTTPRequest.Header.Get("Authorization"), "Bearer "),
				deps.JWTAccessSecret,
			)
			if err != nil {
				return handler.HTTPResponse{}, handler.FileInfoChanges{},
					handler.NewError("ERR_UNAUTHORIZED", "invalid upload token", 401)
			}
			if claims.Role != string(domain.RoleInstructor) {
				return handler.HTTPResponse{}, handler.FileInfoChanges{},
					handler.NewError("ERR_FORBIDDEN", "only instructors can upload files", 403)
			}

			instructorID, err := uuid.Parse(claims.UserID)
			if err != nil {
				return handler.HTTPResponse{}, handler.FileInfoChanges{},
					handler.NewError("ERR_UNAUTHORIZED", "invalid upload token", 401)
			}
			lessonID, err := uuid.Parse(hook.Upload.MetaData["lesson_id"])
			if err != nil {
				return handler.HTTPResponse{}, handler.FileInfoChanges{},
					handler.NewError("ERR_INVALID_METADATA", "invalid lesson_id", 400)
			}

			lesson, err := deps.Lessons.GetByID(hook.Context, lessonID)
			if err != nil {
				return handler.HTTPResponse{}, handler.FileInfoChanges{},
					handler.NewError("ERR_INVALID_METADATA", "lesson not found", 404)
			}
			course, err := deps.Courses.GetByID(hook.Context, lesson.CourseID)
			if err != nil {
				return handler.HTTPResponse{}, handler.FileInfoChanges{},
					handler.NewError("ERR_INVALID_METADATA", "course not found", 404)
			}
			if course.InstructorID != instructorID {
				return handler.HTTPResponse{}, handler.FileInfoChanges{},
					handler.NewError("ERR_FORBIDDEN", "you do not own this course", 403)
			}

			fileName := strings.TrimSpace(hook.Upload.MetaData["file_name"])
			if fileName == "" {
				return handler.HTTPResponse{}, handler.FileInfoChanges{},
					handler.NewError("ERR_INVALID_METADATA", "file_name is required", 400)
			}
			fileName = filepath.Base(fileName)
			ext := strings.ToLower(filepath.Ext(fileName))
			fileType, ok := uploadFileTypes[ext]
			if !ok {
				return handler.HTTPResponse{}, handler.FileInfoChanges{},
					handler.NewError("ERR_INVALID_FILE_TYPE", "unsupported file type", 400)
			}

			// Refuse a second copy of the same file in one course. Retrieval is
			// course-scoped, so a reference document only needs to exist once;
			// re-uploading it would duplicate chunks, figures and ingest work.
			existing, err := deps.Files.ListByCourse(hook.Context, course.ID)
			if err == nil {
				for _, file := range existing {
					if strings.EqualFold(strings.TrimSpace(file.FileName), fileName) {
						return handler.HTTPResponse{}, handler.FileInfoChanges{},
							handler.NewError(
								"ERR_DUPLICATE_FILE",
								fmt.Sprintf("a file named %q already exists in this course; delete it before uploading again", fileName),
								409,
							)
					}
				}
			}

			return handler.HTTPResponse{}, handler.FileInfoChanges{
				MetaData: handler.MetaData{
					"lesson_id":     lessonID.String(),
					"file_name":     fileName,
					"file_type":     string(fileType),
					"instructor_id": instructorID.String(),
				},
			}, nil
		},
	})
	if err != nil {
		return nil, fmt.Errorf("tus handler: %w", err)
	}

	go func() {
		for {
			event, ok := <-h.CompleteUploads
			if !ok {
				return
			}
			if err := handleUploadComplete(context.Background(), event, deps, logger); err != nil {
				logger.Error("tus complete hook failed", zap.Error(err))
			}
		}
	}()

	go func() {
		for {
			event, ok := <-h.CreatedUploads
			if !ok {
				return
			}
			logger.Debug("tus upload created",
				zap.String("id", event.Upload.ID),
				zap.Int64("size", event.Upload.Size),
			)
		}
	}()

	return h, nil
}

func handleUploadComplete(ctx context.Context, event handler.HookEvent, deps TUSDeps, log *zap.Logger) error {
	meta := event.Upload.MetaData

	lessonID, err := uuid.Parse(meta["lesson_id"])
	if err != nil {
		return fmt.Errorf("parse lesson_id: %w", err)
	}

	fileName := meta["file_name"]
	fileType := domain.FileType(meta["file_type"])
	instructorID, err := uuid.Parse(meta["instructor_id"])
	if err != nil {
		return fmt.Errorf("parse instructor_id: %w", err)
	}

	lesson, err := deps.Lessons.GetByID(ctx, lessonID)
	if err != nil {
		return fmt.Errorf("get lesson: %w", err)
	}

	course, err := deps.Courses.GetByID(ctx, lesson.CourseID)
	if err != nil {
		return fmt.Errorf("get course: %w", err)
	}
	if course.InstructorID != instructorID {
		return fmt.Errorf("instructor %s does not own course %s", instructorID, course.ID)
	}
	instructor, err := deps.Users.GetByID(ctx, instructorID)
	if err != nil {
		return fmt.Errorf("get instructor: %w", err)
	}

	// The S3 store generates IDs in the format "objectKey+multipartUploadID".
	// We only need the objectKey portion to reference the object in MinIO.
	minioKey := event.Upload.ID
	if idx := strings.Index(minioKey, "+"); idx > 0 {
		minioKey = minioKey[:idx]
	}

	ingestStatus := domain.IngestPending
	if fileType == domain.FileTypeVideo {
		// Videos are reference material and are not parsed into the RAG index.
		ingestStatus = domain.IngestReady
	}

	file := &domain.FileAsset{
		LessonID:     lessonID,
		FileName:     fileName,
		FileType:     fileType,
		MinioKey:     minioKey,
		IngestStatus: ingestStatus,
	}
	if err := deps.Files.Create(ctx, file); err != nil {
		return fmt.Errorf("create file: %w", err)
	}

	if fileType == domain.FileTypeVideo {
		log.Info("video upload complete, stored without ingest",
			zap.String("file_id", file.ID.String()),
			zap.String("course_id", course.ID.String()),
		)
		return nil
	}

	payload, err := json.Marshal(map[string]string{
		"bucket":       deps.Bucket,
		"key":          minioKey,
		"course_id":    course.ID.String(),
		"course_name":  course.Title,
		"file_id":      file.ID.String(),
		"file_name":    fileName,
		"teacher_id":   instructorID.String(),
		"teacher_name": instructor.Name,
	})
	if err != nil {
		return fmt.Errorf("marshal ingest payload: %w", err)
	}

	if err := deps.Queue.Publish(ctx, natsinfra.SubjectIngestRequest, payload); err != nil {
		return fmt.Errorf("publish ingest: %w", err)
	}

	if err := deps.Files.UpdateIngestStatus(ctx, file.ID, domain.IngestProcessing); err != nil {
		return fmt.Errorf("update status: %w", err)
	}

	log.Info("tus upload complete, ingest triggered",
		zap.String("file_id", file.ID.String()),
		zap.String("course_id", course.ID.String()),
	)
	return nil
}
