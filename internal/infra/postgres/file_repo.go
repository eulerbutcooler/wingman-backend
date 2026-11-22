package postgres

import (
	"context"
	"errors"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/Amanyd/backend/internal/infra/postgres/gen"
	"github.com/Amanyd/backend/internal/port"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fileRepo struct {
	q *gen.Queries
}

func NewFileRepo(pool *pgxpool.Pool) port.FileRepository {
	return &fileRepo{q: gen.New(pool)}
}

func (r *fileRepo) Create(ctx context.Context, f *domain.FileAsset) error {
	row, err := r.q.CreateFile(ctx, gen.CreateFileParams{
		LessonID:     f.LessonID,
		FileName:     f.FileName,
		FileType:     string(f.FileType),
		MinioKey:     f.MinioKey,
		IngestStatus: string(f.IngestStatus),
	})
	if err != nil {
		return err
	}
	f.ID = row.ID
	f.CreatedAt = row.CreatedAt
	return nil
}

func (r *fileRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.FileAsset, error) {
	row, err := r.q.GetFileByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return toDomainFile(row), nil
}

func (r *fileRepo) ListByLesson(ctx context.Context, lessonID uuid.UUID) ([]domain.FileAsset, error) {
	rows, err := r.q.ListFilesByLesson(ctx, lessonID)
	if err != nil {
		return nil, err
	}
	files := make([]domain.FileAsset, len(rows))
	for i, row := range rows {
		files[i] = *toDomainFile(row)
	}
	return files, nil
}

func (r *fileRepo) ListByCourse(ctx context.Context, courseID uuid.UUID) ([]domain.FileAsset, error) {
	rows, err := r.q.ListFilesByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	files := make([]domain.FileAsset, len(rows))
	for i, row := range rows {
		files[i] = *toDomainFile(row)
	}
	return files, nil
}

func (r *fileRepo) UpdateIngestStatus(ctx context.Context, fileID uuid.UUID, status domain.IngestStatus) error {
	return r.q.UpdateFileIngestStatus(ctx, gen.UpdateFileIngestStatusParams{
		ID:           fileID,
		IngestStatus: string(status),
	})
}

func (r *fileRepo) AllReadyForCourse(ctx context.Context, courseID uuid.UUID) (bool, error) {
	result, err := r.q.AllFilesReadyForCourse(ctx, courseID)
	if err != nil {
		return false, err
	}
	return result, nil
}

func (r *fileRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return r.q.DeleteFile(ctx, id)
}

func toDomainFile(f gen.File) *domain.FileAsset {
	file := &domain.FileAsset{
		ID:           f.ID,
		LessonID:     f.LessonID,
		FileName:     f.FileName,
		FileType:     domain.FileType(f.FileType),
		MinioKey:     f.MinioKey,
		IngestStatus: domain.IngestStatus(f.IngestStatus),
		CreatedAt:    f.CreatedAt,
		UpdatedAt:    f.UpdatedAt,
	}
	if f.SourceFileID.Valid {
		id := uuid.UUID(f.SourceFileID.Bytes)
		file.SourceFileID = &id
	}
	return file
}

func (r *fileRepo) CreateLinked(ctx context.Context, file *domain.FileAsset, sourceFileID uuid.UUID) error {
	row, err := r.q.CreateLinkedFile(ctx, gen.CreateLinkedFileParams{
		LessonID:     file.LessonID,
		FileName:     file.FileName,
		FileType:     string(file.FileType),
		MinioKey:     file.MinioKey,
		IngestStatus: string(file.IngestStatus),
		SourceFileID: pgtype.UUID{Bytes: sourceFileID, Valid: true},
	})
	if err != nil {
		return err
	}
	file.ID = row.ID
	file.CreatedAt = row.CreatedAt
	file.SourceFileID = &sourceFileID
	return nil
}

func (r *fileRepo) ListLinkableFiles(ctx context.Context, targetCourseID uuid.UUID) ([]domain.LinkableFile, error) {
	rows, err := r.q.ListLinkableFiles(ctx, targetCourseID)
	if err != nil {
		return nil, err
	}
	files := make([]domain.LinkableFile, len(rows))
	for index, row := range rows {
		files[index] = domain.LinkableFile{
			ID:           row.ID,
			FileName:     row.FileName,
			FileType:     domain.FileType(row.FileType),
			IngestStatus: domain.IngestStatus(row.IngestStatus),
			CourseID:     row.CourseID,
			CourseTitle:  row.CourseTitle,
		}
	}
	return files, nil
}

func (r *fileRepo) ListBySource(ctx context.Context, courseID, sourceFileID uuid.UUID) ([]domain.FileAsset, error) {
	rows, err := r.q.ListFilesBySource(ctx, gen.ListFilesBySourceParams{
		CourseID:     courseID,
		SourceFileID: pgtype.UUID{Bytes: sourceFileID, Valid: true},
	})
	if err != nil {
		return nil, err
	}
	files := make([]domain.FileAsset, len(rows))
	for index, row := range rows {
		files[index] = *toDomainFile(row)
	}
	return files, nil
}

func (r *fileRepo) CountByMinioKey(ctx context.Context, key string, excludeID uuid.UUID) (int64, error) {
	return r.q.CountFilesByMinioKey(ctx, gen.CountFilesByMinioKeyParams{
		MinioKey: key,
		ID:       excludeID,
	})
}
