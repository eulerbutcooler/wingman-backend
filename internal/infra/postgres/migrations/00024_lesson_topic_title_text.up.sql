-- Generated topic titles come from full syllabus rows and routinely exceed
-- 255 characters. Store them as TEXT instead of failing the quiz-done worker.
ALTER TABLE lesson_topics
    ALTER COLUMN title TYPE TEXT;
