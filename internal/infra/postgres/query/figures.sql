-- name: ListFiguresByCourse :many
SELECT * FROM figures
WHERE course_id = $1
ORDER BY page_no NULLS LAST, created_at;

-- name: GetFigureByID :one
SELECT * FROM figures WHERE id = $1;

-- name: ListFiguresByFile :many
SELECT * FROM figures WHERE file_id = $1 ORDER BY page_no NULLS LAST, created_at;

-- name: CreateFigure :one
INSERT INTO figures (
    course_id, lesson_id, file_id, page_no, bbox, object_key, sha256, width, height, caption, caption_model
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (course_id, sha256) DO UPDATE SET updated_at = now()
RETURNING *;
