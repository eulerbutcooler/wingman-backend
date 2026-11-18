-- name: CreateCourse :one
INSERT INTO courses (title, description, rank, instructor_id, published, branches)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetCourseByID :one
SELECT * FROM courses WHERE id = $1;

-- name: ListCoursesByRank :many
SELECT * FROM courses WHERE rank = $1 AND published = true
ORDER BY created_at DESC;

-- name: ListCoursesByInstructor :many
SELECT * FROM courses WHERE instructor_id = $1
ORDER BY created_at DESC;

-- name: UpdateCourse :one
UPDATE courses
SET title = $2, description = $3, rank = $4, published = $5, branches = $6, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateCourseThumbnail :exec
UPDATE courses SET thumbnail_key = $2, updated_at = now() WHERE id = $1;

-- name: PublishCourse :exec
UPDATE courses SET published = true, publish_pending = false, updated_at = now() WHERE id = $1;

-- name: SetCoursePublishPending :exec
UPDATE courses SET publish_pending = $2, updated_at = now() WHERE id = $1;

-- name: PublishCourseIfPending :exec
UPDATE courses
SET published = true, publish_pending = false, updated_at = now()
WHERE id = $1 AND publish_pending;

-- name: DeleteCourse :exec
DELETE FROM courses WHERE id = $1;
