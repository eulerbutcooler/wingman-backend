-- name: CreateFile :one
INSERT INTO files (lesson_id, file_name, file_type, minio_key, ingest_status)
VALUES ($1, $2, $3, $4, $5) RETURNING *;

-- name: GetFileByID :one
SELECT * FROM files WHERE id = $1;

-- name: ListFilesByLesson :many
SELECT * FROM files WHERE lesson_id = $1 ORDER BY created_at DESC;

-- name: ListFilesByCourse :many
SELECT f.* FROM files f
JOIN lessons l ON l.id = f.lesson_id
WHERE l.course_id = $1
ORDER BY f.created_at DESC;

-- name: UpdateFileIngestStatus :exec
UPDATE files SET ingest_status = $2, updated_at = now() WHERE id = $1;

-- name: DeleteFile :exec
DELETE FROM files WHERE id = $1;

-- name: AllFilesReadyForCourse :one
SELECT NOT EXISTS (
    SELECT 1 FROM files f
    JOIN lessons l ON l.id = f.lesson_id
    WHERE l.course_id = $1 AND f.ingest_status != 'ready'
) AS all_ready;

-- name: CreateLinkedFile :one
INSERT INTO files (lesson_id, file_name, file_type, minio_key, ingest_status, source_file_id)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING *;

-- name: ListLinkableFiles :many
SELECT f.id, f.file_name, f.file_type, f.ingest_status, f.lesson_id,
       c.id AS course_id, c.title AS course_title
FROM files f
JOIN lessons l ON l.id = f.lesson_id
JOIN courses c ON c.id = l.course_id
WHERE f.ingest_status = 'ready'
  AND f.source_file_id IS NULL
  AND c.id <> $1
  AND NOT EXISTS (
      SELECT 1 FROM files lf
      JOIN lessons ll ON ll.id = lf.lesson_id
      WHERE ll.course_id = $1 AND lf.source_file_id = f.id
  )
ORDER BY c.title ASC, f.file_name ASC;

-- name: ListFilesBySource :many
SELECT f.* FROM files f
JOIN lessons l ON l.id = f.lesson_id
WHERE l.course_id = $1 AND f.source_file_id = $2
ORDER BY f.created_at DESC;

-- name: CountFilesByMinioKey :one
SELECT count(*) FROM files WHERE minio_key = $1 AND id <> $2;
