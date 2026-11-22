ALTER TABLE lesson_topics
    ALTER COLUMN title TYPE VARCHAR(255) USING left(title, 255);
