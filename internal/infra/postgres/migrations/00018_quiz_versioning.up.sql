ALTER TABLE quizzes
    ADD COLUMN IF NOT EXISTS is_current BOOLEAN NOT NULL DEFAULT true;

ALTER TABLE courses
    ADD COLUMN IF NOT EXISTS publish_pending BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE attempts
    ADD COLUMN IF NOT EXISTS question_ids JSONB NOT NULL DEFAULT '[]'::jsonb;

-- The old unique indexes prevented more than one quiz row per lesson/difficulty.
-- Keeping old rows lets us preserve attempts and question history across regeneration.
DROP INDEX IF EXISTS idx_quiz_course_diff;
DROP INDEX IF EXISTS idx_quiz_lesson_diff;

CREATE UNIQUE INDEX IF NOT EXISTS idx_quiz_course_diff_current
    ON quizzes (course_id, difficulty)
    WHERE lesson_id IS NULL AND is_current;

CREATE UNIQUE INDEX IF NOT EXISTS idx_quiz_lesson_diff_current
    ON quizzes (lesson_id, difficulty)
    WHERE lesson_id IS NOT NULL AND is_current;

CREATE INDEX IF NOT EXISTS idx_questions_quiz_id ON questions (quiz_id);
CREATE INDEX IF NOT EXISTS idx_questions_quiz_topic ON questions (quiz_id, topic_phrase);
CREATE INDEX IF NOT EXISTS idx_attempts_user_id ON attempts (user_id);
CREATE INDEX IF NOT EXISTS idx_attempts_quiz_id ON attempts (quiz_id);
CREATE INDEX IF NOT EXISTS idx_answers_attempt_id ON answers (attempt_id);
