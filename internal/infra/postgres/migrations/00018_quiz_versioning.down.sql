DROP INDEX IF EXISTS idx_answers_attempt_id;
DROP INDEX IF EXISTS idx_attempts_quiz_id;
DROP INDEX IF EXISTS idx_attempts_user_id;
DROP INDEX IF EXISTS idx_questions_quiz_topic;
DROP INDEX IF EXISTS idx_questions_quiz_id;

DROP INDEX IF EXISTS idx_quiz_course_diff_current;
DROP INDEX IF EXISTS idx_quiz_lesson_diff_current;

CREATE UNIQUE INDEX IF NOT EXISTS idx_quiz_course_diff
    ON quizzes (course_id, difficulty)
    WHERE lesson_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_quiz_lesson_diff
    ON quizzes (lesson_id, difficulty)
    WHERE lesson_id IS NOT NULL;

ALTER TABLE quizzes DROP COLUMN IF EXISTS is_current;
ALTER TABLE courses DROP COLUMN IF EXISTS publish_pending;
ALTER TABLE attempts DROP COLUMN IF EXISTS question_ids;
