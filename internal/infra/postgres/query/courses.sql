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

-- name: ListCoursesForInstructor :many
SELECT c.id, c.title, c.description, c.rank, c.instructor_id, c.published,
       c.publish_pending, c.thumbnail_key, c.created_at, c.updated_at, c.branches,
       EXISTS (
           SELECT 1 FROM course_instructors ci
           WHERE ci.course_id = c.id AND ci.user_id = $1
       ) AS associated
FROM courses c
WHERE c.published = true
   OR c.instructor_id = $1
   OR EXISTS (
       SELECT 1 FROM course_instructors ci
       WHERE ci.course_id = c.id AND ci.user_id = $1
   )
ORDER BY c.created_at DESC;

-- name: ListMasterCourses :many
SELECT c.id, c.title, c.description, c.rank, c.instructor_id, c.published,
       c.publish_pending, c.thumbnail_key, c.created_at, c.updated_at, c.branches,
       EXISTS (
           SELECT 1 FROM course_instructors ci
           WHERE ci.course_id = c.id AND ci.user_id = $1
       ) AS associated
FROM courses c
JOIN users u ON u.id = c.instructor_id
WHERE u.is_master = true
ORDER BY c.created_at DESC;

-- name: AssociateCourse :exec
INSERT INTO course_instructors (course_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DisassociateCourse :exec
DELETE FROM course_instructors
WHERE course_id = $1 AND user_id = $2;

-- name: IsCourseAssociated :one
SELECT EXISTS (
    SELECT 1 FROM course_instructors
    WHERE course_id = $1 AND user_id = $2
) AS associated;
