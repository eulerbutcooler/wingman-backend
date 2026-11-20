DROP TABLE IF EXISTS course_instructors;
DROP INDEX IF EXISTS uq_users_master;
ALTER TABLE users DROP COLUMN IF EXISTS is_master;
