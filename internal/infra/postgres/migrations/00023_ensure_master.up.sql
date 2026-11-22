-- Keep the master-instructor invariant after a database reset or when the
-- original master account was removed: promote the oldest instructor and
-- attribute existing courses to them.
UPDATE users SET is_master = true
WHERE id = (
    SELECT id FROM users WHERE role = 'instructor' ORDER BY created_at ASC LIMIT 1
)
AND NOT EXISTS (SELECT 1 FROM users WHERE is_master);

UPDATE courses
SET instructor_id = (SELECT id FROM users WHERE is_master LIMIT 1)
WHERE EXISTS (SELECT 1 FROM users WHERE is_master);
