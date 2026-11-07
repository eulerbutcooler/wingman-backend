-- name: CreateQuiz :one
INSERT INTO quizzes (course_id, lesson_id, difficulty, status, is_current)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetQuizByID :one
SELECT * FROM quizzes WHERE id = $1;

-- name: GetQuizByCourseAndDifficulty :one
SELECT * FROM quizzes
WHERE course_id = $1 AND difficulty = $2 AND lesson_id IS NULL AND is_current;

-- name: GetQuizByLessonAndDifficulty :one
SELECT * FROM quizzes
WHERE lesson_id = $1 AND difficulty = $2 AND is_current;

-- name: ListQuizzesByCourse :many
SELECT * FROM quizzes
WHERE course_id = $1 AND is_current
ORDER BY lesson_id ASC, difficulty ASC;

-- name: UpdateQuizStatus :exec
UPDATE quizzes SET status = $2, updated_at = now() WHERE id = $1;

-- name: ArchiveQuiz :exec
UPDATE quizzes SET is_current = false, updated_at = now() WHERE id = $1;

-- name: SetQuizCurrent :exec
UPDATE quizzes SET is_current = $2, updated_at = now() WHERE id = $1;

-- name: ArchiveCourseQuizzes :exec
UPDATE quizzes SET is_current = false, updated_at = now()
WHERE course_id = $1 AND is_current;

-- name: DeleteQuizzesByCourse :exec
DELETE FROM quizzes WHERE course_id = $1;

-- name: CreateQuestion :one
INSERT INTO questions (quiz_id, type, question, choices, answer, order_idx)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListQuestionsByQuiz :many
SELECT * FROM questions WHERE quiz_id = $1 ORDER BY order_idx ASC;

-- name: GetQuestionByID :one
SELECT * FROM questions WHERE id = $1;

-- name: ListQuestionsByIDs :many
SELECT * FROM questions WHERE id = ANY($1::uuid[]);

-- name: DeleteQuestionsByQuiz :exec
DELETE FROM questions WHERE quiz_id = $1;


-- name: CreateAttempt :one
INSERT INTO attempts (quiz_id, user_id, question_ids)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetAttemptByID :one
SELECT * FROM attempts WHERE id = $1;

-- name: GetActiveAttemptByQuizAndUser :one
SELECT * FROM attempts
WHERE quiz_id = $1 AND user_id = $2 AND ended_at IS NULL
ORDER BY started_at DESC
LIMIT 1;

-- name: CountCompletedAttemptsByQuizAndUser :one
SELECT count(*) FROM attempts
WHERE quiz_id = $1 AND user_id = $2 AND ended_at IS NOT NULL;

-- name: UpdateAttempt :exec
UPDATE attempts SET score = $2, total = $3, ended_at = $4
WHERE id = $1;

-- name: CreateAnswer :one
INSERT INTO answers (attempt_id, question_id, user_answer, is_correct)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListAnswersByAttempt :many
SELECT * FROM answers WHERE attempt_id = $1;
