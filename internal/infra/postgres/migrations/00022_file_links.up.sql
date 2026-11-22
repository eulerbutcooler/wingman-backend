-- A file can be linked into another subject's reference material. The linked
-- row shares the same stored object and Qdrant vectors (copied with the new
-- course_id) while keeping its own id for independent deletion.
ALTER TABLE files
    ADD COLUMN IF NOT EXISTS source_file_id UUID REFERENCES files(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_files_source_file ON files(source_file_id);
