-- name: ListFiguresByCourse :many
SELECT * FROM figures
WHERE course_id = $1
ORDER BY page_no NULLS LAST, created_at;

-- name: GetFigureByID :one
SELECT * FROM figures WHERE id = $1;
