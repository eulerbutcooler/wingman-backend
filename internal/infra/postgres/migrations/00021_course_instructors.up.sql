-- One master instructor owns the generated catalogue; other instructors can
-- associate themselves with master courses without taking ownership.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS is_master BOOLEAN NOT NULL DEFAULT false;

-- Pick the instructor who owns the existing catalogue. Fall back to the first
-- instructor when the database has no courses yet.
UPDATE users SET is_master = true
WHERE id = (
    SELECT instructor_id
    FROM courses
    GROUP BY instructor_id
    ORDER BY count(*) DESC, min(created_at) ASC
    LIMIT 1
)
AND NOT EXISTS (SELECT 1 FROM users WHERE is_master);

UPDATE users SET is_master = true
WHERE id = (
    SELECT id FROM users WHERE role = 'instructor' ORDER BY created_at ASC LIMIT 1
)
AND NOT EXISTS (SELECT 1 FROM users WHERE is_master);

CREATE UNIQUE INDEX IF NOT EXISTS uq_users_master ON users(is_master) WHERE is_master;

CREATE TABLE IF NOT EXISTS course_instructors (
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (course_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_course_instructors_user
    ON course_instructors(user_id);

-- Attribute the existing catalogue to the master.
UPDATE courses
SET instructor_id = (SELECT id FROM users WHERE is_master LIMIT 1)
WHERE EXISTS (SELECT 1 FROM users WHERE is_master);

-- Owners are implicitly associated.
INSERT INTO course_instructors (course_id, user_id)
SELECT id, instructor_id FROM courses
ON CONFLICT DO NOTHING;
